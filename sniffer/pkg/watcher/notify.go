package watcher

import (
	"encoding/json"
	"log/slog"
	"os"
	"time"

	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/gincana"
)

type notificationService struct {
	name string
	c    chan *gincana.TaskJSON
}

type postService struct {
	name string
	c    chan *gincana.TaskJSON
}

var (
	notifyChans = []*notificationService{}
	postChans   = []*postService{}
)

func RegisterNotificationService(name string) chan *gincana.TaskJSON {
	slog.Info("Watcher: registering notification service", "name", name)
	service := &notificationService{
		name: name,
		c:    make(chan *gincana.TaskJSON),
	}

	notifyChans = append(notifyChans, service)
	return service.c
}

func RegisterPostService(name string) chan *gincana.TaskJSON {
	slog.Info("Watcher: registering posting service", "name", name)
	service := &postService{
		name: name,
		c:    make(chan *gincana.TaskJSON),
	}

	postChans = append(postChans, service)
	return service.c
}

func readTask(t *gincana.TaskJSON) (shouldNotify, shouldPost bool) {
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
			slog.Error("Watcher: failed to read task file", "path", taskPath, "err", err.Error())
			continue
		}

		err = json.Unmarshal(data, &t)
		if err != nil {
			slog.Error("Watcher: failed to unmarshal task file", "path", taskPath, "err", err.Error())
		}

		notify, post := readTask(&t)
		if notify {
			for _, s := range notifyChans {
				slog.Debug("Watcher: sending task to notification service", "service", s.name)
				s.c <- &t
			}
		}
		if post {
			for _, s := range postChans {
				slog.Debug("Watcher: sending task to post service", "service", s.name)
				s.c <- &t
			}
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
		slog.Debug("Watcher: scanning")
		Scan()
	}
}
