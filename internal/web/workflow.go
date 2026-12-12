package web

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/app"
	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
)

// routes for lotes, entregas, avisos and the placar.
func (s *Server) workflowRoutes(mux *http.ServeMux, auth func(func(http.ResponseWriter, *http.Request, db.Person)) http.Handler) {
	mux.Handle("GET /lotes", auth(s.lotes))
	mux.Handle("GET /lotes/{n}", auth(s.lote))
	mux.Handle("GET /lotes/{n}/ficha", auth(s.ficha))
	mux.Handle("POST /lotes/{n}/{action}", auth(s.loteAction))
	mux.Handle("POST /tarefas/{id}/embalagem", auth(s.packing))
	mux.Handle("POST /tarefas/{id}/entrega", auth(s.requestEntrega))
	mux.Handle("GET /entregas", auth(s.entregas))
	mux.Handle("POST /entregas/{id}/{action}", auth(s.entregaAction))
	mux.Handle("POST /lideres/{id}/disponibilidade", auth(s.availability))
	mux.Handle("GET /avisos", auth(s.avisos))
	mux.Handle("POST /avisos", auth(s.sendAviso))
	mux.Handle("POST /avisos/{id}/ciente", auth(s.ackAviso))
	mux.Handle("GET /placar", auth(s.placar))
}

// respond finishes an action: toast, then re-render the region (htmx) or
// redirect (plain forms).
func (s *Server) respond(w http.ResponseWriter, r *http.Request, back, okMsg string, err error, render func()) {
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
	} else if okMsg != "" {
		toast(w, "ok", okMsg)
	}
	if !isHX(r) {
		http.Redirect(w, r, back, http.StatusSeeOther)
		return
	}
	render()
}

func (s *Server) parseTime(v string) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, v, s.App.Cfg.Location); err == nil {
			return &t, nil
		}
	}
	// Just a time: on the gincana's day.
	if t, err := time.ParseInLocation("15:04", v, s.App.Cfg.Location); err == nil {
		d := s.App.Cfg.Gincana.Start.In(s.App.Cfg.Location)
		full := time.Date(d.Year(), d.Month(), d.Day(), t.Hour(), t.Minute(), 0, 0, s.App.Cfg.Location)
		return &full, nil
	}
	return nil, fmt.Errorf("%w: horário %q (use HH:MM)", app.ErrInvalid, v)
}

// --- lotes ---

type lotesData struct {
	Lotes   []app.LoteView
	CanEdit bool
}

func (s *Server) lotes(w http.ResponseWriter, r *http.Request, p db.Person) {
	ls, err := s.App.Lotes(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "lotes.html", http.StatusOK, s.newPage(r, p, "Lotes", lotesData{Lotes: ls, CanEdit: s.canEditLote(p)}))
}

func (s *Server) canEditLote(p db.Person) bool {
	return p.Actor().Has(config.RoleFechamento) || p.Actor().Has(config.RoleLiderGeral)
}

type loteData struct {
	Lote       app.LoteView
	CanEdit    bool // time and place
	CanManage  bool // assignments, packing, ficha, delivery
	Lideres    []db.Person
	Fechamento []db.Person
	AtValue    string
	FichaOpts  []string
}

func (s *Server) loteData(r *http.Request, p db.Person, n int) (loteData, error) {
	v, err := s.App.Lote(r.Context(), n)
	if err != nil {
		return loteData{}, err
	}
	d := loteData{Lote: v, CanEdit: s.canEditLote(p), CanManage: s.App.Rules.CanManage(p.Actor()) == nil, FichaOpts: app.FichaStates}
	if v.At != nil {
		d.AtValue = v.At.In(s.App.Cfg.Location).Format("2006-01-02T15:04")
	}
	if d.CanManage {
		people, err := s.App.Store.ListPeople(r.Context(), s.App.Cfg.Gincana.ID)
		if err != nil {
			return d, err
		}
		for _, q := range people {
			if q.Actor().Has(config.RoleLiderGeral) {
				d.Lideres = append(d.Lideres, q)
			}
			if q.Actor().Has(config.RoleFechamento) {
				d.Fechamento = append(d.Fechamento, q)
			}
		}
	}
	return d, nil
}

