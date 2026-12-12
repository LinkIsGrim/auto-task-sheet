package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/app"
	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/domain"
)

// --- login ---

func (s *Server) loginInfo(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "login.html", http.StatusOK, page{Title: "Entrar"})
}

type loginData struct {
	Name, Action, Error string
}

func secretError(err error) string {
	switch {
	case errors.Is(err, db.ErrUsed):
		return "Este link já foi usado. Peça um novo ao bot com /painel."
	case errors.Is(err, db.ErrExpired):
		return "Este link expirou. Peça um novo ao bot com /painel."
	default:
		return "Link inválido."
	}
}

// The GET pages only show a button: link previews (Telegram fetches links
// to show a preview) must not use up one-time links.
func (s *Server) invitePage(w http.ResponseWriter, r *http.Request) {
	p, err := s.App.Store.InvitePerson(r.Context(), r.PathValue("code"), s.App.Now())
	d := loginData{Name: p.Name, Action: r.URL.Path}
	status := http.StatusOK
	if err != nil {
		d.Error, status = secretError(err), http.StatusNotFound
	}
	s.render(w, r, "login.html", status, page{Title: "Convite", Data: d})
}

func (s *Server) inviteRedeem(w http.ResponseWriter, r *http.Request) {
	p, err := s.App.Store.RedeemInvite(r.Context(), r.PathValue("code"), nil, s.App.Now())
	if err != nil {
		s.render(w, r, "login.html", http.StatusNotFound, page{Title: "Convite", Data: loginData{Error: secretError(err)}})
		return
	}
	s.startSession(w, r, p)
}

func (s *Server) loginTokenPage(w http.ResponseWriter, r *http.Request) {
	p, err := s.App.Store.LoginTokenPerson(r.Context(), r.PathValue("token"), s.App.Now())
	d := loginData{Name: p.Name, Action: r.URL.Path}
	status := http.StatusOK
	if err != nil {
		d.Error, status = secretError(err), http.StatusNotFound
	}
	s.render(w, r, "login.html", status, page{Title: "Entrar", Data: d})
}

func (s *Server) loginTokenRedeem(w http.ResponseWriter, r *http.Request) {
	p, err := s.App.Store.RedeemLoginToken(r.Context(), r.PathValue("token"), s.App.Now())
	if err != nil {
		s.render(w, r, "login.html", http.StatusNotFound, page{Title: "Entrar", Data: loginData{Error: secretError(err)}})
		return
	}
	s.startSession(w, r, p)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, _ db.Person) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.App.Store.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.SecureCookie})
	http.Redirect(w, r, "/entrar", http.StatusSeeOther)
}

// --- board ---

type boardFilter struct {
	Setor     string
	Lote      string
	Pendentes bool
}

func readFilter(v url.Values) boardFilter {
	return boardFilter{Setor: v.Get("setor"), Lote: v.Get("lote"), Pendentes: v.Get("pendentes") == "1"}
}

func (f boardFilter) Query() string {
	v := url.Values{}
	if f.Setor != "" {
		v.Set("setor", f.Setor)
	}
	if f.Lote != "" {
		v.Set("lote", f.Lote)
	}
	if f.Pendentes {
		v.Set("pendentes", "1")
	}
	return v.Encode()
}

type cardView struct {
	db.Card
	Options []app.Option
	Allowed string // JSON list of statuses this person may drop the card into
}

type column struct {
	Status config.StatusDef
	Cards  []cardView
}

type setorOpt struct{ ID, Name string }

type boardData struct {
	Filter  boardFilter
	Setores []setorOpt
	Lotes   []int
	Columns []column
	Total   int
}

