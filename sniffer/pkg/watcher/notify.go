package watcher

import (
	"encoding/json"
	"log/slog"
	"os"
	"time"

	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/gincana"
)

var NotifyChan = make(chan *gincana.TaskJSON)
var PostChan = make(chan *gincana.TaskJSON)

func parseTask(t *gincana.TaskJSON) (shouldNotify, shouldPost bool) {
	lastUpdated := time.Since(t.LastUpdated)
	lastRead := time.Since(t.LastRead)
	lastPosted := time.Since(t.LastPosted)

	slog.Debug("Watcher: parsing", "num", t.Number, "last_read", lastRead, "last_posted", lastPosted, "last_updated", lastUpdated)

	return lastRead >= lastUpdated, lastPosted >= lastUpdated
}

func Scan() {
	dirs, err := os.ReadDir("tasks")
	if err != nil {
		slog.Error("Watcher: failed to read task folder", "err", err.Error())
		return
	}

	for _, dir := range dirs {
		var t gincana.TaskJSON
		taskPath := "tasks/" + dir.Name() + "/task.json"

		data, err := os.ReadFile(taskPath)
		if err != nil {
			slog.Error("failed to read task file", "path", taskPath, "err", err.Error())
			continue
		}

		err = json.Unmarshal(data, &t)
		if err != nil {
			slog.Error("failed to unmarshal task file", "path", taskPath, "err", err.Error())
		}

		notify, post := parseTask(&t)
		if notify {
			NotifyChan <- &t
		}
		if post {
			PostChan <- &t
		}
	}
}

func UpdateLastRead(path string) {
	var task gincana.TaskJSON
	data, _ := os.ReadFile(path)

	json.Unmarshal(data, &task)
	task.LastRead = time.Now()

	newData, _ := json.MarshalIndent(task, "", "    ")
	os.WriteFile(path, newData, os.ModePerm)
}

func UpdateLastPosted(path string) {
	var task gincana.TaskJSON
	data, _ := os.ReadFile(path)

	json.Unmarshal(data, &task)
	task.LastPosted = time.Now()

	newData, _ := json.MarshalIndent(task, "", "    ")
	os.WriteFile(path, newData, os.ModePerm)
}

func Run() {
	for range time.Tick(5 * time.Second) {
		slog.Info("Watcher: scanning")
		Scan()
	}
}
