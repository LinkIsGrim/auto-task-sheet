package main

import (
	"github.com/linkisgrim/auto-task-sheet/sniffer/internal/blackout"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/vikunja"
)

func main() {
	go vikunja.Run()
	blackout.Gincana.Scan()
}
