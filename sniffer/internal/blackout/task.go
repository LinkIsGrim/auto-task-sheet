package blackout

import (
	"bytes"
	"fmt"

	"golang.org/x/net/html"
)

type Task struct {
	UUID         string
	Link         string
	Number       string
	Title        string
	Category     string
	PostTime     string
	PostDate     string
	ScoringInfo  string
	DeliveryInfo string
	Data         string
	Filepath     string
}

func (t Task) SavePDF(filepath, filename string) error {
	return nil
}

func (t Task) String() string {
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

func (t *Task) Parse(data []byte) error {
	if data == nil {
		return fmt.Errorf("no data to parse")
	}

	t.Data = string(data)

	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to parse task html")
	}

	infoTable := findElement("div", "rodape", doc)
	if infoTable == nil {
		return fmt.Errorf("failed to find task footer")
	}

	infoTable = findElement("table", "", infoTable)
	if infoTable == nil {
		return fmt.Errorf("failed to parse task info table")
	}

	tokenizer := taskInfoParser{}
	tokenizer.traverse(infoTable)

	t.ScoringInfo = tokenizer.scoringInfo
	t.DeliveryInfo = tokenizer.deliveryInfo

	return nil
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
