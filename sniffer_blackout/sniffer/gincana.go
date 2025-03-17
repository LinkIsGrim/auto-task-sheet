package sniffer

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type Gincana struct {
	GetTasksEndpoint
}

type GetTasksEndpoint struct {
	Url         string
	Method      string
	FormData    map[string]string
	ContentType string
}

func (g *GetTasksEndpoint) SetFormDataKey(k, v string) {
	g.FormData[k] = v
}

func (g *GetTasksEndpoint) GetTasks(filterFunc func([]byte) []Task) ([]Task, error) {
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

	// Read the response
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	return filterFunc(body), nil
}

type Task struct {
	Link     string
	Number   string
	Title    string
	Category string
	Time     string
}

func (t Task) String() string {
	return fmt.Sprintf("Tarefa %s - %s\nLink: %s\nPostada %s", t.Number, t.Title, t.Link, t.Time)
}
