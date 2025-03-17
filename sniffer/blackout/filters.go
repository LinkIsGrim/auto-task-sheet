package blackout

import "auto-task-sheet-sniffer/sniffer"

type FiltroSetor struct {
	endpoint    string
	displayName string
}

var (
	FilterAll      = FiltroSetor{endpoint: "todos", displayName: ""}
	FilterArt      = FiltroSetor{endpoint: "d81abdbc46a5f2c4484509cc1e92890d", displayName: "Artísticas"}
	FilterMedia    = FiltroSetor{endpoint: "c50ac453d1925717378613d277d83d49", displayName: "Mídia"}
	FilterLogic    = FiltroSetor{endpoint: "80d96e358cca5664e005f3614c693558", displayName: "Lógicas"}
	FilterObjects  = FiltroSetor{endpoint: "0094e9a3bd9ce1038f9c009b6e31b24b", displayName: "Caças (Objetos)"}
	FilterTreasure = FiltroSetor{endpoint: "93d99da798e3f2cd6a6cd39a249a45f1", displayName: "Relíquias"}
	FilterBuilding = FiltroSetor{endpoint: "f61bf06e01216518319062191ad95211", displayName: "Confecção"}
	FilterMisc     = FiltroSetor{endpoint: "7f4a15d9285ccbdc51baa8db839db330", displayName: "Diversas"}
	FilterStreet   = FiltroSetor{endpoint: "2e3280240557b6ed8e25072e8db81d13", displayName: "Rua"}
	FilterSports   = FiltroSetor{endpoint: "928705d9fbcfa45c04ba468ff7d1da50", displayName: "Esportivas"}
	FilterAlt      = FiltroSetor{endpoint: "7c5457dac4ef829a56fcb1280cee2948", displayName: "Surpresa"}
)

var Filters = []FiltroSetor{
	{endpoint: "todos", displayName: ""},
}

func FromSector(f FiltroSetor) func(g *sniffer.GetTasksEndpoint) {
	return func(g *sniffer.GetTasksEndpoint) {
		g.SetFormDataKey("task", f.endpoint)
	}
}
