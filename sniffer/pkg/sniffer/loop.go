package sniffer

import (
	"fmt"
	"log/slog"
	"path"

	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/gincana"

	"github.com/gen2brain/beeep"
)

type Sniffer struct {
	filters  []func(*gincana.TaskList)
	category string
	found    chan gincana.Task
}

func NewSniffer(withCategory string, withFilters ...func(*gincana.TaskList)) *Sniffer {
	return &Sniffer{
		category: withCategory,
		filters:  withFilters,
	}
}

func (s *Sniffer) scan(g *Gincana) {
	for _, task := range g.GetTasks(s.filters...) {

		if task.Exists() {
			continue
		}

		slog.Info("found new task", "num", task.GetNumber(), "link", task.GetLink())
		s.found <- task.WithCategory(s.category)
	}
	close(s.found)
}

func saveJSON(task gincana.Task) {
	taskJson, _ := task.ToJSON()
	slog.Debug("attempting to save json", "task", taskJson)
	if taskJson.Number != "" {
		taskJson.Save(path.Dir(task.GetFilePath("")) + "/task.json")
	}
}

func (s *Sniffer) parse(task gincana.Task) {
	if task, err := task.Parse(task.GetData()); err == nil {
		slog.Debug("parsed task", "num", task.GetNumber(), "source", task.GetLink())
	} else {
		slog.Error("failed to parse task", "num", task.GetNumber(), "err", err)
	}

	notify(task)
	saveJSON(task)

	go task.SavePDF(task.GetFilePath("pdf"))
	go task.SavePNG(task.GetFilePath("png"))
}

func notify(task gincana.Task) {
	beeep.Alert(
		fmt.Sprintf("Nova Tarefa - %s", task.GetNumber()),
		task.String(),
		"",
	)
}

func (s *Sniffer) Run(g *Gincana) {
	s.found = make(chan gincana.Task)
	go s.scan(g)

	for t := range s.found {
		s.parse(t)
	}
}
