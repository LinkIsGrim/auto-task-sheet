package blackout

import (
	"auto-task-sheet-sniffer/pkg/sniffer"
	"regexp"
)

const viewTaskEndpoint = "https://equipeblackout.com/view.php?q="

var Gincana = sniffer.Gincana{
	GetTasksEndpoint: sniffer.GetTasksEndpoint{
		Method:      "POST",
		Url:         "https://equipeblackout.com/ajax/loadtask.php",
		ContentType: "application/x-www-form-urlencoded",
		FormData: map[string]string{
			"gin":  "a73ee8f2755e992a3f185bbc7904fd6a",
			"task": "todos",
		},
		FilterFunc:   parseTaskTable,
		MockFilePath: "testdata/blackout/mock_table.html",
	},
	HTMLParser: parseTaskInfo,
	Sniffers:   []*sniffer.Sniffer{},
}

var idMatcher = regexp.MustCompile(`\?q=tarefas&t=(.*)&g=`)
