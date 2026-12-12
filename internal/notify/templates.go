package notify

import (
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/db"
)

// MaxBodyRunes bounds the task text included in a message, so the whole
// message stays under Telegram's limit without cutting an HTML tag.
const MaxBodyRunes = 2500

// TaskMessageKind selects the headline of a task message.
type TaskMessageKind int

const (
	// KindNew is the first message about a task.
	KindNew TaskMessageKind = iota
	// KindRevision announces a new posting of a known task.
	KindRevision
	// KindDetails follows up a minimal message once details are available.
	KindDetails
	// KindUnreadable is sent when the page couldn't be fetched or parsed.
	KindUnreadable
)

// TaskMessage renders a task notification in Portuguese, as Telegram HTML.
func TaskMessage(t db.Task, kind TaskMessageKind, loc *time.Location) string {
	var b strings.Builder
	title := fmt.Sprintf("Tarefa %s — %s", t.NumberLabel, t.Title)
	switch kind {
	case KindNew:
		fmt.Fprintf(&b, "🆕 <b>%s</b>\n", esc(title))
	case KindRevision:
		fmt.Fprintf(&b, "✏️ <b>%s</b>\nA tarefa foi atualizada (revisão %d).\n", esc(title), t.Revision)
	case KindDetails:
		fmt.Fprintf(&b, "📄 <b>%s</b>\nDetalhes da tarefa:\n", esc(title))
	case KindUnreadable:
		fmt.Fprintf(&b, "⚠️ <b>%s</b>\nNão consegui ler os detalhes. Abra o link.\n", esc(title))
	}

	setor := t.SetorName
	if t.Subsetor != "" {
		setor += " · " + t.Subsetor
	}
	fmt.Fprintf(&b, "Setor: %s", esc(setor))
	if t.CategoriaName != "" {
		fmt.Fprintf(&b, " (categoria %s)", esc(t.CategoriaName))
	} else {
		b.WriteString(" (categoria não mapeada)")
	}
	b.WriteString("\n")

	if kind != KindUnreadable && t.Parsed != nil {
		if t.Lote > 0 {
			fmt.Fprintf(&b, "📦 Lote %d\n", t.Lote)
		} else {
			b.WriteString("🏃 Fora de Lote\n")
		}
		if p := t.Parsed; p.DeliveryText != "" {
			fmt.Fprintf(&b, "⏰ Entrega: %s\n", esc(p.DeliveryText))
		}
		if p := t.Parsed; p.ScoringText != "" {
			fmt.Fprintf(&b, "🏆 Pontuação: %s\n", esc(p.ScoringText))
		}
		if n := len(t.Parsed.ImageURLs); n > 0 {
			fmt.Fprintf(&b, "📷 %d %s na tarefa\n", n, plural(n, "imagem", "imagens"))
		}
	}
	if t.PostedAt != nil {
		fmt.Fprintf(&b, "🕒 Postada %s\n", t.PostedAt.In(loc).Format("02/01 15:04"))
	}
	fmt.Fprintf(&b, "🔗 %s\n", esc(t.Link))

	if kind != KindUnreadable && kind != KindRevision && t.Parsed != nil && t.Parsed.Body != "" {
		fmt.Fprintf(&b, "\n%s", esc(Truncate(t.Parsed.Body, MaxBodyRunes)))
	}
	return strings.TrimRight(b.String(), "\n")
}

// AlertMessage renders an operational alert for the admin chat.
func AlertMessage(title string, lines ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "🚨 <b>%s</b>", esc(title))
	for _, l := range lines {
		fmt.Fprintf(&b, "\n• %s", esc(Truncate(l, 500)))
	}
	return b.String()
}

func esc(s string) string { return html.EscapeString(s) }

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