func (s *Server) boardData(r *http.Request, p db.Person, f boardFilter) (boardData, error) {
	visible := s.App.VisibleSetores(p)
	dbf := db.BoardFilter{Setores: visible, Lote: f.Lote, PendingOnly: f.Pendentes}
	if f.Setor != "" {
		if visible != nil && !slices.Contains(visible, f.Setor) {
			dbf.Setores = []string{}
		} else {
			dbf.Setores = []string{f.Setor}
		}
	}
	cards, err := s.App.Store.Cards(r.Context(), s.App.Cfg.Gincana.ID, dbf)
	if err != nil {
		return boardData{}, err
	}
	d := boardData{Filter: f, Total: len(cards)}
	for id, st := range s.App.Cfg.Setores {
		if visible == nil || slices.Contains(visible, id) {
			d.Setores = append(d.Setores, setorOpt{id, st.Name})
		}
	}
	sort.Slice(d.Setores, func(i, j int) bool { return d.Setores[i].Name < d.Setores[j].Name })

	all, err := s.App.Store.Cards(r.Context(), s.App.Cfg.Gincana.ID, db.BoardFilter{Lote: "lote"})
	if err != nil {
		return boardData{}, err
	}
	for _, c := range all {
		if !slices.Contains(d.Lotes, c.Lote) {
			d.Lotes = append(d.Lotes, c.Lote)
		}
	}
	slices.Sort(d.Lotes)

	byStatus := map[string][]cardView{}
	for _, c := range cards {
		opts := s.App.Options(p, c)
		allowed := make([]string, 0, len(opts))
		for _, o := range opts {
			allowed = append(allowed, o.ID)
		}
		byStatus[c.Status] = append(byStatus[c.Status], cardView{Card: c, Options: opts, Allowed: toJSON(allowed)})
	}
	for _, st := range s.App.Cfg.Statuses {
		d.Columns = append(d.Columns, column{Status: st, Cards: byStatus[st.ID]})
	}
	return d, nil
}

func (s *Server) board(w http.ResponseWriter, r *http.Request, p db.Person) {
	d, err := s.boardData(r, p, readFilter(r.URL.Query()))
	if err != nil {
		s.badFilterOrFail(w, r, err)
		return
	}
	s.render(w, r, "board.html", http.StatusOK, s.newPage(r, p, "Quadro", d))
}

func (s *Server) boardColumns(w http.ResponseWriter, r *http.Request, p db.Person) {
	s.renderColumns(w, r, p, readFilter(r.URL.Query()), http.StatusOK)
}

func (s *Server) renderColumns(w http.ResponseWriter, r *http.Request, p db.Person, f boardFilter, status int) {
	d, err := s.boardData(r, p, f)
	if err != nil {
		s.badFilterOrFail(w, r, err)
		return
	}
	s.render(w, r, "columns", status, s.newPage(r, p, "", d))
}

