package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

const yanFireBattleKey = "yanFire:battle:v1"

type YanFireTeam struct {
	PlayerID    int64   `json:"playerId" msgpack:"playerId"`
	Level       int64   `json:"lv" msgpack:"lv"`
	Camp        int64   `json:"camp" msgpack:"camp"`
	SoldierType int64   `json:"soldierType" msgpack:"soldierType"`
	Giant       int64   `json:"giant" msgpack:"giant"`
	PreTile     int64   `json:"preTile" msgpack:"preTile"`
	CurTile     int64   `json:"curTile" msgpack:"curTile"`
	Path        []int64 `json:"pathList" msgpack:"pathList"`
	FinalTile   int64   `json:"finalTileTid" msgpack:"finalTileTid"`
	Count       int64   `json:"soldierCount" msgpack:"soldierCount"`
	StartMS     int64   `json:"startMs" msgpack:"startMs"`
	ArriveMS    int64   `json:"arriveMs" msgpack:"arriveMs"`
	BeginMS     int64   `json:"beginMs" msgpack:"beginMs"`
	EndMS       int64   `json:"endMs" msgpack:"endMs"`
	TeamID      int64   `json:"teamId" msgpack:"teamId"`
	Power       int64   `json:"power" msgpack:"power"`
	FightTile   int64   `json:"fightTile" msgpack:"fightTile"`
	FightTotal  int64   `json:"fightTotal" msgpack:"fightTotal"`
}
type YanFirePlayer struct {
	Automatic                                                        *YanFireAutomatic
	Level                                                            int64
	ID, Union, Camp, Entered, Ping, Reserve, ReserveLast, ReserveCap int64
	Max                                                              map[int64]int64
	Teams                                                            map[int64]*YanFireTeam
}
type YanFireTile struct {
	ID, Camp, NPCCount, NPCPower, Master int64
	InFight                              bool
}
type YanFireBattle struct {
	Jungle    *YanFireJungle
	Period    int64
	Players   map[string]*YanFirePlayer
	Tiles     map[int64]*YanFireTile
	Combat    *YanFireCombat
	Economy   *YanFireEconomy
	Strategic map[int64]map[int64]string
}
type YanFireBattleArgs struct {
	SkipAutomatic                   bool
	ActivityID, SoldierType, MyTile int64
	Path, HomePath, Tiles           []int64
	Summons                         map[int64]int64
}

func (e *Engine) yanFireBattle(shared *storage.Role, period int64) (*YanFireBattle, error) {
	b, err := readPrivate[*YanFireBattle](shared, yanFireBattleKey)
	if err != nil {
		return nil, err
	}
	if b != nil && b.Period == period {
		return b, nil
	}
	if len(e.Config.Tables["YanFireCity"]) == 0 || len(e.Config.Tables["YanFireCamp"]) == 0 {
		return nil, Deny("yan fire map configuration unavailable")
	}
	b = &YanFireBattle{Period: period, Players: map[string]*YanFirePlayer{}, Tiles: map[int64]*YanFireTile{}}
	for _, row := range e.Config.Tables["YanFireCity"] {
		id := row.N("tid")
		b.Tiles[id] = &YanFireTile{ID: id, Camp: row.N("init_camp"), NPCCount: row.N("army_count"), NPCPower: row.N("army_power")}
	}
	return b, nil
}

