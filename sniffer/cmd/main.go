package main

import (
	"auto-task-sheet-sniffer/internal/blackout"
	"auto-task-sheet-sniffer/pkg/sniffer"
	"time"
)

// TODO: sector filters

func main() {
	snifferArtTasks := sniffer.NewSniffer(
		blackout.Gincana,
		5*time.Second,
		false,
		"Artística",
		blackout.FromCategory(blackout.FilterArt),
		blackout.FromCategory(blackout.FilterMedia),
		blackout.FromCategory(blackout.FilterBuilding),
	)

	snifferArtTasks.Run()
}
