package main

import (
	"auto-task-sheet-sniffer/blackout"
	"fmt"
)

// TODO: sector filters
// TODO: re-evaluate if parsing is within sniffer scope

const UseMock = false

func main() {
	tasks, err := blackout.Gincana.GetTasks(UseMock, blackout.FromCategory(blackout.FilterAll))
	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	for _, task := range tasks {
		fmt.Printf("Task: %+v\n", task)
	}
}