func (e *Engine) yanFirePower(actor *storage.Role, p *YanFirePlayer) error {
	if p.Level < 1 {
		p.Level = 1
	}
	if p.ID <= 0 || p.ID > 900719925474099 {
		return Deny("team identifier exceeds client integer range")
	}
	for _, typ := range e.Config.Tables["SoldierType"] {
		kind := typ.N("tid")
		if kind < 1 || kind > 4 {
			continue
		}
		type owned struct{ id, power int64 }
		list := []owned{}
		for _, g := range e.Config.Tables["Giant"] {
			id := g.N("tid")
			if g.N("soldier_type") == kind && Get(actor, Key(1022, id)) > 0 {
				v := Get(actor, Key(52099, id))
				if v < 0 || v > 900000000000000 {
					return Deny("invalid giant power")
				}
				list = append(list, owned{id, v})
			}
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].power != list[j].power {
				return list[i].power > list[j].power
			}
			return list[i].id < list[j].id
		})
		if len(list) == 0 {
			continue
		}
		total := int64(0)
		for i, g := range list {
			if i >= 6 {
				break
			}
			total += g.power
		}
		// Matches the configured five-parameter original formula, plus the original
		// extra owned-giant logistics coefficient. No client supplied power is used.
		cap := int64(math.Floor((math.Sqrt(float64(total))/10 + 100))) * (1000 + int64(max(0, len(list)-6))*100) / 1000
		if cap < 1 || cap > 10000000 {
			return Deny("yan fire troop capacity exceeds limit")
		}
		p.Max[kind] = cap
		if p.Teams[kind] == nil {
			home := e.Config.Get("YanFireCamp", p.Camp).N("born_city")
			if e.Config.Get("YanFireCity", home) == nil {
				return Deny("camp starting city missing")
			}
			p.Teams[kind] = &YanFireTeam{PlayerID: p.ID, Level: p.Level, Camp: p.Camp, SoldierType: kind, Giant: list[0].id, CurTile: home, FinalTile: home, Path: []int64{}, TeamID: p.ID*10 + kind}
		}
		if p.Teams[kind].EndMS == 0 && p.Teams[kind].FightTile == 0 {
			p.Teams[kind].Giant = list[0].id
			p.Teams[kind].Power = total
		}
	}
	p.ReserveCap = 1000
	for _, n := range p.Max {
		p.ReserveCap += n * 3
	}
	return nil
}

