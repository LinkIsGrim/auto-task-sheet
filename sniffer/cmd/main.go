package main

import (
	"github.com/linkisgrim/auto-task-sheet/sniffer/internal/blackout"
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/sniffer"
)

func main() {
	blackout.Gincana.Sniffers = append(blackout.Gincana.Sniffers,
		sniffer.NewSniffer(
			"Artística",
			blackout.FromCategory(blackout.FilterArt),
			blackout.FromCategory(blackout.FilterMedia),
			blackout.FromCategory(blackout.FilterBuilding),
		),

		sniffer.NewSniffer(
			"Charadas",
			blackout.FromCategory(blackout.FilterLogic),
		),

		sniffer.NewSniffer(
			"Diversas",
			blackout.FromCategory(blackout.FilterMisc),
		),

		sniffer.NewSniffer(
			"Esportiva",
			blackout.FromCategory(blackout.FilterSports),
		),

		sniffer.NewSniffer(
			"Rua",
			blackout.FromCategory(blackout.FilterStreet),
		),
	)

	blackout.Gincana.Scan()
}
