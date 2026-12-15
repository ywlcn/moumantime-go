package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strings"
)

func FourSeaLocalDefinition() ActivityDefinition {
	return activityDefinitionByID(866)
}

func (e *Engine) ApplyFourSeaLocalDetail(r *storage.Role, d ActivityDefinition, detail map[string]any) {
	if d.ID != 866 {
		return
	}
	dc := detail["detailConfig"].(map[string]any)
	dc["md5"] = fmt.Sprintf("%v-four-sea-pvp-v4", dc["md5"])
	cc := dc["commonConfig"].(map[string]any)
	ranks := []any{}
	for typ := int64(1); typ <= 2; typ++ {
		for i, raw := range genericRankConfig(866, typ) {
			row := raw.(map[string]any)
			row["id"], row["title"] = typ*10+int64(i), "威服四海"
			ranks = append(ranks, row)
		}
	}
	cc["rankConfig"] = ranks
	events, regions, boats := []any{}, []any{}, []any{}
	for _, m := range e.Config.Tables["FourSeaRobber"] {
		id, region := m.N("tid"), m.N("map")
		events = append(events, map[string]any{"id": 1000 + id, "eventType": 1, "targetId": fmt.Sprint(id), "intelligence": id, "param": "", "reward": fmt.Sprintf("100000=%d|125007=%d|125011=%d", region*100, region*10, region*10)})
	}
	for _, m := range e.Config.Tables["FourSeaMap"] {
		id := m.N("tid")
		events = append(events, map[string]any{"id": id*100 + 2, "eventType": 2, "targetId": "00", "intelligence": 1, "param": "", "reward": "125007=1|125011=1"})
		eventIDs := []string{fmt.Sprintf("%d;1", id*100+4), "2001;1", "2002;1"}
		for _, monster := range e.Config.Tables["FourSeaRobber"] {
			if monster.N("map") == id {
				eventIDs = append(eventIDs, fmt.Sprintf("%d;1", 1000+monster.N("tid")))
			}
		}
		events = append(events, map[string]any{"id": id*100 + 4, "eventType": 4, "targetId": "00", "intelligence": 1, "param": "", "reward": fmt.Sprintf("100000=%d|125007=%d|125011=%d", id*100, id*10, id*10)})
		regions = append(regions, map[string]any{"id": id, "energy": 1, "consumeCondition": fmt.Sprintf("3|125007=%d", 100*id), "eventWeight": strings.Join(eventIDs, "|")})
	}
	for i := int64(1); i <= 2; i++ {
		item := 125011 + i
		box := e.Config.Get("FourSeaEnvoy", item).N("item")
		events = append(events, map[string]any{"id": 2000 + i, "eventType": 3, "targetId": "00", "intelligence": 1, "param": fmt.Sprintf("%d;%d=1", i, item), "reward": fmt.Sprintf("%d=1", box)})
	}
	for _, b := range e.Config.Tables["FourSeaBoat"] {
		id := b.N("tid")
		boats = append(boats, map[string]any{"id": id, "type": id, "effect": "00|00", "unlockScore": max(0, id-1) * 100})
	}
	raw, _ := json.Marshal(map[string]any{"buff": []any{}, "event": events, "region": regions, "boat": boats})
	dc["uniqueConfig"] = string(raw)
	params := []any{}
	for _, p := range [][2]string{{"WILDZONE_SCORE_ITEM_ID_FOREST", "125011"}, {"WILDZONE_ENERGY_ID", "125010"}, {"WILDZONE_ENERGY_ITEM_ID", "125001"}, {"WILDZONE_TICKET_ITEM_ID", "125007"}, {"WILDZONE_JUMP_ITEM_ID", "125007"}, {"WILDZONE_ENERGY_ITEM_PARAM", "1"}, {"WILDZONE_CREATE_TEAM_TIME", "0"}, {"WILDZONE_TEAM_NAME_LENGTH_LIMIT", "12"}, {"WILDZONE_TEAM_APPLY_MAX_LIMIT", "20"}, {"WILDZONE_TEAM_USER_APPLY_MAX_LIMIT", "5"}, {"WILDZONE_TEAM_JOIN_CD", "60"}, {"WILDZONE_INIT_HELP_TIMES", "3"}, {"WILDZONE_TEAM_JOIN_KUAFU", "0"}, {"WILDZONE_CONSUME_ENERGY_HELP_TIMES", "1|1"}, {"WILDZONE_MALL_KEEP_TIME", "3600"}, {"WILDZONE_ENERGY_CD", "900"}, {"WILDZONE_ENERGY_CD_NUM", "1"}, {"WILDZONE_ENERGY_MAX", "30"}, {"WILDZONE_FOREST_ATTACK_CD", "60"}, {"WILDZONE_ENTER_MAX_REGION_REWARD", "0"}, {"WILDZONE_LEAVE_MAX_REGION_PUNISH", "0"}, {"WILDZONE_HELP_POINT_NUM", "5"}, {"WILDZONE_GET_TEAM_LIST_PAGE_NUM", "20"}, {"WILDZONE_DAILY_OPEN_TIME_1", "0"}, {"WILDZONE_DAILY_END_TIME_1", "24"}, {"WILDZONE_ANNOUNCE_END_PARAM", "0"}, {"WILDZONE_ANNOUNCE_PARAM", "00|00"}, {"WILDZONE_LOG_LIMIT", "100"}, {"WILDZONE_CHAT_LIMIT", "100"}, {"WILDZONE_TEAM_CREATE_NEED_INGOTS", "101000=0"}, {"WILDZONE_JIFEN_GET_JUMPANI", "0"}, {"WILDZONE_MULTIPLE", "3"}, {"WILDZONE_MULTIPLE_POINT", "0"}, {"WILDZONE_MULTIPLE_WONDER", "0"}, {"SKIN_EXTRACT_SPECIAL_PARAM", "0"}} {
		params = append(params, map[string]any{"param": p[0], "value": p[1]})
	}
	cc["paramConfig"] = params
	cached, err := readPrivate[map[string]any](r, "fourSea:local-view:866")
	if err != nil || cached == nil {
		cached = map[string]any{"userId": r.ID, "regionId": 1, "blood": 0, "totalBlood": 0, "fightValue": 0, "integral": 0, "iceSoul": 0, "boatId": 1, "eventDoingInfo": map[string]any{"eventId": 0}, "signInfo": nil, "teamId": 0, "teamInfo": nil, "lastLeaveTeam": 0, "mallInfo": []any{}, "applyJoinTeamIdList": []any{}}
	}
	player, _ := json.Marshal(cached)
	detail["playerData"] = string(player)
}

// Native item recovery and exploration spending share this exact private anchor.
func (e *Engine) LocalFourSeaRecoverItem(actor *storage.Role) error {
	if Get(actor, Key(2004, 2066)) == 0 {
		return Deny("fourSea locked")
	}
	p, err := readPrivate[*fourSeaLocalUser](actor, "fourSea:local:866")
	if err != nil {
		return err
	}
	begin, _, _ := e.activityPeriod()
	if p == nil || p.Begin != begin {
		actor.Set(Key(4005, 125010), e.Sec())
		return nil
	}
	e.fourSeaRecoverEnergy(actor, p)
	return writePrivate(actor, "fourSea:local:866", p)
}
func (e *Engine) fourSeaRecoverEnergy(actor *storage.Role, p *fourSeaLocalUser) {
	count := Get(actor, Key(13005, 125010))
	if count >= 30 {
		p.EnergyAt = e.Sec()
	} else if elapsed := (e.Sec() - p.EnergyAt) / 900; elapsed > 0 {
		actor.Set(Key(13005, 125010), min(int64(30), count+elapsed))
		p.EnergyAt += elapsed * 900
	}
	actor.Set(Key(4005, 125010), p.EnergyAt)
}
