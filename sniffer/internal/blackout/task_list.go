package blackout

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/gincana"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

type BlackoutTaskList struct {
	URL         string
	ContentType string
	FormData    map[string]string
	MockPath    string
}

func (t *BlackoutTaskList) getBodyFromURL() ([]byte, error) {
	// Prepare form data
	formData := url.Values{}
	for key, value := range t.FormData {
		formData.Set(key, value)
	}

	// Create the request
	req, err := http.NewRequest("POST", t.URL, strings.NewReader(formData.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set the Content-Type header
	req.Header.Set("Content-Type", t.ContentType)

	// Create HTTP client and execute request
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	// Detect and convert encoding to UTF-8
	reader, err := charset.NewReader(resp.Body, resp.Header.Get("Content-Type"))
	if err != nil {
		return nil, fmt.Errorf("failed to create charset reader: %w", err)
	}

	// Read the response
	body, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	return body, nil
}

func (t *BlackoutTaskList) Collect(mock bool) ([]byte, error) {
	var (
		body []byte
		err  error
	)
	if mock {
		body, err = os.ReadFile(t.MockPath)
	} else {
		body, err = t.getBodyFromURL()
	}

	return body, err
}

func (t *BlackoutTaskList) Parse(data []byte) ([]gincana.Task, error) {
	if data == nil {
		return nil, fmt.Errorf("no data to parse")
	}

	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	tokenizer := taskListParser{}

	table := findElement("table", "listaTarefas", doc)
	if table != nil {
		tokenizer.traverse(table)
	}

	return tokenizer.tasks, nil
}

type taskListParser struct {
	tasks       []gincana.Task
	taskNums    []string
	currentTask *BlackoutTask
	columnIndex int
	isHeader    bool
}

func (t *taskListParser) traverse(n *html.Node) {
	if n.Type == html.ElementNode {
		switch n.Data {
		case "tr":
			// Reset for new row
			t.currentTask = &BlackoutTask{}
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
		if !t.currentTask.Exists() {
			t.tasks = append(t.tasks, t.currentTask)
			t.taskNums = append(t.taskNums, t.currentTask.Number)
		}
	}
}
