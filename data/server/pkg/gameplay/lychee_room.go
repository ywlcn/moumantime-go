package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const LycheeRoomKey = "lychee:rooms"

type LycheeRoomPlayer struct {
	DonateCnt int64 `json:"donateCnt"`
	InRoom    bool  `json:"inRoom"`
}
type LycheeRoomUnion struct {
	Exp     int64                       `json:"exp"`
	LineID  int64                       `json:"lineId"`
	Players map[int64]*LycheeRoomPlayer `json:"players"`
}
type LycheeRoomRound struct {
	Start  int64                      `json:"start"`
	Unions map[int64]*LycheeRoomUnion `json:"unions"`
}
type LycheeRooms struct {
	Servers map[int64]*LycheeRoomRound `json:"servers"`
}

func ReadLycheeRooms(r *storage.Role) (*LycheeRooms, error) {
	v, err := readPrivate[*LycheeRooms](r, LycheeRoomKey)
	if v == nil {
		v = &LycheeRooms{}
	}
	if v.Servers == nil {
		v.Servers = map[int64]*LycheeRoomRound{}
	}
	return v, err
}

// LycheeRoom performs the original prepare-room operations on locked world,
// union and actor records. Missing deployment rewards use explicit local rates.
func (e *Engine) LycheeRoom(shared, unions, actor *storage.Role, actual []*storage.Role, op string, args gameconfig.Row) (any, error) {
	base, err := e.LycheeBaseData(shared, unions, actor, actual)
	if err != nil {
		return nil, err
	}
	if !base.HasQualification {
		return nil, Deny("lychee participation unavailable")
	}
	start := base.StageTimeList[base.Round-1] / 1000
	if e.Sec() < start+e.Config.Constants.N("LYCHEE_SIGNUP_TIME") || e.Sec() >= start+3*86400 {
		return nil, Deny("lychee room not open")
	}
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	guild := registry.ForRole(actor.ID)
	if guild == nil || guild.ID != base.UnionID {
		return nil, Deny("lychee union changed")
	}
	world, err := ReadLycheeWorld(shared)
	if err != nil {
		return nil, err
	}
	season := world.Servers[Get(actor, 1061)]
	rooms, err := ReadLycheeRooms(shared)
	if err != nil {
		return nil, err
	}
	rr := rooms.Servers[Get(actor, 1061)]
	if rr == nil || rr.Start != start {
		rr = &LycheeRoomRound{Start: start, Unions: map[int64]*LycheeRoomUnion{}}
		rooms.Servers[Get(actor, 1061)] = rr
	}
	if rr.Unions == nil {
		rr.Unions = map[int64]*LycheeRoomUnion{}
	}
	if err = e.lycheeAutoAssign(rr, season, registry, start); err != nil {
		return nil, err
	}
	mine := rr.Unions[guild.ID]
	if mine == nil {
		mine = &LycheeRoomUnion{Players: map[int64]*LycheeRoomPlayer{}}
		rr.Unions[guild.ID] = mine
	}
	if mine.Players == nil {
		mine.Players = map[int64]*LycheeRoomPlayer{}
	}
	player := mine.Players[actor.ID]
	if player == nil {
		player = &LycheeRoomPlayer{}
		mine.Players[actor.ID] = player
	}
	group := args.N("index")
	if group == 0 {
		group = base.GroupIndex
	}
	ids := []int64{}
	var settled *LycheeRoundResult
	if op == "enter" && e.Sec() >= start+e.Config.Constants.N("LYCHEE_FIGHT_TIME") {
		ledger, er := ReadLycheeSettlements(shared)
		if er != nil {
			return nil, er
		}
		settled = lycheeSeasonResult(ledger, Get(actor, 1061), base.StageTimeList[0]/1000).Rounds[start]
	}
	for id, v := range season.Entrants {
		if settled == nil && v.GroupIndex == group && registry.Guilds[id] != nil {
			ids = append(ids, id)
		}
	}
	if settled != nil {
		for id, u := range settled.Unions {
			if u.Group == group {
				ids = append(ids, id)
			}
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) == 0 {
		return nil, Deny("lychee group unavailable")
	}
	// Local stable selection order is real union id; donations cannot move a time window.
	var out any
	switch op {
	case "donateBaseData":
		out = map[string]any{"exp": mine.Exp, "donateCnt": player.DonateCnt}
	case "donate":
		if e.Sec() >= start+e.Config.Constants.N("LYCHEE_NORMAL_PREPARE_TIME") {
			return nil, Deny("lychee construction closed")
		}
		typ, n := args.N("type"), args.N("count")
		if n < 1 || n > 10000 || typ < 1 || typ > 2 {
			return nil, Deny("invalid lychee donation")
		}
		item, cost, degree, reward := e.Config.Constants.N("LYCHEE_HIGH_BUILD_ITEM"), e.Config.Constants.N("LYCHEE_HIGH_BUILD_ITEM_COST"), e.Config.Constants.N("LYCHEE_HIGH_BUILD_DEGREE"), int64(3)
		if typ == 1 {
			if n != 1 || player.DonateCnt >= e.Config.Constants.N("LYCHEE_BASE_BUILD_NUM") {
				return nil, Deny("lychee basic donation limit")
			}
			item = e.Config.Constants.N("LYCHEE_BASE_BUILD_ITEM")
			cost = e.Config.Constants.N("LYCHEE_BASE_BUILD_ITEM_COST")
			degree = e.Config.Constants.N("LYCHEE_BASE_BUILD_DEGREE")
			reward = 1
		}
		if item <= 0 || cost <= 0 || degree <= 0 || mine.Exp > 9000000000000-degree*n {
			return nil, Deny("lychee donation configuration invalid")
		}
		if err = Spend(actor, item, cost*n); err != nil {
			return nil, err
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, reward*n); err != nil {
			return nil, err
		}
		if err = e.lycheeRecordConstruction(shared, Get(actor, 1061), start, actor.ID, player.DonateCnt, degree*n); err != nil {
			return nil, err
		}
		mine.Exp += degree * n
		if typ == 1 {
			player.DonateCnt++
		}
		out = map[string]any{"exp": mine.Exp, "donateCnt": player.DonateCnt, "reward": award}
	case "selectLine":
		if base.Pos != 1 && base.Pos != 6 {
			return nil, Deny("lychee leader or strategist required")
		}
		line := args.N("line")
		if e.Config.Get("LycheeRoute", line) == nil {
			return nil, Deny("unknown lychee route")
		}
		rank := -1
		for i, id := range ids {
			if id == guild.ID {
				rank = i
			}
			if v := rr.Unions[id]; v != nil && v.LineID == line {
				return nil, Deny("lychee route already selected")
			}
		}
		windows := e.Config.Constants.A("LYCHEE_SELECT_TIME")
		if rank < 0 || rank >= len(windows) {
			return nil, Deny("lychee selection rank invalid")
		}
		begin := start + e.Config.Constants.N("LYCHEE_SIGNUP_TIME")
		if rank > 0 {
			begin = start + gameconfig.Number(windows[rank-1])
		}
		end := start + gameconfig.Number(windows[rank])
		if e.Sec() < begin || e.Sec() >= end {
			return nil, Deny("outside lychee selection window")
		}
		mine.LineID = line
		season.Entrants[guild.ID].LineID = line
		out = map[string]any{"lineId": line}
	case "exitRoom":
		player.InRoom = false
		out = map[string]any{"inRoom": false}
	case "enter":
		if args.B("enterFlag") {
			player.InRoom = true
		}
		views := []any{}
		for _, id := range ids {
			g := registry.Guilds[id]
			memberHistory := map[int64]int64{}
			if entrant := season.Entrants[id]; entrant != nil {
				memberHistory = entrant.Members
			}
			if settled != nil {
				u := settled.Unions[id]
				g = &UnionData{ID: id, Name: u.Name, Flag: u.Flag, Leader: u.Leader, Members: map[int64]UnionMember{}}
				for pid, joined := range u.Members {
					g.Members[pid] = UnionMember{ID: pid, Joined: joined}
				}
				memberHistory = u.Members
			}
			v := rr.Unions[id]
			if v == nil {
				v = &LycheeRoomUnion{Players: map[int64]*LycheeRoomPlayer{}}
				rr.Unions[id] = v
			}
			cfg := e.Config.Get("LycheeDonate", 1)
			for _, row := range e.Config.Tables["LycheeDonate"] {
				if row.N("exp") <= v.Exp && (cfg == nil || row.N("exp") > cfg.N("exp")) {
					cfg = row
				}
			}
			if cfg == nil {
				return nil, Deny("lychee carriage configuration missing")
			}
			power := int64(0)
			members := []int64{}
			for member := range memberHistory {
				if current, exists := g.Members[member]; exists && current.Joined == memberHistory[member] && current.Joined <= season.StartSec+e.Config.Constants.N("LYCHEE_SIGNUP_TIME") {
					members = append(members, member)
					for _, r := range actual {
						if r.ID == member {
							power += Get(r, 62099)
							break
						}
					}
				}
			}
			sort.Slice(members, func(i, j int) bool { return members[i] < members[j] })
			lineInfo := map[string]any{"lineId": v.LineID, "sendMs": (start + e.Config.Constants.N("LYCHEE_NORMAL_PREPARE_TIME")) * 1000, "endMs": int64(0), "distance": int64(0), "initSpeed": cfg.N("speed"), "leftLyChee": cfg.N("scale"), "buffInfoList": []any{}}
			if e.Sec() >= start+e.Config.Constants.N("LYCHEE_NORMAL_PREPARE_TIME") {
				var er error
				at := e.Sec()
				if settled != nil {
					at = start + e.Config.Constants.N("LYCHEE_FIGHT_TIME")
				}
				lineInfo, er = e.LycheeCombatLine(shared, Get(actor, 1061), id, v.LineID, v.Exp, start+e.Config.Constants.N("LYCHEE_NORMAL_PREPARE_TIME"), at)
				if er != nil {
					return nil, er
				}
			}

			views = append(views, map[string]any{"unionId": id, "name": g.Name, "flag": g.Flag, "serverId": Get(actor, 1061), "power": power, "memberIdList": members, "carExp": v.Exp, "carriageId": int64(0), "masterId": g.Leader, "lineInfo": lineInfo})
		}
		pv, er := e.LycheeCombatPlayerView(shared, actor, start)
		if er != nil {
			return nil, er
		}
		out = map[string]any{"unionInfoList": views, "playerInfo": pv}
	default:
		return nil, Deny("unsupported lychee room command")
	}
	if err = writePrivate(shared, LycheeWorldKey, world); err != nil {
		return nil, err
	}
	return out, writePrivate(shared, LycheeRoomKey, rooms)
}
