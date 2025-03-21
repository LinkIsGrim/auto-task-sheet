package blackout

import (
	"auto-task-sheet-sniffer/pkg/sniffer"
	"regexp"
	"time"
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
	Sniffers:        []*sniffer.Sniffer{},
	PollingPeriod:   5 * time.Second,
	PollingInterval: 1 * time.Second,
	Mock:            true,
}

var idMatcher = regexp.MustCompile(`\?q=tarefas&t=(.*)&g=`)
