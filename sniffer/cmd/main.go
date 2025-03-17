package main

import (
	"auto-task-sheet-sniffer/internal/blackout"
	"fmt"
	"time"
)

// TODO: sector filters
// TODO: re-evaluate if parsing is within sniffer scope

const UseMock = true
const ScanPeriod = 5 * time.Second

func main() {
	c := time.Tick(ScanPeriod)
	for range c {
		fmt.Printf("Time is: %s\n", time.Now().Format(time.RFC3339))
		tasks, err := blackout.Gincana.GetTasks(UseMock, blackout.FromCategory(blackout.FilterAll))
		if err != nil {
			fmt.Println("Error:", err)
		}

		for _, task := range tasks {
			fmt.Printf("Task: %+v\n", task)
		}
	}
}
