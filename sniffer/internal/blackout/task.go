package blackout

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"regexp"
	"time"

	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/gincana"

	"github.com/go-rod/rod"
	"golang.org/x/net/html"
)

var BatchRegex = regexp.MustCompile(`Lote (\d)`)

type BlackoutTask struct {
	UUID         string
	Link         string
	Number       string
	Title        string
	Category     string
	PostTime     string
	PostDate     string
	ScoringInfo  string
	DeliveryInfo string
	Batch        string
	Data         []byte
}

func (t *BlackoutTask) SavePDF(filepath string) error {
	slog.Info("saving task as PDF", "num", t.Number, "path", filepath)
	rod.New().MustConnect().MustPage(t.Link).MustWaitLoad().MustPDF(filepath)
	slog.Info("saved task as PDF", "num", t.Number, "path", filepath)
	return nil
}

func (t *BlackoutTask) SavePNG(filepath string) error {
	slog.Info("saving task as PNG", "num", t.Number, "path", filepath)
	rod.New().MustConnect().MustPage(t.Link).MustWaitLoad().MustScreenshot(filepath)
	slog.Info("saved task as PNG", "num", t.Number, "path", filepath)
	return nil
}

func (t *BlackoutTask) String() string {
	var output string
	if t.Number != "" {
		output += "Tarefa " + t.Number + "\n"
	}
	if t.Category != "" {
		output += "Setor: " + t.Category + "\n"
	}
	if t.Title != "" {
		output += "Título: " + t.Title + "\n"
	}
	if t.Link != "" {
		output += "Link: " + t.Link + "\n"
	}
	if t.PostDate != "" && t.PostTime != "" {
		output += "Postada: " + t.PostDate + " às " + t.PostTime + "\n"
	}
	if t.ScoringInfo != "" {
		output += "Pontuação: " + t.ScoringInfo + "\n"
	}
	if t.DeliveryInfo != "" {
		output += "Entrega: " + t.DeliveryInfo + "\n"
	}

	return output
}

func (t *BlackoutTask) WithCategory(c string) gincana.Task {
	t.Category = c
	return t
}

func (t *BlackoutTask) Exists() bool {
	_, err := os.Stat(t.GetFilePath("pdf"))

	return !errors.Is(err, fs.ErrNotExist)
}

func (t *BlackoutTask) GetData() []byte {
	if t.Data == nil {
		t.Data = []byte(rod.New().MustConnect().MustPage(t.Link).MustWaitLoad().MustHTML())
	}
	return t.Data
}

func (t *BlackoutTask) GetFilePath(extension string) string {
	return "tasks/" + t.Number + "/" + t.UUID + "." + extension
}

func (t *BlackoutTask) GetLink() string {
	return t.Link
}

func (t *BlackoutTask) GetNumber() string {
	return t.Number
}

func (t *BlackoutTask) Parse(data []byte) (gincana.Task, error) {
	if data == nil {
		return t, fmt.Errorf("no data to parse")
	}

	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return t, fmt.Errorf("failed to parse task html")
	}

	infoTable := findElement("div", "rodape", doc)
	if infoTable == nil {
		return t, fmt.Errorf("failed to find task footer")
	}

	infoTable = findElement("table", "", infoTable)
	if infoTable == nil {
		return t, fmt.Errorf("failed to parse task info table")
	}

	tokenizer := taskInfoParser{}
	tokenizer.traverse(infoTable)

	t.ScoringInfo = tokenizer.scoringInfo
	t.DeliveryInfo = tokenizer.deliveryInfo

	return t, nil
}

func (t *BlackoutTask) ToJSON() (gincana.TaskJSON, error) {
	slog.Debug("serializing task", "num", t.Number)
	return gincana.TaskJSON{
		Link:             t.Link,
		Number:           t.Number,
		Title:            t.Title,
		LastUUID:         t.UUID,
		Sector:           t.Category,
		LastUpdated:      time.Now(),
		Batch:            t.GetBatch(),
		BoardDescription: t.String(),
	}, nil
}

func (t *BlackoutTask) GetBatch() string {
	if t.Batch == "" {
		batchMatches := BatchRegex.FindStringSubmatch(t.DeliveryInfo)

		if len(batchMatches) == 0 {
			t.Batch = "0"
		} else {
			t.Batch = batchMatches[1]
		}
	}

	return t.Batch
}

type taskInfoParser struct {
	rowIndex     int
	columnIndex  int
	scoringInfo  string
	deliveryInfo string
}

func (t *taskInfoParser) traverse(n *html.Node) {
	if n.Type == html.ElementNode {
		switch n.Data {
		case "tr":
			t.rowIndex++

			// Skip row 1 (instructions)
			if t.rowIndex == 1 {
				return
			}
		case "td":
			t.columnIndex++

			// Skip column 1 (header)
			if t.columnIndex == 1 {
				return
			}
			switch t.rowIndex {
			case 2:
				t.deliveryInfo = getText(n)
			case 3:
				t.scoringInfo = getText(n)
			}
		}
	}

	// Recursively process children
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		t.traverse(c)
	}
}
