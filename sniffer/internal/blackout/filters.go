package blackout

import (
	"github.com/linkisgrim/auto-task-sheet/sniffer/pkg/gincana"
)

type CategoryFilter struct {
	parentTaskID string
	displayName  string
}

var (
	FilterAll      = CategoryFilter{parentTaskID: "todos", displayName: ""}
	FilterArt      = CategoryFilter{parentTaskID: "d81abdbc46a5f2c4484509cc1e92890d", displayName: "Artísticas"}
	FilterMedia    = CategoryFilter{parentTaskID: "c50ac453d1925717378613d277d83d49", displayName: "Mídia"}
	FilterLogic    = CategoryFilter{parentTaskID: "80d96e358cca5664e005f3614c693558", displayName: "Lógicas"}
	FilterObjects  = CategoryFilter{parentTaskID: "0094e9a3bd9ce1038f9c009b6e31b24b", displayName: "Caças (Objetos)"}
	FilterTreasure = CategoryFilter{parentTaskID: "93d99da798e3f2cd6a6cd39a249a45f1", displayName: "Relíquias"}
	FilterBuilding = CategoryFilter{parentTaskID: "f61bf06e01216518319062191ad95211", displayName: "Confecção"}
	FilterMisc     = CategoryFilter{parentTaskID: "7f4a15d9285ccbdc51baa8db839db330", displayName: "Diversas"}
	FilterStreet   = CategoryFilter{parentTaskID: "2e3280240557b6ed8e25072e8db81d13", displayName: "Rua"}
	FilterSports   = CategoryFilter{parentTaskID: "928705d9fbcfa45c04ba468ff7d1da50", displayName: "Esportivas"}
	FilterAlt      = CategoryFilter{parentTaskID: "7c5457dac4ef829a56fcb1280cee2948", displayName: "Surpresa"}
)

func FromCategory(f CategoryFilter) func(t *gincana.TaskList) {
	return func(t *gincana.TaskList) {
		bt, isBlackout := (*t).(*BlackoutTaskList)
		if isBlackout {
			bt.FormData["task"] = f.parentTaskID
		}
	}
}
