package sniffer

import (
	"auto-task-sheet-sniffer/pkg/gincana"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"golang.org/x/net/html/charset"
)

type Gincana struct {
	TaskList   gincana.TaskList
	HTMLParser func(*Task, string) error
	Sniffers   []*Sniffer
}

func (g *Gincana) GetTasks() []*gincana.Task {
	return nil
}

func (g *Gincana) Scan() {
	if len(g.Sniffers) == 0 {
		return
	}

	for _, s := range g.Sniffers[:len(g.Sniffers)-2] { // evil hack for blocking on the last scan
		s.Run()
	}

	g.Sniffers[len(g.Sniffers)-1].Run()
}

type GetTasksEndpoint struct {
	Url          string
	Method       string
	FormData     map[string]string
	ContentType  string
	FilterFunc   func(htmlContent string) ([]Task, error)
	MockFilePath string
}

func (g *GetTasksEndpoint) SetFormDataKey(k, v string) {
	g.FormData[k] = v
}

func (g *GetTasksEndpoint) getBodyFromURL() ([]byte, error) {
	// Prepare form data
	formData := url.Values{}
	for key, value := range g.FormData {
		formData.Set(key, value)
	}

	// Create the request
	req, err := http.NewRequest(g.Method, g.Url, strings.NewReader(formData.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set the Content-Type header
	req.Header.Set("Content-Type", g.ContentType)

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

func (g *GetTasksEndpoint) GetTasks(fromMock bool, filters ...func(*GetTasksEndpoint)) ([]Task, error) {
	var (
		tasks        []Task
		responseBody []byte
		err          error
	)

	for _, filter := range filters {
		filter(g)

		if fromMock {
			responseBody, err = os.ReadFile(g.MockFilePath)
		} else {
			responseBody, err = g.getBodyFromURL()
		}

		if err != nil {
			return nil, fmt.Errorf("failed to read response body, mocked: %v: %w", fromMock, err)
		}

		foundTasks, err := g.FilterFunc(string(responseBody))
		if err != nil {
			return nil, fmt.Errorf("failed to filter: %w", err)
		}

		tasks = append(tasks, foundTasks...)
	}

	return tasks, nil
}

type Task struct { // TODO: move to protobuf definition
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
