package main

import (
	"auto-task-sheet-sniffer/internal/blackout"
	"auto-task-sheet-sniffer/pkg/sniffer"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/gen2brain/beeep"
	"github.com/go-rod/rod"
)

// TODO: sector filters
// TODO: re-evaluate if parsing is within sniffer scope

const UseMock = false
const ScanPeriod = 5 * time.Second

var chanTaskMetadata = make(chan *sniffer.Task)
var chanTaskData = make(chan *sniffer.Task)

// Three goroutines:
// scan -> GetTasks() and send to metadata channel
// save -> pull from metadata, save PDF, send to data channel
// parse -> pull from data and write/parse

func scan() {
	c := time.Tick(ScanPeriod)
	for range c {
		slog.Info("ticking", "time", time.Now().Format(time.RFC3339))
		tasks, err := blackout.Gincana.GetTasks(UseMock, blackout.FromCategory(blackout.FilterAll))
		if err != nil {
			slog.Error("failed to get tasks", "err", err)
		}

		for _, task := range tasks {
			slog.Info("found", "task", task.Number, "link", task.Link)
			chanTaskMetadata <- &task
		}
	}
}

func save() {
	for task := range chanTaskMetadata {
		go saveTaskPDF(task)
	}
}

func saveTaskPDF(task *sniffer.Task) {
	taskFilePath := "tasks/" + task.Number + "/" + task.UUID + ".pdf"

	_, err := os.Stat(taskFilePath)
	if os.IsNotExist(err) {
		page := rod.New().MustConnect().MustPage(task.Link).MustWaitLoad()

		task.Data = page.MustHTML()
		chanTaskData <- task
		page.MustPDF(taskFilePath)
		slog.Info("saved task", "num", task.Number, "filepath", taskFilePath)
	}
}

func main() {
	go scan()

	go save()

	for task := range chanTaskData {
		task.ParseInfo(blackout.FromHTML(task.Data))
		fmt.Printf("%s", task)
		beeep.Alert(
			fmt.Sprintf("Nova Tarefa - %s", task.Number),
			task.String(),
			"",
		)
	}
}