func (s *Server) lote(w http.ResponseWriter, r *http.Request, p db.Person) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n <= 0 {
		http.NotFound(w, r)
		return
	}
	d, err := s.loteData(r, p, n)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	name := "lote.html"
	if isHX(r) {
		name = "lote-body"
	}
	s.render(w, r, name, http.StatusOK, s.newPage(r, p, fmt.Sprintf("Lote %d", n), d))
}

func (s *Server) renderLote(w http.ResponseWriter, r *http.Request, p db.Person, n int) {
	d, err := s.loteData(r, p, n)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "lote-body", http.StatusOK, s.newPage(r, p, "", d))
}

func (s *Server) loteAction(w http.ResponseWriter, r *http.Request, p db.Person) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n <= 0 {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	var msg string
	switch r.PathValue("action") {
	case "info":
		var at *time.Time
		if at, err = s.parseTime(r.FormValue("at")); err == nil {
			err = s.App.SetLoteInfo(ctx, p, n, at, r.FormValue("place"))
		}
		msg = "Lote atualizado."
	case "atribuir":
		lg, _ := strconv.ParseInt(r.FormValue("lider"), 10, 64)
		resp, _ := strconv.ParseInt(r.FormValue("responsavel"), 10, 64)
		err = s.App.AssignLote(ctx, p, n, lg, resp)
		msg = "Responsáveis salvos."
	case "ficha":
		err = s.App.SetFichaState(ctx, p, n, r.FormValue("estado"))
		msg = "Ficha atualizada."
	case "entregar":
		var ok, missed int
		ok, missed, err = s.App.DeliverLote(ctx, p, n)
		msg = fmt.Sprintf("Lote entregue: %d entregues, %d não entregues.", ok, missed)
	default:
		http.NotFound(w, r)
		return
	}
	s.respond(w, r, fmt.Sprintf("/lotes/%d", n), msg, err, func() { s.renderLote(w, r, p, n) })
}

func (s *Server) packing(w http.ResponseWriter, r *http.Request, p db.Person) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := s.App.SetPacking(r.Context(), p, id, r.FormValue("embalada") == "1", r.FormValue("conferida") == "1")
	n, _ := strconv.Atoi(r.FormValue("lote"))
	s.respond(w, r, fmt.Sprintf("/lotes/%d", n), "", err, func() { s.renderLote(w, r, p, n) })
}

type fichaData struct {
	Lote      app.LoteView
	Gincana   string
	Rows      []db.Card
	Missing   []string // handed over but without conteúdo
	NotHanded []string // still with the setor
}

func (s *Server) ficha(w http.ResponseWriter, r *http.Request, p db.Person) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n <= 0 {
		http.NotFound(w, r)
		return
	}
	v, err := s.App.Lote(r.Context(), n)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d := fichaData{Lote: v, Gincana: s.App.Cfg.Gincana.Name}
	// The ficha lists what goes in the boxes: tasks handed to Fechamento, in
	// task-number order, with no blank lines.
	for _, t := range v.Tasks {
		if t.Status == config.StatusPendente || t.Status == config.StatusAndamento || t.Status == config.StatusBuscaItem {
			d.NotHanded = append(d.NotHanded, t.NumberLabel)
			continue
		}
		if strings.TrimSpace(t.Conteudo) == "" {
			d.Missing = append(d.Missing, t.NumberLabel)
			continue
		}
		d.Rows = append(d.Rows, t)
	}
	sort.Slice(d.Rows, func(i, j int) bool { return d.Rows[i].Number < d.Rows[j].Number })
	s.render(w, r, "ficha-"+fichaTemplate(s.App.Cfg.FichaTemplate)+".html", http.StatusOK, page{Title: fmt.Sprintf("Ficha do Lote %d", n), Data: d})
}

func fichaTemplate(name string) string {
	switch name {
	case "blackout", "":
		return "blackout"
	}
	return "blackout" // the only template so far; organizer-specific ones go here
}

// --- entregas ---

type entregasData struct {
	IsFech   bool
	IsLider  bool
	Me       db.Person
	MeAvail  bool
	Entregas []entregaView
	Lideres  []app.LiderOption
	Done     []db.Entrega
}

type entregaView struct {
	db.Entrega
	Options   []app.LiderOption // for assignment (Fechamento)
	CanCancel bool
}

