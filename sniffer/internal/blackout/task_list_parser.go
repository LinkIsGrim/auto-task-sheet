package blackout

import (
	"auto-task-sheet-sniffer/pkg/sniffer"
	"strings"

	"golang.org/x/net/html"
)

// Grok 3 one-shot this, programming is dead.

type taskListParser struct {
	tasks       []sniffer.Task
	currentTask sniffer.Task
	columnIndex int
	isHeader    bool
}

func (t *taskListParser) traverse(n *html.Node) {
	if n.Type == html.ElementNode {
		switch n.Data {
		case "tr":
			// Reset for new row
			t.currentTask = sniffer.Task{}
			t.columnIndex = 0
			// Check if this is the header row
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode && c.Data == "td" {
					for gc := c.FirstChild; gc != nil; gc = gc.NextSibling {
						if gc.Type == html.ElementNode && gc.Data == "strong" {
							t.isHeader = true
							return
						}
					}
				}
			}
			t.isHeader = false
		case "td":
			if !t.isHeader {
				t.columnIndex++
				// Skip column 1 (Categoria)
				if t.columnIndex == 1 {
					return
				}
				// Process subsequent columns
				if n.FirstChild != nil {
					switch t.columnIndex {
					case 2: // Nº
						t.currentTask.Number = strings.TrimSpace(getText(n))
					case 3: // Tarefa
						for c := n.FirstChild; c != nil; c = c.NextSibling {
							if c.Type == html.ElementNode && c.Data == "a" {
								t.currentTask.Title = strings.TrimSpace(getText(c))
								for _, attr := range c.Attr {
									if attr.Key == "href" {
										taskID := idMatcher.FindAllStringSubmatch(attr.Val, -1)[0][1]
										t.currentTask.Link = viewTaskEndpoint + taskID
										t.currentTask.UUID = taskID
									}
								}
							}
						}
					case 4: // Data
						t.currentTask.PostDate = strings.TrimSpace(getText(n))
					case 5: // Horário
						t.currentTask.PostTime = strings.TrimSpace(getText(n))
					}
				}
			}
		}
	}

	// Recursively process children
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		t.traverse(c)
	}

	// Append task when row is fully processed
	if n.Type == html.ElementNode && n.Data == "tr" && !t.isHeader && t.currentTask.Number != "" {
		t.tasks = append(t.tasks, t.currentTask)
	}
}

func parseTaskTable(htmlContent string) ([]sniffer.Task, error) {
	doc, err := html.Parse(strings.NewReader(htmlContent))
	if err != nil {
		return nil, err
	}

	tokenizer := taskListParser{}

	// Find the table with class "listaTarefas"
	table := findElement("table", "listaTarefas", doc)
	if table != nil {
		tokenizer.traverse(table)
	}

	return tokenizer.tasks, nil
}
