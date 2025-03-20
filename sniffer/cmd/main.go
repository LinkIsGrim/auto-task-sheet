package main

import (
	"auto-task-sheet-sniffer/internal/blackout"
	"auto-task-sheet-sniffer/pkg/sniffer"
	"time"
)

const (
	PollingTime = 5 * time.Second
	UseMockList = false
)

func main() {
	blackout.Gincana.Sniffers = append(blackout.Gincana.Sniffers,
		sniffer.NewSniffer(
			blackout.Gincana,
			PollingTime,
			UseMockList,
			"Artística",
			blackout.FromCategory(blackout.FilterArt),
			blackout.FromCategory(blackout.FilterMedia),
			blackout.FromCategory(blackout.FilterBuilding),
		),

		sniffer.NewSniffer(
			blackout.Gincana,
			PollingTime,
			UseMockList,
			"Charadas",
			blackout.FromCategory(blackout.FilterLogic),
		),

		sniffer.NewSniffer(
			blackout.Gincana,
			PollingTime,
			UseMockList,
			"Diversas",
			blackout.FromCategory(blackout.FilterMisc),
		),

		sniffer.NewSniffer(
			blackout.Gincana,
			PollingTime,
			UseMockList,
			"Esportiva",
			blackout.FromCategory(blackout.FilterSports),
		),

		sniffer.NewSniffer(
			blackout.Gincana,
			PollingTime,
			UseMockList,
			"Rua",
			blackout.FromCategory(blackout.FilterStreet),
		),
	)

	blackout.Gincana.Scan()
}