func (s *Server) badFilterOrFail(w http.ResponseWriter, r *http.Request, err error) {
	if strings.Contains(err.Error(), "filtro") {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.fail(w, r, err)
}

// --- task ---

type taskData struct {
	Card        cardView
	Task        db.Task
	History     []db.StatusChange
	CanConteudo bool
	CanSubsetor bool
	CanMove     bool
	Setores     []setorOpt
	Entrega     taskEntrega
}

func (s *Server) taskData(r *http.Request, p db.Person, id int64) (taskData, error) {
	c, err := s.App.Store.Card(r.Context(), s.App.Cfg.Gincana.ID, id)
	if err != nil {
		return taskData{}, err
	}
	t, err := s.App.Store.GetTask(r.Context(), id)
	if err != nil {
		return taskData{}, err
	}
	h, err := s.App.Store.History(r.Context(), id)
	if err != nil {
		return taskData{}, err
	}
	act := p.Actor()
	ref := domain.TaskRef{Setor: c.Setor, Lote: c.Lote, Status: c.Status}
	d := taskData{
		Card: cardView{Card: c, Options: s.App.Options(p, c)}, Task: t, History: h,
		CanConteudo: s.App.Rules.CanFillConteudo(act, ref) == nil,
		CanSubsetor: s.App.Rules.CanAssignSubsetor(act, ref) == nil && len(s.App.Cfg.Setores[c.Setor].Subsetores) > 0,
		CanMove:     s.App.Rules.CanManage(act) == nil,
	}
	if d.Entrega, err = s.taskEntrega(r, p, c); err != nil {
		return d, err
	}
	if d.CanMove {
		for id, st := range s.App.Cfg.Setores {
			d.Setores = append(d.Setores, setorOpt{id, st.Name})
		}
		sort.Slice(d.Setores, func(i, j int) bool { return d.Setores[i].Name < d.Setores[j].Name })
	}
	return d, nil
}

func (s *Server) task(w http.ResponseWriter, r *http.Request, p db.Person) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	d, err := s.taskData(r, p, id)
	if errors.Is(err, db.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	name := "task.html"
	if isHX(r) && r.URL.Query().Get("partial") == "1" {
		name = "task-body"
	}
	s.render(w, r, name, http.StatusOK, s.newPage(r, p, "Tarefa "+d.Card.NumberLabel, d))
}

// afterTaskAction re-renders whatever the action came from: the board, the
// task page (htmx), or redirects (plain form posts).
func (s *Server) afterTaskAction(w http.ResponseWriter, r *http.Request, p db.Person, id int64, okMsg string, err error) {
	status := http.StatusOK
	if err != nil {
		code, msg := userError(err)
		if code == 0 {
			s.fail(w, r, err)
			return
		}
		toast(w, "err", msg)
		// htmx only swaps 2xx responses by default; keep 200 so the view
		// refreshes (a rejected drag snaps back) and the toast explains why.
		if !isHX(r) {
			http.Error(w, msg, code)
			return
		}
	} else if okMsg != "" {
		toast(w, "ok", okMsg)
	}
	if !isHX(r) {
		http.Redirect(w, r, fmt.Sprintf("/tarefas/%d", id), http.StatusSeeOther)
		return
	}
	if r.FormValue("view") == "board" {
		s.renderColumns(w, r, p, readFilter(r.Form), status)
		return
	}
	d, derr := s.taskData(r, p, id)
	if errors.Is(derr, db.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if derr != nil {
		s.fail(w, r, derr)
		return
	}
	s.render(w, r, "task-body", status, s.newPage(r, p, "", d))
}

func (s *Server) taskStatus(w http.ResponseWriter, r *http.Request, p db.Person) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	r.ParseForm()
	var points *int
	if v := strings.TrimSpace(r.FormValue("points")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			s.afterTaskAction(w, r, p, id, "", fmt.Errorf("%w: pontuação %q não é um número", app.ErrInvalid, v))
			return
		}
		points = &n
	}
	res, err := s.App.ChangeStatus(r.Context(), p, id, r.FormValue("seen"), r.FormValue("to"), points, r.FormValue("note"))
	msg := "Status alterado."
	if res.Decision == domain.Report {
		msg = "Enviado para a Fechamento confirmar."
	}
	s.afterTaskAction(w, r, p, id, msg, err)
}

func (s *Server) taskConteudo(w http.ResponseWriter, r *http.Request, p db.Person) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := s.App.SetConteudo(r.Context(), p, id, r.FormValue("conteudo"))
	s.afterTaskAction(w, r, p, id, "Conteúdo salvo.", err)
}

func (s *Server) taskSubsetor(w http.ResponseWriter, r *http.Request, p db.Person) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := s.App.AssignSubsetor(r.Context(), p, id, r.FormValue("subsetor"))
	s.afterTaskAction(w, r, p, id, "Subsetor alterado.", err)
}

func (s *Server) taskSetor(w http.ResponseWriter, r *http.Request, p db.Person) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := s.App.MoveSetor(r.Context(), p, id, r.FormValue("setor"))
	s.afterTaskAction(w, r, p, id, "Tarefa movida.", err)
}

// --- confirmations ---

type confirmItem struct {
	Card   db.Card
	Report db.StatusChange
}

func (s *Server) confirmItems(r *http.Request) ([]confirmItem, error) {
	cards, err := s.App.Store.Cards(r.Context(), s.App.Cfg.Gincana.ID, db.BoardFilter{PendingOnly: true})
	if err != nil {
		return nil, err
	}
	out := make([]confirmItem, 0, len(cards))
	for _, c := range cards {
		rep, err := s.App.Store.GetChange(r.Context(), c.PendingID)
		if err != nil {
			return nil, err
		}
		out = append(out, confirmItem{Card: c, Report: rep})
	}
	// Oldest report first: it has waited the longest.
	sort.Slice(out, func(i, j int) bool { return out[i].Report.ID < out[j].Report.ID })
	return out, nil
}

