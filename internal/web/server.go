// Package web is the server-rendered panel: Go templates, htmx for partial
// updates, Server-Sent Events for live updates, SortableJS for drag and drop.
// No frontend build step; everything is embedded in the binary.
package web

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/app"
	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/domain"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// Server is the web panel.
type Server struct {
	App          *app.App
	Hub          *Hub
	Log          *slog.Logger
	SecureCookie bool          // set Secure on cookies (HTTPS deployments)
	SessionTTL   time.Duration // default 30 days
	// Extra routes mounted on the same server (Telegram webhook, tick).
	Extra map[string]http.Handler

	tmpl *template.Template
}

const sessionCookie = "ats_session"

type ctxKey struct{}

// Handler returns the panel's HTTP handler.
func (s *Server) Handler() http.Handler {
	if s.tmpl == nil {
		s.tmpl = template.Must(template.New("").Funcs(s.funcs()).ParseFS(templateFS, "templates/*.html"))
	}
	if s.SessionTTL == 0 {
		s.SessionTTL = 30 * 24 * time.Hour
	}
	mux := http.NewServeMux()
	static, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheForever(http.FileServerFS(static))))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.App.Store.Pool.Ping(r.Context()); err != nil {
			http.Error(w, "database unreachable", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})

	// Logged-out pages.
	mux.HandleFunc("GET /entrar", s.loginInfo)
	mux.HandleFunc("GET /convite/{code}", s.invitePage)
	mux.HandleFunc("POST /convite/{code}", s.inviteRedeem)
	mux.HandleFunc("GET /entrar/{token}", s.loginTokenPage)
	mux.HandleFunc("POST /entrar/{token}", s.loginTokenRedeem)

	// Logged-in pages.
	auth := func(h func(http.ResponseWriter, *http.Request, db.Person)) http.Handler { return s.requireLogin(h) }
	mux.Handle("POST /sair", auth(s.logout))
	mux.Handle("GET /{$}", http.RedirectHandler("/quadro", http.StatusSeeOther))
	mux.Handle("GET /quadro", auth(s.board))
	mux.Handle("GET /quadro/colunas", auth(s.boardColumns))
	mux.Handle("GET /tarefas/{id}", auth(s.task))
	mux.Handle("POST /tarefas/{id}/status", auth(s.taskStatus))
	mux.Handle("POST /tarefas/{id}/conteudo", auth(s.taskConteudo))
	mux.Handle("POST /tarefas/{id}/subsetor", auth(s.taskSubsetor))
	mux.Handle("POST /tarefas/{id}/setor", auth(s.taskSetor))
	mux.Handle("GET /confirmar", auth(s.confirmList))
	mux.Handle("POST /relatos/{id}/{action}", auth(s.resolve))
	mux.Handle("GET /admin/categorias", auth(s.categorias))
	mux.Handle("POST /admin/categorias/{id}", auth(s.remap))
	mux.Handle("GET /eventos", auth(s.events))
	s.workflowRoutes(mux, auth)

	for pattern, h := range s.Extra {
		mux.Handle(pattern, h)
	}
	return s.sameOrigin(mux)
}

func cacheForever(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Vendored files are versioned by name; app files change with deploys.
		if strings.HasPrefix(r.URL.Path, "vendor/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		h.ServeHTTP(w, r)
	})
}

// sameOrigin rejects cross-site form posts (CSRF). Routes in Extra (webhook,
// tick) authenticate with their own secrets and aren't browser forms.
func (s *Server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || s.isExtra(r) {
			next.ServeHTTP(w, r)
			return
		}
		ok := false
		switch site := r.Header.Get("Sec-Fetch-Site"); {
		case site == "same-origin" || site == "none":
			ok = true
		case site != "":
			ok = false
		default:
			if o := r.Header.Get("Origin"); o != "" {
				u, err := url.Parse(o)
				ok = err == nil && u.Host == r.Host
			}
		}
		if !ok {
			http.Error(w, "requisição de outra origem bloqueada", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) isExtra(r *http.Request) bool {
	for pattern := range s.Extra {
		_, path, _ := strings.Cut(pattern, " ")
		if path == "" {
			path = pattern
		}
		if r.URL.Path == path {
			return true
		}
	}
	return false
}

func (s *Server) requireLogin(h func(http.ResponseWriter, *http.Request, db.Person)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err == nil {
			p, err := s.App.Store.SessionPerson(r.Context(), c.Value, s.App.Now())
			if err == nil {
				h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, p)), p)
				return
			}
			if !errors.Is(err, db.ErrNotFound) {
				s.fail(w, r, err)
				return
			}
		}
		if isHX(r) {
			w.Header().Set("HX-Redirect", "/entrar")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, "/entrar", http.StatusSeeOther)
	})
}

