package blackout

import (
	"regexp"
	"time"

	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/sniffer"
)

const viewTaskEndpoint = "https://equipeblackout.com/view.php?q="

var Gincana = sniffer.Gincana{
	DisplayName: "Blackout - Liberato 2024",
	TaskList: &BlackoutTaskList{
		URL:         "https://equipeblackout.com/ajax/loadtask.php",
		ContentType: "application/x-www-form-urlencoded",
		FormData: map[string]string{
			"gin":  "a73ee8f2755e992a3f185bbc7904fd6a",
			"task": "todos",
		},
		MockPath: "testdata/blackout/mock_table.html",
	},
	Sniffers: []*sniffer.Sniffer{
		sniffer.NewSniffer(
			"Artística",
			FromCategory(FilterArt),
			FromCategory(FilterBuilding),
		),

		sniffer.NewSniffer(
			"Mídias",
			FromCategory(FilterMedia),
		),

		sniffer.NewSniffer(
			"Charadas",
			FromCategory(FilterLogic),
		),

		sniffer.NewSniffer(
			"Diversas",
			FromCategory(FilterAlt),
			FromCategory(FilterMisc),
		),

		sniffer.NewSniffer(
			"Esportiva",
			FromCategory(FilterSports),
		),

		sniffer.NewSniffer(
			"Rua",
			FromCategory(FilterStreet),
			FromCategory(FilterObjects),
		),
	},
	PollingPeriod:   2 * time.Minute,
	PollingInterval: 3 * time.Second,
	Mock:            false,
}

var idMatcher = regexp.MustCompile(`\?q=tarefas&t=(.*)&g=`)