func (s *Server) confirmList(w http.ResponseWriter, r *http.Request, p db.Person) {
	if s.App.Rules.CanConfirm(p.Actor()) != nil {
		http.Error(w, "Só a Fechamento confirma relatos.", http.StatusForbidden)
		return
	}
	items, err := s.confirmItems(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	name := "confirm.html"
	if isHX(r) {
		name = "confirm-list"
	}
	s.render(w, r, name, http.StatusOK, s.newPage(r, p, "A confirmar", items))
}

func (s *Server) resolve(w http.ResponseWriter, r *http.Request, p db.Person) {
	id, ok := pathID(r, "id")
	action := r.PathValue("action")
	if !ok || (action != "confirmar" && action != "rejeitar") {
		http.NotFound(w, r)
		return
	}
	_, err := s.App.Resolve(r.Context(), p, id, action == "confirmar", r.FormValue("motivo"))
	if err != nil {
		code, msg := userError(err)
		if code == 0 {
			s.fail(w, r, err)
			return
		}
		if !isHX(r) {
			http.Error(w, msg, code)
			return
		}
		toast(w, "err", msg)
	} else if action == "confirmar" {
		toast(w, "ok", "Confirmado.")
	} else {
		toast(w, "ok", "Rejeitado.")
	}
	if !isHX(r) {
		http.Redirect(w, r, "/confirmar", http.StatusSeeOther)
		return
	}
	if s.App.Rules.CanConfirm(p.Actor()) != nil {
		return
	}
	items, lerr := s.confirmItems(r)
	if lerr != nil {
		s.fail(w, r, lerr)
		return
	}
	s.render(w, r, "confirm-list", http.StatusOK, s.newPage(r, p, "", items))
}

// --- admin: categorias ---

type categoriaRow struct {
	db.Categoria
	SetorName string
}

type categoriasData struct {
	Rows    []categoriaRow
	Choices []setorOpt // value "setor" or "setor/subsetor"
}

func (s *Server) categorias(w http.ResponseWriter, r *http.Request, p db.Person) {
	if s.App.Rules.CanManage(p.Actor()) != nil {
		http.Error(w, "Só a Fechamento altera categorias.", http.StatusForbidden)
		return
	}
	cats, err := s.App.Store.Categorias(r.Context(), s.App.Cfg.Gincana.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d := categoriasData{}
	for _, c := range cats {
		d.Rows = append(d.Rows, categoriaRow{Categoria: c, SetorName: s.App.Cfg.Setores[c.Setor].Name})
	}
	ids := make([]string, 0, len(s.App.Cfg.Setores))
	for id := range s.App.Cfg.Setores {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		st := s.App.Cfg.Setores[id]
		d.Choices = append(d.Choices, setorOpt{id, st.Name})
		for _, sub := range st.Subsetores {
			d.Choices = append(d.Choices, setorOpt{id + "/" + sub, st.Name + " · " + s.App.Cfg.SubsetorName(id, sub)})
		}
	}
	s.render(w, r, "categorias.html", http.StatusOK, s.newPage(r, p, "Categorias", d))
}

func (s *Server) remap(w http.ResponseWriter, r *http.Request, p db.Person) {
	setor, sub, _ := strings.Cut(r.FormValue("destino"), "/")
	moved, err := s.App.RemapCategoria(r.Context(), p, r.PathValue("id"), setor, sub, r.FormValue("mover") == "1")
	if err != nil {
		code, msg := userError(err)
		if code == 0 {
			s.fail(w, r, err)
			return
		}
		http.Error(w, msg, code)
		return
	}
	q := url.Values{"ok": {strconv.Itoa(moved)}}
	http.Redirect(w, r, "/admin/categorias?"+q.Encode(), http.StatusSeeOther)
}

// --- live updates ---

func (s *Server) events(w http.ResponseWriter, r *http.Request, _ db.Person) {
	flusher, ok := w.(http.Flusher)
	if !ok || s.Hub == nil {
		http.Error(w, "eventos indisponíveis", http.StatusNotImplemented)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	ch, cancel := s.Hub.Subscribe()
	defer cancel()
	fmt.Fprint(w, "retry: 3000\n\n")
	flusher.Flush()
	keepalive := time.NewTicker(25 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case id := <-ch:
			fmt.Fprintf(w, "event: task\ndata: %d\n\n", id)
			flusher.Flush()
		case <-keepalive.C:
			fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
