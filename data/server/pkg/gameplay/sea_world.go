package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Per-server active voyage directory. Rewards remain authoritative on the owner.
// This avoids loading every role (including unrelated modules) to find ships.
type SeaMatch struct {
	BotName      string `json:"botName,omitempty" msgpack:"botName,omitempty"`
	UUID         string `json:"uuid" msgpack:"uuid"`
	PlayerID     int64  `json:"playerId" msgpack:"playerId"`
	ServerID     int64  `json:"serverId" msgpack:"serverId"`
	ShipID       int64  `json:"shipId" msgpack:"shipId"`
	ShipRewardID int64  `json:"shipRewardId" msgpack:"shipRewardId"`
	EndTime      int64  `json:"endTime" msgpack:"endTime"`
	TeamType     int64  `json:"teamType" msgpack:"teamType"`
	BattleNum    int64  `json:"battleNum" msgpack:"battleNum"`
	Giant        string `json:"giant" msgpack:"giant"`
	AwardData    *Award `json:"awardData" msgpack:"awardData"`
}

func (e *Engine) SeaWorld(shared, r *storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(r, Key(2004, 6141)) == 0 {
		return nil, Deny("sea trade locked")
	}
	e.SeaDaily(r)
	directory, err := readPrivate[map[string]*SeaMatch](shared, "sea:active")
	if err != nil {
		return nil, err
	}
	if directory == nil {
		directory = map[string]*SeaMatch{}
	}
	var out any
	switch op {
	case "getLoginInfo", "getShipInfo", "trade", "getReward":
		out, err = e.SeaPersonal(r, op, args)
		if err != nil {
			return nil, err
		}
	case "getMatchList", "refreshMatchList", "shipRecord", "shipInfo":
	default:
		return nil, Deny("unsupported sea directory operation")
	}
	for id, ship := range directory {
		if ship.EndTime <= e.Sec()*1000 || ship.PlayerID == r.ID {
			delete(directory, id)
		}
	}
	s, err := seaState(r)
	if err != nil {
		return nil, err
	}
	for _, ship := range s.Ships {
		if ship.StartTime == 0 || ship.EndTime <= e.Sec()*1000 {
			continue
		}
		giants, _ := ship.FightTeamInfo["giant"].(string)
		directory[ship.UUID] = &SeaMatch{UUID: ship.UUID, PlayerID: r.ID, ServerID: Get(r, 1061), ShipID: ship.ShipID, ShipRewardID: ship.ShipRewardID, EndTime: ship.EndTime, TeamType: ship.TeamType, BattleNum: ship.BattleNum, Giant: giants, AwardData: ship.AwardData}
	}
	if op == "refreshMatchList" {
		n := Get(r, 5309)
		if n >= e.Config.Constants.N("SEA_TRADE_REFRESH_MATCH_LIMIT") {
			return nil, Deny("sea refresh limit")
		}
		free := e.Config.Constants.N("SEA_TRADE_ROB_FREE_REFRESH")
		if n >= free {
			costs := e.Config.Constants.A("SEA_TRADE_REFRESH_MATCH_ITEM_COUNT")
			if len(costs) == 0 {
				return nil, Deny("missing sea refresh costs")
			}
			cost := gameconfig.Number(costs[max(0, int64(len(costs))-1-(n-free))])
			if err = Spend(r, e.Config.Constants.N("SEA_TRADE_REFRESH_MATCH_ITEM"), cost); err != nil {
				return nil, err
			}
		}
		r.Set(5309, n+1)
	}
	if op == "getMatchList" || op == "refreshMatchList" || op == "shipInfo" {
		list := []*SeaMatch{}
		for _, ship := range directory {
			if ship.PlayerID == r.ID || ship.ServerID != Get(r, 1061) {
				continue
			}
			if op == "shipInfo" && ship.PlayerID != args.N("playerId") {
				continue
			}
			list = append(list, ship)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].UUID < list[j].UUID })
		if op == "shipInfo" {
			out = map[string]any{"matchInfoList": list}
		} else {
			// Local compatibility: stable rotating page of actual voyages, no invented bots.
			n := min(int(e.Config.Constants.N("SEA_TRADE_MATCH_NUM")), len(list))
			page := []*SeaMatch{}
			if len(list) > 0 {
				for i := 0; i < n; i++ {
					page = append(page, list[(int(Get(r, 5309))*n+i)%len(list)])
				}
			}
			if len(page) < int(e.Config.Constants.N("SEA_TRADE_MATCH_NUM")) {
				bot, er := e.SeaBotMatch(shared, r)
				if er != nil {
					return nil, er
				}
				if bot != nil {
					page = append(page, bot)
				}
			}
			out = map[string]any{"list": page, "unionList": []any{}}
		}
	}
	if op == "shipRecord" {
		uuid, _ := args["uuid"].(string)
		if IsSeaBotUUID(uuid) {
			return e.SeaBotRecord(shared, r, uuid)
		}
		ship := directory[uuid]
		if ship == nil || ship.ServerID != Get(r, 1061) {
			return nil, Deny("sea voyage expired or unavailable")
		}
		out = map[string]any{"matchInfo": ship}
	}
	return out, writePrivate(shared, "sea:active", directory)
}