func isHX(r *http.Request) bool { return r.Header.Get("HX-Request") == "true" }

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, p db.Person) {
	tok, err := s.App.Store.CreateSession(r.Context(), p.ID, s.App.Now(), s.SessionTTL)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: tok, Path: "/", HttpOnly: true, Secure: s.SecureCookie,
		SameSite: http.SameSiteLaxMode, MaxAge: int(s.SessionTTL.Seconds())})
	s.Log.Info("login", "person", p.Name)
	http.Redirect(w, r, "/quadro", http.StatusSeeOther)
}

// --- rendering ---

type page struct {
	Title   string
	Person  db.Person
	IsFech  bool
	Pending int // reports waiting for Fechamento
	Avisos  int // avisos this person hasn't acknowledged
	Data    any
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, name string, status int, pg page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := s.tmpl.ExecuteTemplate(w, name, pg); err != nil {
		s.Log.Error("render", "template", name, "err", err)
	}
}

func (s *Server) newPage(r *http.Request, p db.Person, title string, data any) page {
	pg := page{Title: title, Person: p, IsFech: p.Actor().Has(config.RoleFechamento), Data: data}
	if avs, err := s.App.Store.AvisosFor(r.Context(), p.ID); err == nil {
		for _, a := range avs {
			if a.AckedAt == nil {
				pg.Avisos++
			}
		}
	}
	if pg.IsFech {
		cs, err := s.App.Store.Cards(r.Context(), s.App.Cfg.Gincana.ID, db.BoardFilter{PendingOnly: true})
		if err == nil {
			pg.Pending = len(cs)
		}
	}
	return pg
}

// toast tells htmx to show a message.
func toast(w http.ResponseWriter, kind, msg string) {
	b, _ := json.Marshal(map[string]any{"toast": map[string]string{"kind": kind, "msg": msg}})
	w.Header().Set("HX-Trigger", string(b))
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	s.Log.Error("request failed", "path", r.URL.Path, "err", err)
	http.Error(w, "erro interno", http.StatusInternalServerError)
}

// userError maps app errors to a status and a message people can act on.
func userError(err error) (int, string) {
	switch {
	case errors.Is(err, app.ErrNotFound), errors.Is(err, db.ErrNotFound):
		return http.StatusNotFound, "Não encontrado."
	case errors.Is(err, app.ErrForbidden):
		return http.StatusForbidden, strings.TrimPrefix(err.Error(), app.ErrForbidden.Error()+": ")
	case errors.Is(err, app.ErrInvalid):
		return http.StatusUnprocessableEntity, strings.TrimPrefix(err.Error(), app.ErrInvalid.Error()+": ")
	case errors.Is(err, db.ErrConflict), errors.Is(err, db.ErrNoPending):
		return http.StatusConflict, err.Error()
	}
	return 0, ""
}

func (s *Server) funcs() template.FuncMap {
	return template.FuncMap{
		"statusName": s.App.StatusName,
		"time": func(t *time.Time) string {
			if t == nil {
				return ""
			}
			return t.In(s.App.Cfg.Location).Format("02/01 15:04")
		},
		"timeV": func(t time.Time) string { return t.In(s.App.Cfg.Location).Format("02/01 15:04") },
		"deref": func(p *int) string {
			if p == nil {
				return "—"
			}
			return strconv.Itoa(*p)
		},
		"isReport":     func(d domain.Decision) bool { return d == domain.Report },
		"entregaState": app.EntregaStateName,
		"hhmm": func(t *time.Time) string {
			if t == nil {
				return ""
			}
			return t.In(s.App.Cfg.Location).Format("15:04")
		},
		"pct": func(a, b int) int {
			if b == 0 {
				return 0
			}
			return a * 100 / b
		},
		"sub": func(a, b int) int { return a - b },
		"deref64": func(p *int64) int64 {
			if p == nil {
				return 0
			}
			return *p
		},
		"derefT": func(t *time.Time) time.Time {
			if t == nil {
				return time.Time{}
			}
			return *t
		},
		"subsetores": func(setor string) []string { return s.App.Cfg.Setores[setor].Subsetores },
		"subName":    s.App.Cfg.SubsetorName,
		"setorName":  func(id string) string { return s.App.Cfg.Setores[id].Name },
		"json": func(v any) string {
			b, _ := json.Marshal(v)
			return string(b)
		},
	}
}

func refOf(c db.Card) domain.TaskRef {
	return domain.TaskRef{Setor: c.Setor, Lote: c.Lote, Status: c.Status}
}

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}
