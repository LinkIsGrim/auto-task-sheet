package blackout

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/text/encoding/charmap"

	"github.com/linkisgrim/auto-task-sheet/internal/source"
)

var saoPaulo = func() *time.Location {
	l, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		panic(err)
	}
	return l
}()

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../../testdata/blackout/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func latin1(t *testing.T, s string) []byte {
	t.Helper()
	b, err := charmap.ISO8859_1.NewEncoder().Bytes([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// --- parsing real fixtures ---

func TestParseListFixture(t *testing.T) {
	ls, err := ParseList(fixture(t, "task_list.html"), "https://equipeblackout.com", saoPaulo)
	if err != nil {
		t.Fatal(err)
	}
	// The fixture repeats the same posting twice; it must be deduplicated.
	if len(ls) != 1 {
		t.Fatalf("got %d listings, want 1: %+v", len(ls), ls)
	}
	l := ls[0]
	if l.OrganizerID != "29909c5d3ca1ba262a906b2b7d7c973a" {
		t.Errorf("id = %q", l.OrganizerID)
	}
	if l.Number != 15 || l.NumberLabel != "015" {
		t.Errorf("number = %d %q", l.Number, l.NumberLabel)
	}
	if l.Title != "58 anos de História e Inovação" {
		t.Errorf("title = %q", l.Title)
	}
	if l.Link != "https://equipeblackout.com/view.php?q=29909c5d3ca1ba262a906b2b7d7c973a" {
		t.Errorf("link = %q", l.Link)
	}
	want := time.Date(2025, 3, 12, 17, 20, 0, 0, saoPaulo)
	if !l.PostedAt.Equal(want) {
		t.Errorf("posted = %s, want %s", l.PostedAt, want)
	}
}

func TestParseTaskFixture(t *testing.T) {
	p, st := ParseTask(fixture(t, "task_page.html"), "https://equipeblackout.com/view.php?q=x")
	if st != source.ParseOK {
		t.Fatalf("status = %s, problems = %v", st, p.Problems)
	}
	if p.Number != 20 || p.Title != "NOSSA HISTÓRIA NA LIBERATO" {
		t.Errorf("number/title = %d %q", p.Number, p.Title)
	}
	if p.Lote != 0 {
		t.Errorf("delivered through a drive, not in a lote: lote = %d", p.Lote)
	}
	if p.MaxPoints == nil || *p.MaxPoints != 400 {
		t.Errorf("max points = %v", p.MaxPoints)
	}
	if p.DeliveryText != "Até o dia 10 de abril de 2025, através do drive." {
		t.Errorf("delivery = %q", p.DeliveryText)
	}
	if p.Instructions != "Entreguem-nos conforme solicitado." {
		t.Errorf("instructions = %q", p.Instructions)
	}
	if !strings.Contains(p.Body, "documentário") || !strings.Contains(p.Body, "Regras do documentário:") {
		t.Errorf("body missing text: %q", p.Body)
	}
	if strings.Contains(p.Body, "\n\n\n") {
		t.Error("body should collapse blank lines")
	}
	// The page's only images are the header logos, which aren't task content.
	if len(p.ImageURLs) != 0 {
		t.Errorf("images = %v", p.ImageURLs)
	}
}

// --- parsing edge cases ---

func taskPage(number, title, body, footer string) string {
	return fmt.Sprintf(`<html><body><div class="corpoTarefa">
<div class="topoTarefa"><img src="img/logo2.jpg"></div>
<div class="cabec"><div class="nroTarefa" style="w">Tarefa %s</div><div class="tituloTarefa">%s</div></div>
<div class="conteudo">%s</div>
%s</div></body></html>`, number, title, body, footer)
}

func footer(rows ...[2]string) string {
	var b strings.Builder
	b.WriteString(`<div class="rodape"><table>`)
	for _, r := range rows {
		fmt.Fprintf(&b, `<tr><td><strong>%s</strong></td><td>%s</td></tr>`, r[0], r[1])
	}
	b.WriteString(`</table></div>`)
	return b.String()
}

func TestParseTaskLoteAndPoints(t *testing.T) {
	tests := []struct {
		delivery, scoring string
		lote              int
		points            int
	}{
		{"No Lote 2, às 15h, na quadra.", "350 pontos", 2, 350},
		{"LOTE 12", "Até 1.200 pontos", 12, 1200},
		{"Lote nº 3", "500 pts", 3, 500},
		{"lote3", "250 pto por item", 3, 250},
	}
	for _, tt := range tests {
		page := taskPage("041", "X", "<p>t</p>", footer([2]string{"Entrega:", tt.delivery}, [2]string{"Pontuação:", tt.scoring}))
		p, st := ParseTask([]byte(page), "https://b/view.php?q=1")
		if st != source.ParseOK {
			t.Errorf("%q/%q: status %s %v", tt.delivery, tt.scoring, st, p.Problems)
			continue
		}
		if p.Lote != tt.lote {
			t.Errorf("%q: lote = %d, want %d", tt.delivery, p.Lote, tt.lote)
		}
		if p.MaxPoints == nil || *p.MaxPoints != tt.points {
			t.Errorf("%q: points = %v, want %d", tt.scoring, p.MaxPoints, tt.points)
		}
	}
}

// Regression for 2025: the batch was stored as "Lote 1" instead of "1",
// which broke routing.
func TestLoteIsTheNumberOnly(t *testing.T) {
	page := taskPage("7", "X", "", footer([2]string{"Entrega:", "Lote 1"}, [2]string{"Pontuação:", "100 pontos"}))
	p, _ := ParseTask([]byte(page), "")
	if p.Lote != 1 {
		t.Fatalf("lote = %d", p.Lote)
	}
}

func TestParseTaskPartialAndFailed(t *testing.T) {
	tests := []struct {
		name    string
		page    string
		want    source.ParseStatus
		problem string
	}{
		{"no footer", taskPage("3", "T", "", ""), source.ParsePartial, "rodapé"},
		{"no scoring row", taskPage("3", "T", "", footer([2]string{"Entrega:", "Lote 1"})), source.ParsePartial, "pontuação não encontrada"},
		{"unparseable points", taskPage("3", "T", "", footer([2]string{"Entrega:", "Lote 1"}, [2]string{"Pontuação:", "a critério da organização"})), source.ParsePartial, "não reconhecida"},
		{"no delivery row", taskPage("3", "T", "", footer([2]string{"Pontuação:", "10 pontos"})), source.ParsePartial, "entrega não encontrada"},
		{"no title", taskPage("3", "", "", footer([2]string{"Entrega:", "x"}, [2]string{"Pontuação:", "10 pontos"})), source.ParsePartial, "título"},
		{"no number", taskPage("", "T", "", footer([2]string{"Entrega:", "x"}, [2]string{"Pontuação:", "10 pontos"})), source.ParsePartial, "número"},
		{"layout changed", `<html><body><h1>Manutenção</h1></body></html>`, source.ParseFailed, "rodapé"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, st := ParseTask([]byte(tt.page), "")
			if st != tt.want {
				t.Errorf("status = %s, want %s", st, tt.want)
			}
			if !strings.Contains(strings.Join(p.Problems, "|"), tt.problem) {
				t.Errorf("problems %v should mention %q", p.Problems, tt.problem)
			}
		})
	}
}

func TestParseTaskImages(t *testing.T) {
	body := `<p>Encontrem este lugar:</p>
<img src="img_content/lugar.jpg">
<img src="/img_content/outro.png">
<img src="img_content/lugar.jpg">
<img src="data:image/png;base64,AAAA">
<img src="">`
	page := taskPage("50", "ONDE?", body, footer([2]string{"Entrega:", "Fora de lote"}, [2]string{"Pontuação:", "200 pontos"}))
	p, _ := ParseTask([]byte(page), "https://equipeblackout.com/view.php?q=abc")
	want := []string{"https://equipeblackout.com/img_content/lugar.jpg", "https://equipeblackout.com/img_content/outro.png"}
	if strings.Join(p.ImageURLs, ",") != strings.Join(want, ",") {
		t.Errorf("images = %v, want %v", p.ImageURLs, want)
	}
}

func TestParseListVariants(t *testing.T) {
	row := func(num, id, title, date, hour string) string {
		return fmt.Sprintf(`<tr><td><img src="x.png"></td><td>%s</td><td><a href="?q=tarefas&t=%s&g=g">%s</a></td><td>%s</td><td>%s</td></tr>`, num, id, title, date, hour)
	}
	page := `<table class="listaTarefas"><tr><td><strong>Categoria</strong></td><td><strong>Nº</strong></td><td><strong>Tarefa</strong></td></tr>` +
		row("041", "aa11", "Primeira", "10/04/2027", "09:05") +
		row("042", "bb22", "  Segunda   tarefa ", "data?", "") +
		`<tr><td>x</td><td>043</td><td>sem link</td></tr>` +
		`<tr><td>só uma célula</td></tr>` +
		`<tr><td></td><td>044</td><td><a href="?q=outra">link estranho</a></td></tr>` +
		`</table>`
	ls, err := ParseList([]byte(page), "https://b", saoPaulo)
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 2 {
		t.Fatalf("got %d: %+v", len(ls), ls)
	}
	if ls[1].Title != "Segunda tarefa" || !ls[1].PostedAt.IsZero() {
		t.Errorf("second = %+v", ls[1])
	}
	if ls[0].PostedAt.Hour() != 9 || ls[0].PostedAt.Minute() != 5 {
		t.Errorf("posted = %s", ls[0].PostedAt)
	}

	// Empty categoria: no table, no rows.
	if ls, err := ParseList([]byte(`<p>Nenhuma tarefa.</p>`), "https://b", nil); err != nil || ls != nil {
		t.Errorf("empty: %v %v", ls, err)
	}
	// Rows but no listaTarefas table: the layout changed.
	if _, err := ParseList([]byte(`<table class="nova"><tr><td>1</td></tr></table>`), "https://b", nil); err == nil {
		t.Error("expected an error when the table is missing")
	}
}

// --- the HTTP side, against a fake Blackout ---

type fakeSite struct {
	t          *testing.T
	categorias map[string]string // categoria id → list HTML
	pages      map[string]string // task id → page HTML
	images     map[string][]byte
	fail       map[string]int // path or categoria → status code
	requests   atomic.Int32
}

func (f *fakeSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests.Add(1)
	switch {
	case r.URL.Path == "/ajax/loadtask.php":
		if r.Method != http.MethodPost || r.FormValue("gin") != "hash" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		cat := r.FormValue("task")
		if code := f.fail[cat]; code != 0 {
			w.WriteHeader(code)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
		w.Write(latin1(f.t, f.categorias[cat]))
	case r.URL.Path == "/view.php":
		page, ok := f.pages[r.URL.Query().Get("q")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
		w.Write(latin1(f.t, page))
	default:
		if code := f.fail[r.URL.Path]; code != 0 {
			w.WriteHeader(code)
			return
		}
		img, ok := f.images[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(img)
	}
}

func listHTML(rows ...[3]string) string {
	var b strings.Builder
	b.WriteString(`<table class="listaTarefas">`)
	for _, r := range rows {
		fmt.Fprintf(&b, `<tr><td><img src="i.png"></td><td>%s</td><td><a href="?q=tarefas&t=%s&g=hash">%s</a></td><td>10/04/2027</td><td>08:00</td></tr>`, r[0], r[1], r[2])
	}
	b.WriteString(`</table>`)
	return b.String()
}

func newFake(t *testing.T) (*fakeSite, *Source) {
	f := &fakeSite{
		t: t,
		categorias: map[string]string{
			"art":   listHTML([3]string{"001", "a1", "Dança das Cadeiras"}),
			"rua":   listHTML([3]string{"002", "b2", "Botões"}),
			"todos": listHTML([3]string{"001", "a1", "Dança das Cadeiras"}, [3]string{"002", "b2", "Botões"}, [3]string{"003", "c3", "Relíquia Secreta"}),
		},
		pages:  map[string]string{},
		images: map[string][]byte{},
		fail:   map[string]int{},
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, New(srv.URL, "hash", []string{"art", "rua"}, saoPaulo)
}

func TestListAgainstFakeSite(t *testing.T) {
	_, s := newFake(t)
	ls, err := s.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 3 {
		t.Fatalf("got %d listings", len(ls))
	}
	byID := map[string]source.Listing{}
	for _, l := range ls {
		byID[l.OrganizerID] = l
	}
	if byID["a1"].CategoriaID != "art" || byID["b2"].CategoriaID != "rua" {
		t.Errorf("categorias = %q %q", byID["a1"].CategoriaID, byID["b2"].CategoriaID)
	}
	// Only seen in "todos": unmapped categoria.
	if byID["c3"].CategoriaID != "" {
		t.Errorf("c3 should be unmapped, got %q", byID["c3"].CategoriaID)
	}
	// ISO-8859-1 decoded correctly.
	if byID["a1"].Title != "Dança das Cadeiras" || byID["c3"].Title != "Relíquia Secreta" {
		t.Errorf("titles = %q %q", byID["a1"].Title, byID["c3"].Title)
	}
	if !strings.HasPrefix(byID["a1"].Link, s.BaseURL+"/view.php?q=a1") {
		t.Errorf("link = %q", byID["a1"].Link)
	}
}

// Regression: an empty response (a categoria with no tasks yet) made the
// charset reader fail with EOF and was reported as a scrape error.
func TestListEmptyCategoria(t *testing.T) {
	f, s := newFake(t)
	f.categorias["rua"] = ""
	f.categorias["todos"] = f.categorias["art"]
	ls, err := s.List(context.Background())
	if err != nil {
		t.Fatalf("an empty categoria is not an error: %v", err)
	}
	if len(ls) != 1 {
		t.Errorf("got %d listings", len(ls))
	}
}

func TestListPartialFailure(t *testing.T) {
	f, s := newFake(t)
	f.fail["rua"] = http.StatusInternalServerError
	ls, err := s.List(context.Background())
	if err == nil || !strings.Contains(err.Error(), "categoria rua") {
		t.Fatalf("expected the rua error, got %v", err)
	}
	// The other categoria still works, and rua's task is still found through
	// the cross-check (as unmapped), so nothing is lost.
	if len(ls) != 3 {
		t.Fatalf("got %d listings, want 3 despite the failure", len(ls))
	}

	f.fail["todos"] = http.StatusBadGateway
	_, err = s.List(context.Background())
	if err == nil || !strings.Contains(err.Error(), "todos") {
		t.Errorf("expected the todos error, got %v", err)
	}
}

func TestFetchWithImages(t *testing.T) {
	f, s := newFake(t)
	f.pages["a1"] = taskPage("001", "DANÇA", `<p>Façam isso.</p><img src="img_content/a.jpg"><img src="img_content/missing.jpg"><img src="img_content/broken.jpg">`,
		footer([2]string{"Entrega:", "Lote 1"}, [2]string{"Pontuação:", "300 pontos"}))
	f.images["/img_content/a.jpg"] = []byte("JPEGDATA")
	f.fail["/img_content/broken.jpg"] = http.StatusInternalServerError

	l := source.Listing{OrganizerID: "a1", Link: s.BaseURL + "/view.php?q=a1"}
	raw, err := s.Fetch(context.Background(), l)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw.Body), "Façam isso.") {
		t.Errorf("body not decoded to UTF-8: %q", raw.Body)
	}
	if len(raw.Images) != 1 || string(raw.Images[0].Data) != "JPEGDATA" || raw.Images[0].ContentType != "image/jpeg" {
		t.Errorf("images = %+v", raw.Images)
	}
	if len(raw.ImageErrors) != 2 {
		t.Errorf("image errors = %v", raw.ImageErrors)
	}

	p, st := s.Parse(raw)
	if st != source.ParseOK || p.Title != "DANÇA" || p.Lote != 1 {
		t.Errorf("parse = %+v %s", p, st)
	}
}

func TestFetchErrors(t *testing.T) {
	f, s := newFake(t)
	if _, err := s.Fetch(context.Background(), source.Listing{Link: s.BaseURL + "/view.php?q=nope"}); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("404: %v", err)
	}
	if _, err := s.Fetch(context.Background(), source.Listing{Link: "://bad"}); err == nil {
		t.Error("bad url should fail")
	}

	// Too many images: only the first MaxImagesPerTask are fetched.
	var imgs strings.Builder
	for i := range MaxImagesPerTask + 3 {
		fmt.Fprintf(&imgs, `<img src="img_content/%d.jpg">`, i)
		f.images[fmt.Sprintf("/img_content/%d.jpg", i)] = []byte{byte(i)}
	}
	f.pages["many"] = taskPage("9", "MUITAS", imgs.String(), "")
	raw, err := s.Fetch(context.Background(), source.Listing{Link: s.BaseURL + "/view.php?q=many"})
	if err != nil {
		t.Fatal(err)
	}
	if len(raw.Images) != MaxImagesPerTask || len(raw.ImageErrors) != 1 {
		t.Errorf("images = %d, errors = %v", len(raw.Images), raw.ImageErrors)
	}
}

func TestTimeoutAndCancellation(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(block); srv.Close() })

	s := New(srv.URL, "hash", []string{"art"}, saoPaulo)
	s.Client.Timeout = 50 * time.Millisecond
	start := time.Now()
	_, err := s.List(context.Background())
	if err == nil {
		t.Fatal("expected a timeout")
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("a hung server must not hang the scrape (took %s)", time.Since(start))
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.Client.Timeout = time.Minute
	if _, err := s.Fetch(ctx, source.Listing{Link: srv.URL + "/view.php?q=x"}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled fetch: %v", err)
	}
}

func TestOversizedResponses(t *testing.T) {
	big := strings.Repeat("x", MaxPageBytes+10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(big))
	}))
	t.Cleanup(srv.Close)
	s := New(srv.URL, "hash", nil, saoPaulo)
	if _, err := s.Fetch(context.Background(), source.Listing{Link: srv.URL + "/view.php?q=x"}); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("oversized page: %v", err)
	}
	if _, err := s.fetchImage(context.Background(), srv.URL+"/big.jpg"); err != nil {
		t.Errorf("images have a larger limit: %v", err)
	}
	if _, err := s.fetchImage(context.Background(), "://bad"); err == nil {
		t.Error("bad image url should fail")
	}
}

func TestListBadBaseURL(t *testing.T) {
	s := New("://nope", "hash", []string{"art"}, saoPaulo)
	if _, err := s.List(context.Background()); err == nil {
		t.Error("expected error")
	}
}

func TestListUnexpectedLayout(t *testing.T) {
	f, s := newFake(t)
	f.categorias["art"] = `<table class="outra"><tr><td>?</td></tr></table>`
	_, err := s.List(context.Background())
	if err == nil || !strings.Contains(err.Error(), "table not found") {
		t.Errorf("layout change must surface as an error, got %v", err)
	}
}
