package main

import (
	"github.com/linkisgrim/auto-task-sheet/sniffer/internal/blackout"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/telegram"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/vikunja"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/watcher"
)

func main() {
	go vikunja.Run()
	go telegram.Run()
	go watcher.Run()
	blackout.Gincana.Scan()
}
