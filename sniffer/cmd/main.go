package main

import (
	"log/slog"
	"os"
	"strings"

	"github.com/linkisgrim/auto-task-sheet/sniffer/internal/blackout"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/telegram"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/vikunja"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/watcher"
)

func main() {
	if strings.EqualFold(os.Getenv("DRY_RUN"), "true") {
		slog.Info("MAIN: Dry-run enabled, no messages will be sent and no tasks will be posted")
	}
	go vikunja.Run()
	go telegram.Run()
	go watcher.Run()

	blackout.Gincana.Scan()
}
