package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
	"strings"
	"unicode/utf8"
)

const yanFireGovernanceKey = "yanFire:governance:v1"

type YanFireGovernance struct {
	Period        int64
	Leaders       map[int64]int64
	Commanders    map[int64][]int64
	MasterChanged map[int64]int64
}

func (e *Engine) yanFireGovernance(shared *storage.Role, roster *YanFireWorld) (*YanFireGovernance, error) {
	w, err := readPrivate[*YanFireGovernance](shared, yanFireGovernanceKey)
	if err != nil {
		return nil, err
	}
	if w != nil && w.Period == roster.Period {
		return w, nil
	}
	w = &YanFireGovernance{Period: roster.Period, Leaders: map[int64]int64{}, Commanders: map[int64][]int64{}, MasterChanged: map[int64]int64{}}
	guilds := []*YanFireUnion{}
	for _, g := range roster.Unions {
		guilds = append(guilds, g)
	}
	sort.Slice(guilds, func(i, j int) bool {
		if guilds[i].Rank != guilds[j].Rank {
			return guilds[i].Rank < guilds[j].Rank
		}
		return guilds[i].ID < guilds[j].ID
	})
	for _, g := range guilds {
		if g.Camp < 1 || g.Camp > 3 || w.Leaders[g.Camp] > 0 {
			continue
		}
		ids := []int64{}
		for id, m := range g.Members {
			if m.Job == 1 {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		if len(ids) > 0 {
			w.Leaders[g.Camp] = ids[0]
			w.Commanders[g.Camp] = []int64{ids[0]}
		}
	}
	return w, nil
}
func yanFireCampMembers(roster *YanFireWorld, camp int64) map[int64]UnionMember {
	out := map[int64]UnionMember{}
	for _, g := range roster.Unions {
		if g.Camp == camp {
			for id, m := range g.Members {
				out[id] = m
			}
		}
	}
	return out
}
func (e *Engine) YanFireGovernanceProject(shared, actor *storage.Role) error {
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return err
	}
	g := roster.member(actor)
	if g == nil || g.Camp == 0 {
		return nil
	}
	w, err := e.yanFireGovernance(shared, roster)
	if err != nil {
		return err
	}
	actor.Set(17195, w.Leaders[g.Camp])
	for id := range yanFireCampMembers(roster, g.Camp) {
		actor.Set(Key(18195, id), false)
	}
	for _, id := range w.Commanders[g.Camp] {
		actor.Set(Key(18195, id), true)
	}
	b, err := readPrivate[*YanFireBattle](shared, yanFireBattleKey)
	if err != nil {
		return err
	}
	if b != nil && b.Period == roster.Period {
		for id, tile := range b.Tiles {
			actor.Set(Key(41195, id), tile.Master)
		}
	}
	return writePrivate(shared, yanFireGovernanceKey, w)
}

// Only already-entered players are included in immediate attribute fan-out.
func YanFireGovernanceAccounts(shared *storage.Role, actor int64) ([]string, error) {
	b, err := readPrivate[*YanFireBattle](shared, yanFireBattleKey)
	if err != nil || b == nil {
		return nil, err
	}
	camp := int64(0)
	for _, p := range b.Players {
		if p.ID == actor {
			camp = p.Camp
		}
	}
	out := []string{}
	for account, p := range b.Players {
		if camp > 0 && p.Camp == camp && p.Entered > 0 {
			out = append(out, account)
		}
	}
	sort.Strings(out)
	return out, nil
}
func (e *Engine) YanFireGovernanceCommand(shared, actor *storage.Role, op string, id, camp, player, tile int64, commanders []int64, text string) (any, error) {
	if _, err := e.YanFireBattleCommand(shared, actor, "ping", YanFireBattleArgs{ActivityID: id}); err != nil {
		return nil, err
	}
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return nil, err
	}
	g := roster.member(actor)
	if g == nil {
		return nil, Deny("no frozen camp membership")
	}
	w, err := e.yanFireGovernance(shared, roster)
	if err != nil {
		return nil, err
	}
	b, err := e.yanFireBattle(shared, roster.Period)
	if err != nil {
		return nil, err
	}
	members := yanFireCampMembers(roster, g.Camp)
	mutating := op == "setCommander" || op == "setCityMaster" || op == "signTile"
	if mutating && (e.Sec() < roster.Period+34*3600 || e.Sec() >= roster.Period+106*3600) {
		return nil, Deny("camp command outside battle")
	}
	if (op == "setCommander" || op == "setCityMaster") && w.Leaders[g.Camp] != actor.ID {
		return nil, Deny("only the actual camp leader can appoint")
	}
	var out any
	switch op {
	case "getAllCampPlayerInfo":
		if camp != g.Camp {
			return nil, Deny("foreign camp roster request")
		}
		ids := []int64{}
		for id := range members {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		rows := []any{}
		for _, id := range ids {
			rows = append(rows, map[string]any{"roleId": id, "score": yanFireCombat(b).Scores[id]})
		}
		out = map[string]any{"roleList": rows}
	case "getCampUnionList":
		if camp != g.Camp {
			return nil, Deny("foreign camp union request")
		}
		ids := []int64{}
		for id, u := range roster.Unions {
			if u.Camp == camp {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		rows := []any{}
		for _, id := range ids {
			score := int64(0)
			for player := range roster.Unions[id].Members {
				score += yanFireCombat(b).Scores[player]
			}
			rows = append(rows, map[string]any{"key": id, "value": score})
		}
		out = map[string]any{"unionList": rows}
	case "setCommander":
		if len(commanders) < 1 || len(commanders) > 3 {
			return nil, Deny("camp supports one to three commanders")
		}
		seen := map[int64]bool{}
		for _, id := range commanders {
			if _, ok := members[id]; !ok || seen[id] {
				return nil, Deny("invalid or duplicate camp commander")
			}
			seen[id] = true
		}
		if !seen[w.Leaders[g.Camp]] {
			return nil, Deny("camp leader must remain commander")
		}
		w.Commanders[g.Camp] = append([]int64{}, commanders...)
		out = map[string]any{"commanderList": w.Commanders[g.Camp]}
	case "setCityMaster":
		city := b.Tiles[tile]
		row := e.Config.Get("YanFireCity", tile)
		if city == nil || city.Camp != g.Camp || row == nil || !e.Config.Get("YanFireCityType", row.N("type")).B("can_appoint") {
			return nil, Deny("city cannot be appointed")
		}
		if _, ok := members[player]; !ok {
			return nil, Deny("city master is not an actual camp member")
		}
		if city.Master > 0 && w.MasterChanged[tile] > 0 && e.Sec()-w.MasterChanged[tile] < 60 {
			return nil, Deny("city appointment cooldown")
		}
		if city.Master == player {
			return nil, Deny("city master unchanged")
		}
		city.Master = player
		w.MasterChanged[tile] = e.Sec()
		out = map[string]any{"tileTid": tile, "playerId": player}
	case "signTile":
		allowed := false
		for _, id := range w.Commanders[g.Camp] {
			if id == actor.ID {
				allowed = true
			}
		}
		if !allowed {
			return nil, Deny("only a camp commander can mark cities")
		}
		if b.Tiles[tile] == nil || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 40 || strings.ContainsAny(text, "\x00\r\n") {
			return nil, Deny("invalid city mark")
		}
		if b.Strategic == nil {
			b.Strategic = map[int64]map[int64]string{}
		}
		if b.Strategic[g.Camp] == nil {
			b.Strategic[g.Camp] = map[int64]string{}
		}
		if text != "" && b.Strategic[g.Camp][tile] == "" && int64(len(b.Strategic[g.Camp])) >= e.Config.Constants.N("YAN_FIRE_SIGN_CITY_MAX_COUNT") {
			return nil, Deny("camp city mark limit reached")
		}
		if text == "" {
			delete(b.Strategic[g.Camp], tile)
		} else {
			b.Strategic[g.Camp][tile] = text
		}
		out = b.Strategic[g.Camp]
	default:
		return nil, Deny("unknown camp governance operation")
	}
	if err = writePrivate(shared, yanFireGovernanceKey, w); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, yanFireBattleKey, b); err != nil {
		return nil, err
	}
	if err = e.YanFireGovernanceProject(shared, actor); err != nil {
		return nil, err
	}
	return out, nil
}
