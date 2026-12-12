// Package blackout reads tasks from Equipe Blackout's website.
//
// The task list comes from POST /ajax/loadtask.php (one request per
// categoria, because the list's categoria column is an icon, not text), and
// each task's printable page from /view.php?q=<id>. Pages are ISO-8859-1.
package blackout

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"

	"github.com/linkisgrim/auto-task-sheet/internal/source"
)

// Defaults for network limits.
const (
	DefaultTimeout   = 15 * time.Second
	MaxPageBytes     = 5 << 20
	MaxImageBytes    = 15 << 20
	MaxImagesPerTask = 20
)

// Source implements source.Source for Blackout.
type Source struct {
	BaseURL     string
	GincanaHash string
	// Categorias are the organizer categoria IDs to list, in order.
	Categorias []string
	Location   *time.Location
	Client     *http.Client
}

// New returns a Source with a client that has sensible timeouts.
func New(baseURL, gincanaHash string, categorias []string, loc *time.Location) *Source {
	return &Source{
		BaseURL:     strings.TrimRight(baseURL, "/"),
		GincanaHash: gincanaHash,
		Categorias:  categorias,
		Location:    loc,
		Client:      &http.Client{Timeout: DefaultTimeout},
	}
}

var _ source.Source = (*Source)(nil)

// List reads every configured categoria, then the "todos" listing as a
// cross-check: a task that only appears there belongs to a categoria the
// config doesn't know, and is returned with CategoriaID "".
//
// A failing categoria doesn't stop the others; its error is returned joined
// with the listings that did work.
func (s *Source) List(ctx context.Context) ([]source.Listing, error) {
	var (
		out  []source.Listing
		seen = map[string]bool{}
		errs []error
	)
	for _, cat := range s.Categorias {
		ls, err := s.listCategoria(ctx, cat)
		if err != nil {
			errs = append(errs, fmt.Errorf("categoria %s: %w", cat, err))
			continue
		}
		for _, l := range ls {
			if !seen[l.OrganizerID] {
				seen[l.OrganizerID] = true
				out = append(out, l)
			}
		}
	}
	all, err := s.listCategoria(ctx, "todos")
	if err != nil {
		errs = append(errs, fmt.Errorf("todos: %w", err))
	}
	for _, l := range all {
		if !seen[l.OrganizerID] {
			seen[l.OrganizerID] = true
			l.CategoriaID = ""
			out = append(out, l)
		}
	}
	return out, errors.Join(errs...)
}

func (s *Source) listCategoria(ctx context.Context, cat string) ([]source.Listing, error) {
	form := url.Values{"gin": {s.GincanaHash}, "task": {cat}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL+"/ajax/loadtask.php", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	body, _, err := s.get(req, MaxPageBytes, true)
	if err != nil {
		return nil, err
	}
	ls, err := ParseList(body, s.BaseURL, s.Location)
	if err != nil {
		return nil, err
	}
	for i := range ls {
		ls[i].CategoriaID = cat
	}
	return ls, nil
}

// Fetch downloads the task's printable page and the images in its body.
// Image failures are recorded in Raw.ImageErrors, not returned.
func (s *Source) Fetch(ctx context.Context, l source.Listing) (source.Raw, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.Link, nil)
	if err != nil {
		return source.Raw{}, err
	}
	body, ct, err := s.get(req, MaxPageBytes, true)
	if err != nil {
		return source.Raw{}, err
	}
	raw := source.Raw{Listing: l, ContentType: ct, Body: body}

	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return raw, nil // Parse will report it
	}
	urls := imageURLs(doc, l.Link)
	if len(urls) > MaxImagesPerTask {
		raw.ImageErrors = append(raw.ImageErrors, fmt.Sprintf("%d images, only the first %d fetched", len(urls), MaxImagesPerTask))
		urls = urls[:MaxImagesPerTask]
	}
	for _, u := range urls {
		img, err := s.fetchImage(ctx, u)
		if err != nil {
			raw.ImageErrors = append(raw.ImageErrors, fmt.Sprintf("%s: %v", u, err))
			continue
		}
		raw.Images = append(raw.Images, img)
	}
	return raw, nil
}

func (s *Source) fetchImage(ctx context.Context, u string) (source.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return source.Image{}, err
	}
	data, ct, err := s.get(req, MaxImageBytes, false)
	if err != nil {
		return source.Image{}, err
	}
	return source.Image{URL: u, ContentType: ct, Data: data}, nil
}

