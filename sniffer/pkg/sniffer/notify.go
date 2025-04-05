package sniffer

import (
	"encoding/json"
	"os"
	"time"

	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/gincana"
)

func ShouldNotify(path string) (shouldNotify bool) {
	var task gincana.TaskJSON
	data, _ := os.ReadFile(path)

	json.Unmarshal(data, &task)

	if time.Since(task.LastRead) > time.Since(task.LastUpdated) {
		shouldNotify = true
	}
	task.LastRead = time.Now()

	newData, _ := json.MarshalIndent(task, "", "    ")
	os.WriteFile(path, newData, os.ModePerm)

	return shouldNotify
}

func GetTasksToNotify() []string {
	dirs, err := os.ReadDir("tasks")
	if err != nil {
		return nil
	}

	var taskPaths = []string{}
	for _, dir := range dirs {
		taskPaths = append(taskPaths, "tasks/"+dir.Name()+"/task.json")
	}

	var tasksToNotify = []string{}
	for _, path := range taskPaths {
		if ShouldNotify(path) {
			tasksToNotify = append(tasksToNotify, path)
		}
	}

	return tasksToNotify
}