func (s *Server) entregasData(r *http.Request, p db.Person) (entregasData, error) {
	ctx := r.Context()
	act := p.Actor()
	d := entregasData{IsFech: act.Has(config.RoleFechamento), IsLider: act.Has(config.RoleLiderGeral) || act.Has(config.RoleLiderRua), Me: p}
	all, err := s.App.EntregasFor(ctx, p, false)
	if err != nil {
		return d, err
	}
	for _, e := range all {
		if !e.Active() {
			d.Done = append(d.Done, e)
			continue
		}
		v := entregaView{Entrega: e}
		c, err := s.App.Store.Card(ctx, s.App.Cfg.Gincana.ID, e.TaskID)
		if err != nil {
			return d, err
		}
		v.CanCancel = d.IsFech || s.App.Rules.CanRequestEntrega(act, refOf(c)) == nil
		if d.IsFech {
			if v.Options, err = s.App.Lideres(ctx, &c); err != nil {
				return d, err
			}
		}
		d.Entregas = append(d.Entregas, v)
	}
	if d.IsFech {
		if d.Lideres, err = s.App.Lideres(ctx, nil); err != nil {
			return d, err
		}
	}
	if d.IsLider {
		if d.MeAvail, err = s.App.Store.Available(ctx, p.ID); err != nil {
			return d, err
		}
	}
	return d, nil
}

func (s *Server) entregas(w http.ResponseWriter, r *http.Request, p db.Person) {
	d, err := s.entregasData(r, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	name := "entregas.html"
	if isHX(r) {
		name = "entregas-body"
	}
	s.render(w, r, name, http.StatusOK, s.newPage(r, p, "Entregas", d))
}

func (s *Server) renderEntregas(w http.ResponseWriter, r *http.Request, p db.Person) {
	d, err := s.entregasData(r, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "entregas-body", http.StatusOK, s.newPage(r, p, "", d))
}

func (s *Server) entregaAction(w http.ResponseWriter, r *http.Request, p db.Person) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	var err error
	msg := "Entrega atualizada."
	switch action := r.PathValue("action"); action {
	case "atribuir":
		lider, _ := strconv.ParseInt(r.FormValue("lider"), 10, 64)
		var warnings []string
		warnings, err = s.App.AssignEntrega(ctx, p, id, lider)
		msg = "Entrega atribuída."
		if len(warnings) > 0 {
			msg += " Atenção: " + strings.Join(warnings, "; ") + "."
		}
	case "cancelar":
		err = s.App.CancelEntrega(ctx, p, id)
		msg = "Entrega cancelada."
	case string(app.ActionAceitar), string(app.ActionACaminho), string(app.ActionRealizada):
		var points *int
		if v := strings.TrimSpace(r.FormValue("points")); v != "" {
			n, perr := strconv.Atoi(v)
			if perr != nil {
				err = fmt.Errorf("%w: pontuação %q não é um número", app.ErrInvalid, v)
				break
			}
			points = &n
		}
		_, err = s.App.LiderAction(ctx, p, id, app.EntregaAction(action), points)
	default:
		http.NotFound(w, r)
		return
	}
	if r.FormValue("view") == "task" {
		e, gerr := s.App.Store.GetEntrega(ctx, id)
		if gerr == nil {
			s.afterTaskAction(w, r, p, e.TaskID, msg, err)
			return
		}
	}
	s.respond(w, r, "/entregas", msg, err, func() { s.renderEntregas(w, r, p) })
}

func (s *Server) availability(w http.ResponseWriter, r *http.Request, p db.Person) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := s.App.SetAvailable(r.Context(), p, id, r.FormValue("available") == "1")
	s.respond(w, r, "/entregas", "Disponibilidade salva.", err, func() { s.renderEntregas(w, r, p) })
}

func (s *Server) requestEntrega(w http.ResponseWriter, r *http.Request, p db.Person) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	earliest, err := s.parseTime(r.FormValue("earliest"))
	if err == nil {
		_, err = s.App.RequestEntrega(r.Context(), p, id, r.FormValue("place"), earliest, r.FormValue("notes"))
	}
	s.afterTaskAction(w, r, p, id, "Entrega pedida à Fechamento.", err)
}

// --- avisos ---

type avisosData struct {
	CanSend  bool
	Sent     []avisoView
	Received []db.Aviso
	Setores  []setorOpt
	Roles    []setorOpt
}

type avisoView struct {
	db.Aviso
	People []db.Recipient
}

