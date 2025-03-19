package sniffer

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"github.com/gen2brain/beeep"
	"github.com/go-rod/rod"
)

type Sniffer struct {
	g              Gincana
	scanPeriod     time.Duration
	mock           bool
	filters        []func(*GetTasksEndpoint)
	forcedCategory string
	found          chan *Task
}

func NewSniffer(gincana Gincana, scanPeriod time.Duration, mock bool, forcedCategory string, withFilters ...func(*GetTasksEndpoint)) *Sniffer {
	return &Sniffer{
		g:              gincana,
		scanPeriod:     scanPeriod,
		mock:           mock,
		forcedCategory: forcedCategory,
		filters:        withFilters,
		found:          make(chan *Task),
	}
}

func (s *Sniffer) scan() {
	c := time.Tick(s.scanPeriod)
	for range c {
		slog.Info("ticking", "time", time.Now().Format(time.RFC3339))
		tasks, err := s.g.GetTasks(s.mock, s.filters...)
		if err != nil {
			slog.Error("failed to get tasks", "err", err)
		}

		for _, task := range tasks {
			task.Filepath = "tasks/" + task.Number + "/" + task.UUID + ".pdf"

			_, err := os.Stat(task.Filepath)
			if !errors.Is(err, fs.ErrNotExist) {
				continue
			}

			if s.forcedCategory != "" {
				task.Category = s.forcedCategory
			}

			slog.Info("found", "task", task.Number, "link", task.Link)
			s.found <- &task
		}
	}
}

func (s *Sniffer) parse(task *Task) {
	go func() {
		page := rod.New().MustConnect().MustPage(task.Link).MustWaitLoad()

		go func(page *rod.Page) {
			if s.g.HTMLParser != nil {
				err := s.g.HTMLParser(task, page.MustHTML())
				if err == nil {
					slog.Info("parsed task", "num", task.Number, "source", task.Link)

					notify(task)
				}
			}
		}(page)

		go func(page *rod.Page) {
			page.MustPDF(task.Filepath)
			slog.Info("saved task", "num", task.Number, "filepath", task.Filepath)
		}(page)
	}()
}

func notify(task *Task) {
	fmt.Println(task)

	beeep.Alert(
		fmt.Sprintf("Nova Tarefa - %s", task.Number),
		task.String(),
		"",
	)
}

func (s *Sniffer) Run() {
	go s.scan()

	for {
		s.parse(<-s.found)
	}
}
