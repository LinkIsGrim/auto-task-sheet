package blackout

import (
	"auto-task-sheet-sniffer/sniffer"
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
}

type FiltroSetor struct {
	endpoint    string
	displayName string
}

var Filters = []FiltroSetor{
	{endpoint: "todos", displayName: ""},
	{endpoint: "d81abdbc46a5f2c4484509cc1e92890d", displayName: "Artísticas"},
	{endpoint: "c50ac453d1925717378613d277d83d49", displayName: "Mídia"},
	{endpoint: "80d96e358cca5664e005f3614c693558", displayName: "Lógicas"},
	{endpoint: "0094e9a3bd9ce1038f9c009b6e31b24b", displayName: "Caças (Objetos)"},
	{endpoint: "93d99da798e3f2cd6a6cd39a249a45f1", displayName: "Relíquias"},
	{endpoint: "f61bf06e01216518319062191ad95211", displayName: "Confecção"},
	{endpoint: "7f4a15d9285ccbdc51baa8db839db330", displayName: "Diversas"},
	{endpoint: "2e3280240557b6ed8e25072e8db81d13", displayName: "Rua"},
	{endpoint: "928705d9fbcfa45c04ba468ff7d1da50", displayName: "Esportivas"},
	{endpoint: "7c5457dac4ef829a56fcb1280cee2948", displayName: "Surpresa"},
}

var idMatcher = regexp.MustCompile(`\?q=tarefas&t=(.*)&g=`)
