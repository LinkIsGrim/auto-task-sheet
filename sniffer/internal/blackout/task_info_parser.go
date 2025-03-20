package blackout

import (
	"auto-task-sheet-sniffer/pkg/sniffer"
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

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

func parseTaskInfo(task *sniffer.Task, htmlContent string) error {
	doc, err := html.Parse(strings.NewReader(htmlContent))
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

	task.ScoringInfo = tokenizer.scoringInfo
	task.DeliveryInfo = tokenizer.deliveryInfo

	return nil
}
