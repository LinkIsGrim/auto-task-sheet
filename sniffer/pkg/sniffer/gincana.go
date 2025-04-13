package sniffer

import (
	"log/slog"
	"time"

	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/gincana"
)

type Gincana struct {
	DisplayName string
	Mock        bool
	TaskList    gincana.TaskList
	Sniffers    []*Sniffer
	// Time between scans, only after scans for each sniffer have run
	PollingPeriod time.Duration
	// Time between scanning for each sniffer
	PollingInterval time.Duration
}

func (g *Gincana) GetTasks(filters ...func(*gincana.TaskList)) []gincana.Task {
	var tasks = []gincana.Task{}

	for _, f := range filters {
		f(&g.TaskList)
		taskData, err := g.TaskList.Collect(g.Mock)
		if err != nil {
			slog.Error("Sniffer: failed to get raw task list data", "err", err)
			continue
		}

		taskList, err := g.TaskList.Parse(taskData)
		if err != nil {
			slog.Error("Sniffer: failed to parse task list from raw data", "err", err)
			continue
		}

		tasks = append(tasks, taskList...)
	}

	return tasks
}

func (g *Gincana) Scan() {
	ticker := time.NewTicker(g.PollingInterval)
	for range ticker.C {
		slog.Info("Sniffer: ticking", "gincana", g.DisplayName, "time", time.Now().Format(time.RFC3339))
		counter := 0
		for range time.Tick(g.PollingInterval) {
			sniffer := g.Sniffers[counter]
			slog.Debug("Sniffer: sniffing", "gincana", g.DisplayName, "time", time.Now().Format(time.RFC3339), "category", sniffer.category)
			sniffer.Run(g)
			ticker.Reset(g.PollingPeriod)
			counter++
			if counter >= len(g.Sniffers) {
				break
			}
		}
	}
}
