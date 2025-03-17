package main

import (
	. "auto-task-sheet-sniffer/sniffer"
	"fmt"
	"regexp"
)

var GincanaBlackout = Gincana{
	GetTasksEndpoint: GetTasksEndpoint{
		Method:      "POST",
		Url:         "https://equipeblackout.com/ajax/loadtask.php",
		ContentType: "application/x-www-form-urlencoded",
		FormData: map[string]string{
			"gin":  "a73ee8f2755e992a3f185bbc7904fd6a",
			"task": "todos",
		},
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

func main() {
	filterFunc := func(responseBody []byte) []Task {
		numberMatcher := regexp.MustCompile(`\n\s*([0-1]\d{2})\n`)
		numberMatches := numberMatcher.FindAllSubmatch(responseBody, -1)

		linkMatcher := regexp.MustCompile(`href="\?q=tarefas&t=(.*)&g=.*">(.*)<`)
		linkMatches := linkMatcher.FindAllSubmatch(responseBody, -1)

		dateMatcher := regexp.MustCompile(`\n\s*(\d{2}/\d{2}/\d{4})\n`)
		dateMatches := dateMatcher.FindAllSubmatch(responseBody, -1)

		timeMatcher := regexp.MustCompile(`\n\s*(\d{2}:\d{2})\n`)
		timeMatches := timeMatcher.FindAllSubmatch(responseBody, -1)

		tasks := []Task{}

		for i := range linkMatches {
			tasks = append(tasks, Task{
				Number: string(numberMatches[i][1]),
				Link:   fmt.Sprintf("https://equipeblackout.com/view.php?q=%s", linkMatches[i][1]),
				Title:  string(linkMatches[i][2]),
				Time:   fmt.Sprintf("%s-%s", dateMatches[i][1], timeMatches[i][1]),
			})
		}

		return tasks
	}

	tasks, err := GincanaBlackout.GetTasks(filterFunc)
	if err != nil {
		panic(err)
	}

	for i := range tasks {
		fmt.Printf("%s\n", tasks[i])
	}
}