func (s *Server) avisosData(r *http.Request, p db.Person) (avisosData, error) {
	ctx := r.Context()
	d := avisosData{CanSend: s.App.Rules.CanManage(p.Actor()) == nil}
	var err error
	if d.Received, err = s.App.Store.AvisosFor(ctx, p.ID); err != nil {
		return d, err
	}
	if !d.CanSend {
		return d, nil
	}
	sent, err := s.App.Store.Avisos(ctx, s.App.Cfg.Gincana.ID)
	if err != nil {
		return d, err
	}
	for _, a := range sent {
		rs, err := s.App.Store.AvisoRecipients(ctx, a.ID)
		if err != nil {
			return d, err
		}
		d.Sent = append(d.Sent, avisoView{Aviso: a, People: rs})
	}
	for id, st := range s.App.Cfg.Setores {
		d.Setores = append(d.Setores, setorOpt{id, st.Name})
	}
	sort.Slice(d.Setores, func(i, j int) bool { return d.Setores[i].Name < d.Setores[j].Name })
	for _, role := range config.Roles {
		d.Roles = append(d.Roles, setorOpt{role, app.RoleLabel(role)})
	}
	return d, nil
}

func (s *Server) avisos(w http.ResponseWriter, r *http.Request, p db.Person) {
	d, err := s.avisosData(r, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	name := "avisos.html"
	if isHX(r) {
		name = "avisos-body"
	}
	s.render(w, r, name, http.StatusOK, s.newPage(r, p, "Avisos", d))
}

func (s *Server) renderAvisos(w http.ResponseWriter, r *http.Request, p db.Person) {
	d, err := s.avisosData(r, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "avisos-body", http.StatusOK, s.newPage(r, p, "", d))
}

func (s *Server) sendAviso(w http.ResponseWriter, r *http.Request, p db.Person) {
	r.ParseForm()
	t := app.AvisoTarget{All: r.FormValue("todos") == "1", Setores: r.Form["setor"], Roles: r.Form["papel"]}
	_, n, err := s.App.SendAviso(r.Context(), p, r.FormValue("texto"), r.FormValue("urgente") == "1", t)
	msg := fmt.Sprintf("Aviso enviado para %d pessoas.", n)
	if n == 1 {
		msg = "Aviso enviado para 1 pessoa."
	}
	s.respond(w, r, "/avisos", msg, err, func() { s.renderAvisos(w, r, p) })
}

func (s *Server) ackAviso(w http.ResponseWriter, r *http.Request, p db.Person) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	err := s.App.AckAviso(r.Context(), p, id)
	if errors.Is(err, db.ErrNotFound) {
		err = fmt.Errorf("%w: esse aviso não é para você", app.ErrForbidden)
	}
	s.respond(w, r, "/avisos", "Ciente.", err, func() { s.renderAvisos(w, r, p) })
}

// --- placar ---

type placarData struct {
	Rows                   []db.PlacarRow
	Obtained, Max, Waiting int
	Pct                    int
}

func (s *Server) placar(w http.ResponseWriter, r *http.Request, p db.Person) {
	rows, err := s.App.Store.Placar(r.Context(), s.App.Cfg.Gincana.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d := placarData{Rows: rows}
	for _, row := range rows {
		d.Obtained += row.Obtained
		d.Max += row.Max
		d.Waiting += row.Waiting
	}
	if d.Max > 0 {
		d.Pct = d.Obtained * 100 / d.Max
	}
	name := "placar.html"
	if isHX(r) {
		name = "placar-body"
	}
	s.render(w, r, name, http.StatusOK, s.newPage(r, p, "Placar", d))
}

// --- task page additions ---

type taskEntrega struct {
	Active     *db.Entrega
	CanRequest bool
	CanCancel  bool
}

func (s *Server) taskEntrega(r *http.Request, p db.Person, c db.Card) (taskEntrega, error) {
	var te taskEntrega
	if c.Lote > 0 {
		return te, nil
	}
	es, err := s.App.Store.Entregas(r.Context(), s.App.Cfg.Gincana.ID, db.EntregaFilter{TaskID: c.ID, ActiveOnly: true})
	if err != nil {
		return te, err
	}
	allowed := s.App.Rules.CanRequestEntrega(p.Actor(), refOf(c)) == nil
	if len(es) > 0 {
		te.Active = &es[0]
		te.CanCancel = allowed || p.Actor().Has(config.RoleFechamento)
	} else {
		te.CanRequest = allowed && !slices.Contains(app.FinishedStatuses(), c.Status)
	}
	return te, nil
}
