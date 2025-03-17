package sniffer

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"golang.org/x/net/html/charset"
)

type Gincana struct {
	GetTasksEndpoint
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
		responseBody []byte
		err          error
	)

	for _, filter := range filters {
		filter(g)
	}

	if fromMock {
		responseBody, err = os.ReadFile(g.MockFilePath)
	} else {
		responseBody, err = g.getBodyFromURL()
	}

	if err != nil {
		return nil, fmt.Errorf("failed to read response body, mocked: %v: %w", fromMock, err)
	}

	tasks, err := g.FilterFunc(string(responseBody))
	if err != nil {
		return nil, fmt.Errorf("failed to filter: %w", err)
	}

	return tasks, nil
}

type Task struct {
	Link     string
	Number   string
	Title    string
	Category string
	Time     string
	Date     string
}

func (t Task) String() string {
	return fmt.Sprintf("Tarefa %s - %s\nLink: %s\nPostada %s às %s", t.Number, t.Title, t.Link, t.Date, t.Time)
}