func (e *Engine) yanFireSettle(b *YanFireBattle) {
	now := e.Sec()
	end := b.Period + 106*3600
	for _, p := range b.Players {
		through := min(now, end)
		if through > p.ReserveLast {
			rate := e.yanFireRecruitRate(p)
			elapsed := min(through-p.ReserveLast, (p.ReserveCap+rate-1)/rate)
			p.Reserve = min(p.ReserveCap, p.Reserve+elapsed*rate)
			p.ReserveLast = through
		}
		for _, team := range p.Teams {
			if team.EndMS > 0 && now*1000 >= team.EndMS {
				team.ArriveMS = team.EndMS
				team.PreTile = team.CurTile
				team.CurTile = team.FinalTile
				team.Path = []int64{}
				team.BeginMS = 0
				team.EndMS = 0
			}
		}
	}
}
func (e *Engine) yanFireBattleProject(actor *storage.Role, p *YanFirePlayer) {
	actor.Set(6195, max(int64(1), p.Level))
	actor.Set(16195, p.Camp)
	actor.Set(10195, p.Reserve)
	actor.Set(11195, p.ReserveLast)
	actor.Set(13195, p.ReserveCap)
	for kind, team := range p.Teams {
		actor.Set(Key(9195, kind), team.Giant)
		actor.Set(Key(8195, kind), team.Count)
		actor.Set(Key(12195, kind), p.Max[kind])
		actor.Set(Key(65195, kind), team.CurTile)
		actor.Set(Key(28195, kind), int64(0))
		if team.EndMS > 0 {
			actor.Set(Key(28195, kind), 1)
		} else if team.FightTile > 0 {
			actor.Set(Key(28195, kind), 2)
		}
	}
}
func yanFireTeams(p *YanFirePlayer) []*YanFireTeam {
	out := []*YanFireTeam{}
	for _, v := range p.Teams {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SoldierType < out[j].SoldierType })
	return out
}
func yanFireTileView(b *YanFireBattle, tile *YanFireTile) any {
	counts := map[string]int64{}
	total := int64(0)
	for _, p := range b.Players {
		for _, team := range p.Teams {
			if team.CurTile == tile.ID && team.EndMS == 0 && team.Count > 0 {
				counts[strconv.FormatInt(team.Camp, 10)] += team.Count
				total += team.Count
			}
		}
	}
	return map[string]any{"tileTid": tile.ID, "camp": tile.Camp, "campSoldierCnt": counts, "soldierCount": total, "npcCount": tile.NPCCount, "masterId": tile.Master, "inFight": tile.InFight}
}
func yanFireEnterView(b *YanFireBattle, p *YanFirePlayer) any {
	ids := []int64{}
	for id := range b.Tiles {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	tiles, states := []any{}, []any{}
	paths := []*YanFireTeam{}
	for _, id := range ids {
		tiles = append(tiles, yanFireTileView(b, b.Tiles[id]))
		states = append(states, map[string]any{"tileTid": id, "inFight": b.Tiles[id].InFight})
	}
	for _, other := range b.Players {
		for _, team := range other.Teams {
			if team.EndMS > 0 {
				paths = append(paths, team)
			}
		}
	}
	sort.Slice(paths, func(i, j int) bool { return paths[i].TeamID < paths[j].TeamID })
	return map[string]any{"unionId": p.Union, "tileInfoList": tiles, "tileStateList": states, "teamPathList": paths, "myTeamList": yanFireTeams(p), "strategicMap": yanFireMarks(b, p.Camp)}
}

func (e *Engine) YanFireBattleCommand(shared, actor *storage.Role, op string, args YanFireBattleArgs) (any, error) {
	if args.ActivityID != YanFireActivityID || Get(actor, Key(2004, 5038)) == 0 {
		return nil, Deny("yan fire activity unavailable")
	}
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return nil, err
	}
	g := roster.member(actor)
	if g == nil || g.Camp == 0 {
		return nil, Deny("not assigned to a weekly camp")
	}
	elapsed := e.Sec() - roster.Period
	if elapsed < 24*3600+5 {
		return nil, Deny("battle map preparation has not begun")
	}
	b, err := e.yanFireBattle(shared, roster.Period)
	if err != nil {
		return nil, err
	}
	p := b.Players[actor.Account]
	if p == nil {
		p = &YanFirePlayer{ID: actor.ID, Union: g.ID, Camp: g.Camp, ReserveLast: b.Period + 34*3600, Max: map[int64]int64{}, Teams: map[int64]*YanFireTeam{}}
		b.Players[actor.Account] = p
	}
	if p.ID != actor.ID || p.Union != g.ID || p.Camp != g.Camp {
		return nil, Deny("battle roster ownership mismatch")
	}
	if err = e.yanFirePower(actor, p); err != nil {
		return nil, err
	}
	e.yanFireSettle(b)
	e.yanFireCombatTick(b)
	e.yanFireOfficerCheck(b, p)
	var out any
	switch op {
	case "enter":
		p.Entered = e.Sec()
		out = yanFireEnterView(b, p)
	case "syncPower":
		out = map[string]any{"myTeamList": yanFireTeams(p), "reserve": p.Reserve}
	case "ping":
		if p.Entered == 0 {
			return nil, Deny("enter battlefield before ping")
		}
		p.Ping = e.Sec()
		out = map[string]any{"serverTime": e.Sec() * 1000, "myTeamList": yanFireTeams(p)}
	case "getTileInfoList":
		if p.Entered == 0 || len(args.Tiles) == 0 || len(args.Tiles) > 200 {
			return nil, Deny("invalid map subscription")
		}
		if args.MyTile != 0 && b.Tiles[args.MyTile] == nil {
			return nil, Deny("unknown player map tile")
		}
		views := []any{}
		seen := map[int64]bool{}
		for _, id := range args.Tiles {
			if seen[id] || b.Tiles[id] == nil {
				return nil, Deny("unknown or duplicate tile")
			}
			seen[id] = true
			views = append(views, yanFireTileView(b, b.Tiles[id]))
		}
		out = map[string]any{"tileInfoList": views}
	case "summon":
		if elapsed < 34*3600 || elapsed >= 106*3600 || p.Entered == 0 {
			return nil, Deny("troop recruitment closed")
		}
		if len(args.Summons) == 0 || len(args.Summons) > 4 {
			return nil, Deny("invalid troop list")
		}
		total := int64(0)
		for kind, n := range args.Summons {
			team := p.Teams[kind]
			if team == nil || team.EndMS > 0 || team.FightTile > 0 || n <= 0 || n > p.Max[kind]-team.Count {
				return nil, Deny("invalid troop quantity or busy team")
			}
			total += n
		}
		if err := e.yanFireSupplyDeficit(actor, p, total); err != nil {
			return nil, err
		}
		p.Reserve -= total
		for kind, n := range args.Summons {
			p.Teams[kind].Count += n
		}
		out = map[string]any{"myTeamList": yanFireTeams(p), "reserve": p.Reserve}
	case "move":
		team := p.Teams[args.SoldierType]
		if elapsed < 34*3600 || elapsed >= 106*3600 || p.Entered == 0 || team == nil || team.Count <= 0 || team.EndMS > 0 || team.FightTile > 0 {
			return nil, Deny("team cannot march")
		}
		if len(args.Path) < 2 || len(args.Path) > 200 || args.Path[0] != team.CurTile {
			return nil, Deny("invalid march origin")
		}
		targetRow := e.Config.Get("YanFireCity", args.Path[len(args.Path)-1])
		if targetRow.N("type") == 7 {
			return nil, Deny("use actual jungle battlefront")
		}
		if targetRow.N("type") == 9 {
			index, _, _ := yanFireJungleWindow(b.Period, e.Sec())
			round := yanFireJungle(b).Rounds[index]
			if index == 0 || round != nil && round.EndMS > 0 {
				return nil, Deny("jungle window closed")
			}
		}
		check := func(path []int64) error {
			seen := map[int64]bool{}
			for i, id := range path {
				row := e.Config.Get("YanFireCity", id)
				if row == nil || seen[id] {
					return Deny("invalid map path")
				}
				seen[id] = true
				if row.N("type") == 1 && b.Tiles[id].Camp != p.Camp {
					return Deny("enemy home is protected")
				}
				if i > 0 {
					adj := false
					prev := path[i-1]
					if row.N("type") == 9 && id%10000 == prev {
						for _, raw := range e.Config.Get("YanFireCity", prev).A("connect_city") {
							if fmt.Sprint(raw) == fmt.Sprint(id/10000) {
								adj = true
							}
						}
					}
					if e.Config.Get("YanFireCity", prev).N("type") == 9 && prev%10000 == id {
						adj = true
					}
					for _, raw := range e.Config.Get("YanFireCity", path[i-1]).A("connect_city") {
						if fmt.Sprint(raw) == fmt.Sprint(id) {
							adj = true
							break
						}
					}
					if !adj {
						return Deny("disconnected march path")
					}
				}
			}
			return nil
		}
		if err = check(args.Path); err != nil {
			return nil, err
		}
		if len(args.HomePath) > 0 {
			if len(args.HomePath) > 200 || args.HomePath[0] != e.Config.Get("YanFireCamp", p.Camp).N("born_city") || args.HomePath[len(args.HomePath)-1] != args.Path[len(args.Path)-1] {
				return nil, Deny("invalid return route")
			}
			if err = check(args.HomePath); err != nil {
				return nil, err
			}
		}
		if len(args.HomePath) > 0 {
			auto := yanFireAutomatic(p)
			target := args.HomePath[len(args.HomePath)-1]
			if target == e.Config.Get("YanFireCamp", p.Camp).N("born_city") {
				delete(auto.Goals, args.SoldierType)
			} else if _, pathErr := e.yanFireAutoPath(b, p, target); pathErr == nil {
				auto.Goals[args.SoldierType] = target
			}
		}
		team.Path = append([]int64{}, args.Path...)
		team.PreTile = team.CurTile
		team.FinalTile = args.Path[len(args.Path)-1]
		team.StartMS = e.Sec() * 1000
		team.BeginMS = team.StartMS
		team.EndMS = team.StartMS + e.yanFireMoveDuration(p, int64(len(args.Path)-1))
		team.ArriveMS = team.EndMS
		out = map[string]any{"pathInfo": team}
	default:
		return nil, Deny("unknown yan fire battle operation")
	}
	if !args.SkipAutomatic && (op == "enter" || op == "ping" || op == "syncPower" || op == "getTileInfoList") {
		if err = e.yanFireAutomaticStep(actor, b, p); err != nil {
			return nil, err
		}
		if op == "enter" {
			out = yanFireEnterView(b, p)
		}
		if view, ok := out.(map[string]any); ok {
			if _, exists := view["reserve"]; exists {
				view["reserve"] = p.Reserve
			}
		}
	}
	yanFireAutomaticProject(actor, p)
	actor.Set(47195, yanFireOfficerRank(b, p))
	e.yanFireOfficerBuff(actor, p)
	e.yanFireBattleProject(actor, p)
	if err := e.yanFireSuppliesProject(actor); err != nil {
		return nil, err
	}
	if err = e.yanFireChatBind(shared, actor, b, p); err != nil {
		return nil, err
	}
	if err = yanFireJungleProject(actor, b); err != nil {
		return nil, err
	}
	if err = e.yanFireFundProject(actor, b); err != nil {
		return nil, err
	}
	e.yanFireCombatProject(actor, b)
	if err = writePrivate(shared, yanFireKey, roster); err != nil {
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
