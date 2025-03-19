package blackout

import (
	"auto-task-sheet-sniffer/pkg/sniffer"
	"strings"

	"golang.org/x/net/html"
)

// Grok 3 one-shot this, programming is dead.

func parseTaskTable(htmlContent string) ([]sniffer.Task, error) {
	doc, err := html.Parse(strings.NewReader(htmlContent))
	if err != nil {
		return nil, err
	}

	var tasks []sniffer.Task
	var currentTask sniffer.Task
	var columnIndex int
	var isHeader bool

	// Tokenizer loop
	var traverse func(*html.Node)
	traverse = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "tr":
				// Reset for new row
				currentTask = sniffer.Task{}
				columnIndex = 0
				// Check if this is the header row
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == html.ElementNode && c.Data == "td" {
						for gc := c.FirstChild; gc != nil; gc = gc.NextSibling {
							if gc.Type == html.ElementNode && gc.Data == "strong" {
								isHeader = true
								return
							}
						}
					}
				}
				isHeader = false
			case "td":
				if !isHeader {
					columnIndex++
					// Skip column 1 (Categoria)
					if columnIndex == 1 {
						return
					}
					// Process subsequent columns
					if n.FirstChild != nil {
						switch columnIndex {
						case 2: // Nº
							currentTask.Number = strings.TrimSpace(getText(n))
						case 3: // Tarefa
							for c := n.FirstChild; c != nil; c = c.NextSibling {
								if c.Type == html.ElementNode && c.Data == "a" {
									currentTask.Title = strings.TrimSpace(getText(c))
									for _, attr := range c.Attr {
										if attr.Key == "href" {
											taskID := idMatcher.FindAllStringSubmatch(attr.Val, -1)[0][1]
											currentTask.Link = viewTaskEndpoint + taskID
											currentTask.UUID = taskID
										}
									}
								}
							}
						case 4: // Data
							currentTask.PostDate = strings.TrimSpace(getText(n))
						case 5: // Horário
							currentTask.PostTime = strings.TrimSpace(getText(n))
						}
					}
				}
			}
		}

		// Recursively process children
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}

		// Append task when row is fully processed
		if n.Type == html.ElementNode && n.Data == "tr" && !isHeader && currentTask.Number != "" {
			tasks = append(tasks, currentTask)
		}
	}

	// Find the table with class "listaTarefas"
	var findTable func(*html.Node) *html.Node
	findTable = func(n *html.Node) *html.Node {
		if n.Type == html.ElementNode && n.Data == "table" {
			for _, attr := range n.Attr {
				if attr.Key == "class" && attr.Val == "listaTarefas" {
					return n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if table := findTable(c); table != nil {
				return table
			}
		}
		return nil
	}

	table := findTable(doc)
	if table != nil {
		traverse(table)
	}

	return tasks, nil
}

// Helper function to extract text from a node and its children
func getText(n *html.Node) string {
	var text string
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			text += c.Data
		} else if c.Type == html.ElementNode {
			text += getText(c)
		}
	}
	return text
}