// get performs a request and returns the body, decoded to UTF-8 if decode is set.
func (s *Source) get(req *http.Request, limit int64, decode bool) ([]byte, string, error) {
	req.Header.Set("User-Agent", "auto-task-sheet (+https://github.com/LinkIsGrim/auto-task-sheet)")
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%s %s: HTTP %d", req.Method, req.URL, resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(b)) > limit {
		return nil, "", fmt.Errorf("%s is larger than %d bytes", req.URL, limit)
	}
	// An empty body is valid (a categoria without tasks) and can't be
	// charset-sniffed.
	if decode && len(b) > 0 {
		r, err := charset.NewReader(bytes.NewReader(b), ct)
		if err != nil {
			return nil, "", fmt.Errorf("decode %s: %w", req.URL, err)
		}
		if b, err = io.ReadAll(r); err != nil {
			return nil, "", err
		}
	}
	return b, ct, nil
}

// Parse extracts task details from a decoded task page.
func (s *Source) Parse(raw source.Raw) (source.Parsed, source.ParseStatus) {
	return ParseTask(raw.Body, raw.Listing.Link)
}

var (
	linkIDRe    = regexp.MustCompile(`[?&]t=([0-9a-fA-F]+)`)
	nroRe       = regexp.MustCompile(`(\d+)`)
	loteRe      = regexp.MustCompile(`(?i)\blote\s*(?:n[º°o.]?\s*)?(\d+)`)
	pointsRe    = regexp.MustCompile(`(?i)(\d{1,3}(?:\.\d{3})+|\d+)\s*(?:pontos|pts|pto)`)
	dateLayout  = "02/01/2006 15:04"
	spaceRe     = regexp.MustCompile(`[ \t\x{a0}]+`)
	blankLineRe = regexp.MustCompile(`\n{3,}`)
)

// ParseList parses the listaTarefas table returned by loadtask.php.
// Rows without a task link are skipped; repeated postings are deduplicated.
func ParseList(body []byte, baseURL string, loc *time.Location) ([]source.Listing, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	table := find(doc, func(n *html.Node) bool { return isElem(n, "table") && hasClass(n, "listaTarefas") })
	if table == nil {
		// An empty categoria has no table at all; anything else with rows
		// means the layout changed.
		if !bytes.Contains(body, []byte("<tr")) {
			return nil, nil
		}
		return nil, errors.New("task list table not found")
	}
	if loc == nil {
		loc = time.UTC
	}
	var out []source.Listing
	seen := map[string]bool{}
	for _, tr := range findAll(table, func(n *html.Node) bool { return isElem(n, "tr") }) {
		tds := children(tr, "td")
		if len(tds) < 3 {
			continue
		}
		a := find(tds[2], func(n *html.Node) bool { return isElem(n, "a") })
		if a == nil {
			continue // header row
		}
		m := linkIDRe.FindStringSubmatch(attr(a, "href"))
		if m == nil {
			continue
		}
		id := m[1]
		if seen[id] {
			continue
		}
		seen[id] = true
		label := cleanInline(textOf(tds[1]))
		num, _ := strconv.Atoi(nroRe.FindString(label))
		l := source.Listing{
			OrganizerID: id,
			Number:      num,
			NumberLabel: label,
			Title:       cleanInline(textOf(a)),
			Link:        baseURL + "/view.php?q=" + id,
		}
		if len(tds) >= 5 {
			when := cleanInline(textOf(tds[3])) + " " + cleanInline(textOf(tds[4]))
			if t, err := time.ParseInLocation(dateLayout, when, loc); err == nil {
				l.PostedAt = t
			}
		}
		out = append(out, l)
	}
	return out, nil
}

