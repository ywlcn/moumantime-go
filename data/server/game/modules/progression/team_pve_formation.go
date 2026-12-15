package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
)

func parseTeamPveFormation(obj map[string]any) (gameconfig.Row, error) {
	input := gameplay.TeamPveFormationInput{}
	car, ok := message.Integer(obj["carTid"])
	if !ok || car < 0 || car > 9007199254740991 {
		return nil, gameplay.Deny("invalid team pve car")
	}
	input.CarID = car
	for _, spec := range []struct {
		key, id string
		count   int
	}{{"giantList", "tid", 25}, {"petList", "petTid", 3}, {"ployList", "ployTid", 3}} {
		list, ok := obj[spec.key].([]any)
		if !ok || len(list) != spec.count {
			return nil, gameplay.Deny("invalid team pve formation list")
		}
		for _, raw := range list {
			row, err := message.Object(raw)
			if err != nil || len(row) > 32 {
				return nil, gameplay.Deny("invalid team pve formation candidate")
			}
			owner, ok := message.Integer(row["playerId"])
			id, valid := message.Integer(row[spec.id])
			if !ok || !valid || owner < 0 || id < 0 || owner > 9007199254740991 || id > 9007199254740991 {
				return nil, gameplay.Deny("invalid team pve formation identity")
			}
			switch spec.key {
			case "giantList":
				input.Giants = append(input.Giants, gameplay.TeamPveGiant{PlayerID: owner, Tid: id})
			case "petList":
				input.Pets = append(input.Pets, gameplay.TeamPvePet{PlayerID: owner, PetTid: id})
			case "ployList":
				input.Ploys = append(input.Ploys, gameplay.TeamPvePloy{PlayerID: owner, PloyTid: id})
			}
		}
	}
	return gameconfig.Row{"formation": input}, nil
}
