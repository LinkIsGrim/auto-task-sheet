package main

import (
	"auto-task-sheet-sniffer/internal/blackout"
	"auto-task-sheet-sniffer/pkg/sniffer"
	"time"
)

// TODO: finish sector filters

const (
	PollingTime = 5 * time.Second
	UseMockList = false
)

func main() {
	snifferArtTasks := sniffer.NewSniffer(
		blackout.Gincana,
		PollingTime,
		UseMockList,
		"Artística",
		blackout.FromCategory(blackout.FilterArt),
		blackout.FromCategory(blackout.FilterMedia),
		blackout.FromCategory(blackout.FilterBuilding),
	)

	snifferLogicTasks := sniffer.NewSniffer(
		blackout.Gincana,
		PollingTime,
		UseMockList,
		"Charadas",
		blackout.FromCategory(blackout.FilterLogic),
	)

	go snifferArtTasks.Run()
	snifferLogicTasks.Run()
}