// ParseTask parses a printable task page (view.php).
func ParseTask(body []byte, pageURL string) (source.Parsed, source.ParseStatus) {
	var p source.Parsed
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		p.Problems = append(p.Problems, "html: "+err.Error())
		return p, source.ParseFailed
	}

	if n := findClass(doc, "div", "nroTarefa"); n != nil {
		p.Number, _ = strconv.Atoi(nroRe.FindString(textOf(n)))
	}
	if n := findClass(doc, "div", "tituloTarefa"); n != nil {
		p.Title = cleanInline(textOf(n))
	}
	if n := findClass(doc, "div", "conteudo"); n != nil {
		p.Body = blockText(n)
	}
	p.ImageURLs = imageURLs(doc, pageURL)

	footer := findClass(doc, "div", "rodape")
	if footer != nil {
		for _, tr := range findAll(footer, func(n *html.Node) bool { return isElem(n, "tr") }) {
			tds := children(tr, "td")
			if len(tds) < 2 {
				continue
			}
			label := strings.ToLower(strings.TrimSuffix(cleanInline(textOf(tds[0])), ":"))
			value := cleanInline(textOf(tds[1]))
			switch {
			case strings.HasPrefix(label, "instru"):
				p.Instructions = value
			case strings.HasPrefix(label, "entrega"):
				p.DeliveryText = value
			case strings.HasPrefix(label, "pontua"):
				p.ScoringText = value
			}
		}
	}

	if m := loteRe.FindStringSubmatch(p.DeliveryText); m != nil {
		p.Lote, _ = strconv.Atoi(m[1])
	}
	if m := pointsRe.FindStringSubmatch(p.ScoringText); m != nil {
		v, err := strconv.Atoi(strings.ReplaceAll(m[1], ".", ""))
		if err == nil {
			p.MaxPoints = &v
		}
	}

	if p.Number == 0 {
		p.Problems = append(p.Problems, "número da tarefa não encontrado")
	}
	if p.Title == "" {
		p.Problems = append(p.Problems, "título não encontrado")
	}
	if footer == nil {
		p.Problems = append(p.Problems, "rodapé (div.rodape) não encontrado")
	} else {
		if p.DeliveryText == "" {
			p.Problems = append(p.Problems, "entrega não encontrada no rodapé")
		}
		if p.ScoringText == "" {
			p.Problems = append(p.Problems, "pontuação não encontrada no rodapé")
		} else if p.MaxPoints == nil {
			p.Problems = append(p.Problems, "pontuação máxima não reconhecida: "+p.ScoringText)
		}
	}

	switch {
	case p.Number == 0 && p.Title == "" && footer == nil:
		return p, source.ParseFailed
	case len(p.Problems) > 0:
		return p, source.ParsePartial
	default:
		return p, source.ParseOK
	}
}

// imageURLs returns the absolute URLs of the images in the task body
// (div.conteudo), ignoring the page's logos and decorations.
func imageURLs(doc *html.Node, pageURL string) []string {
	body := findClass(doc, "div", "conteudo")
	if body == nil {
		return nil
	}
	base, _ := url.Parse(pageURL)
	var out []string
	for _, img := range findAll(body, func(n *html.Node) bool { return isElem(n, "img") }) {
		src := strings.TrimSpace(attr(img, "src"))
		if src == "" || strings.HasPrefix(src, "data:") {
			continue
		}
		u, err := url.Parse(src)
		if err != nil {
			continue
		}
		if base != nil {
			u = base.ResolveReference(u)
		}
		if s := u.String(); !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// --- small HTML helpers ---

func isElem(n *html.Node, tag string) bool { return n.Type == html.ElementNode && n.Data == tag }

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(attr(n, "class")), class)
}

func findClass(n *html.Node, tag, class string) *html.Node {
	return find(n, func(n *html.Node) bool { return isElem(n, tag) && hasClass(n, class) })
}

func find(n *html.Node, match func(*html.Node) bool) *html.Node {
	if match(n) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := find(c, match); f != nil {
			return f
		}
	}
	return nil
}

func findAll(n *html.Node, match func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if match(n) {
			out = append(out, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return out
}

func children(n *html.Node, tag string) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if isElem(c, tag) {
			out = append(out, c)
		}
	}
	return out
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch {
		case n.Type == html.TextNode:
			b.WriteString(n.Data)
		case n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style"):
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

var blockTags = map[string]bool{"div": true, "p": true, "br": true, "li": true, "tr": true, "h1": true, "h2": true, "h3": true, "h4": true}

// blockText renders text with line breaks at block elements.
func blockText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch {
		case n.Type == html.TextNode:
			b.WriteString(strings.ReplaceAll(n.Data, "\n", " "))
		case n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style"):
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == html.ElementNode && blockTags[n.Data] {
			b.WriteString("\n")
		}
	}
	walk(n)
	lines := strings.Split(b.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(spaceRe.ReplaceAllString(l, " "))
	}
	out := blankLineRe.ReplaceAllString(strings.Join(lines, "\n"), "\n\n")
	return strings.TrimSpace(out)
}

func cleanInline(s string) string {
	return strings.TrimSpace(spaceRe.ReplaceAllString(strings.Join(strings.Fields(s), " "), " "))
}
