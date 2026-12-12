// Package source defines how tasks are read from an organizadora's website.
// Each organizadora gets its own implementation in a subpackage.
package source

import (
	"context"
	"time"
)

// Listing is a task as it appears in the organizadora's task list.
type Listing struct {
	// OrganizerID identifies this posting. A new OrganizerID for a known task
	// number is a new revision of that task.
	OrganizerID string
	Number      int
	NumberLabel string // as shown by the organizadora, e.g. "015"
	Title       string
	// CategoriaID is the organizer categoria, or "" if the task was only seen
	// in the cross-check listing (a categoria missing from the config).
	CategoriaID string
	Link        string
	PostedAt    time.Time // zero if the organizadora doesn't show it
}

// Image is a picture embedded in a task.
type Image struct {
	URL         string
	ContentType string
	Data        []byte
}

// Raw is a fetched task page, already decoded to UTF-8.
type Raw struct {
	Listing     Listing
	ContentType string
	Body        []byte
	Images      []Image
	// ImageErrors lists images that couldn't be fetched. Not fatal.
	ImageErrors []string
}

// ParseStatus says how complete a parse is.
type ParseStatus string

const (
	ParseOK      ParseStatus = "ok"
	ParsePartial ParseStatus = "partial"
	ParseFailed  ParseStatus = "failed"
)

// Parsed is what a source extracts from a task page.
type Parsed struct {
	Number       int
	Title        string
	Lote         int // 0 = Fora de Lote
	Instructions string
	DeliveryText string
	ScoringText  string
	MaxPoints    *int
	Body         string   // the task's text, for notifications and the panel
	ImageURLs    []string // pictures in the task body
	// Problems lists what couldn't be parsed, for ParsePartial and ParseFailed.
	Problems []string
}

// Source reads one organizadora's tasks.
type Source interface {
	// List returns the current task list. It may return listings together
	// with an error when only part of the list could be read; callers should
	// use what they got.
	List(ctx context.Context) ([]Listing, error)
	// Fetch downloads a task page and its embedded images.
	Fetch(ctx context.Context, l Listing) (Raw, error)
	// Parse extracts task details. It never fails outright: problems are
	// reported through the status and Parsed.Problems.
	Parse(raw Raw) (Parsed, ParseStatus)
}
