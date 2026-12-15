package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const fiveHillLocalKey = "five-hill:journey:863"

type FiveHillJourney struct {
	Begin, Version, Board, Pos, Rolls, Pending, Score, Points, Passed, EnergyAt int64
	Bought, Helped, Worship, DeadAt                                             int64
}

// Freeze the guild at first entry; later guild changes cannot move a journey.
func (e *Engine) FiveHillLocalJoin(world, unions, r *storage.Role) error {
	begin, end, show := e.activityPeriod()
	p, err := readPrivate[FiveHillSocial](world, FiveHillSocialKey)
	if err != nil {
		return err
	}
	if p.Begin != begin {
		p = FiveHillSocial{Begin: begin, End: end, ShowEnd: show, Server: Get(r, 1061), Members: map[int64]FiveHillSocialMember{}, Teams: map[int64][]int64{}, Traps: map[int64]FiveHillTrap{}}
	}
	if _, ok := p.Members[r.ID]; ok {
		return nil
	}
	u, err := ReadUnions(unions)
	if err != nil {
		return err
	}
	team := r.ID*2 + 1
	if guild := u.ForRole(r.ID); guild != nil {
		team = guild.ID * 2
	}
	p.Members[r.ID] = FiveHillSocialMember{Account: r.Account, Team: team}
	p.Teams[team] = append(p.Teams[team], r.ID)
	return writePrivate(world, FiveHillSocialKey, p)
}

func fiveHillSeed(begin, player, roll int64) uint64 {
	x := uint64(begin) ^ uint64(player)*0x9e3779b97f4a7c15 ^ uint64(roll)*0xbf58476d1ce4e5b9
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func (e *Engine) FiveHillLocal(world, r *storage.Role, op string, args gameconfig.Row) (any, error) {
	if r.ID <= 0 || r.Account == "" || Get(r, 1061) <= 0 || Get(r, Key(2004, 5037)) == 0 || args.N("activityId") != FiveHillActivityID {
		return nil, Deny("five hill unavailable")
	}
	begin, end, show := e.activityPeriod()
	if e.Sec() >= end {
		return nil, Deny("five hill period ended")
	}
	social, err := readPrivate[FiveHillSocial](world, FiveHillSocialKey)
	if err != nil {
		return nil, err
	}
	if social.Begin != begin {
		social = FiveHillSocial{Begin: begin, End: end, ShowEnd: show, Server: Get(r, 1061), Members: map[int64]FiveHillSocialMember{}, Teams: map[int64][]int64{}, Traps: map[int64]FiveHillTrap{}}
	}
	if social.Server != Get(r, 1061) {
		return nil, Deny("five hill server mismatch")
	}
	if social.Members == nil {
		social.Members = map[int64]FiveHillSocialMember{}
	}
	if social.Teams == nil {
		social.Teams = map[int64][]int64{}
	}
	if social.Traps == nil {
		social.Traps = map[int64]FiveHillTrap{}
	}
	if m, ok := social.Members[r.ID]; ok && m.Account != r.Account {
		return nil, Deny("five hill identity mismatch")
	}
	p, err := readPrivate[FiveHillJourney](r, fiveHillLocalKey)
	if err != nil {
		return nil, err
	}
	if p.Begin != begin {
		if op != "enterAct" && op != "enterMap" {
			return nil, Deny("enter five hill first")
		}
		p = FiveHillJourney{Begin: begin, Version: fiveHillLocalVersion, Board: 1, Pos: 1000, EnergyAt: e.Sec()}
		r.Set(Key(13005, 137012), 15)
		r.Set(Key(13005, 137015), 10)
		if _, ok := social.Members[r.ID]; !ok {
			social.Members[r.ID] = FiveHillSocialMember{Account: r.Account, Team: r.ID*2 + 1}
			social.Teams[r.ID*2+1] = []int64{r.ID}
		}
	}
	if p.Version != fiveHillLocalVersion {
		return nil, Deny("five hill map version unavailable")
	}
	arena, err := e.fiveHillArenaRead(world, r, &p)
	if err != nil {
		return nil, err
	}
	if err = e.fiveHillRecoverEnergy(r, &p); err != nil {
		return nil, err
	}
	archive, err := readPrivate[FiveHillEventArchive](world, FiveHillEventArchiveKey)
	if err != nil {
		return nil, err
	}
	if archive.Begin != begin {
		archive = FiveHillEventArchive{Begin: begin, Records: map[int64][]FiveHillArchivedEvent{}}
	}
	if archive.Records == nil {
		archive.Records = map[int64][]FiveHillArchivedEvent{}
	}
	if _, ok := archive.Records[r.ID]; !ok {
		archive.Records[r.ID] = []FiveHillArchivedEvent{}
	}
	out := map[string]any{"score": p.Score, "unionScore": 0, "rank": 0, "unionRank": 0, "unionId": 0, "rankPersonRewardTime": 0, "rankUnionRewardTime": 0}
	member := social.Members[r.ID]
	if member.Team%2 == 0 {
		out["unionId"] = member.Team / 2
	}
	event := func() any {
		if p.Pending == 0 {
			return nil
		}
		v := map[string]any{"cfgId": p.Pending, "posId": p.Pos}
		t := fiveHillTiles(p.Board)[p.Pos-p.Board*1000]
		if t.Kind == 11 {
			v["monsterInfo"] = map[string]any{"eventId": 1111, "monsterId": 3, "power": 100, "lastFightTime": 0}
		}
		return v
	}
	switch op {
	case "enterAct":
	case "enterMap":
		board := args.N("mapId")
		if board < 1 || board > 6 {
			return nil, Deny("invalid five hill map")
		}
		if board != p.Board {
			if (board != 1 && board != 2) || p.Pending != 0 {
				return nil, Deny("five hill map entry required")
			}
			p.Board = board
			p.Pos = board * 1000
		}
		out["canJoinMap"] = true
		out["state"] = 3
		if p.DeadAt > 0 {
			out["state"] = 1
		}
		out["lastDeadSec"] = p.DeadAt
		out["vigour"] = 100
		out["mallInfoList"] = []any{}
		out["unionEnergyTotalCnt"] = 0
		out["unionEnergyGetCnt"] = 0
		out["myPos"] = p.Pos
		out["posInfoList"] = []any{}
		out["eventInfo"] = event()
	case "roll":
		if p.DeadAt > 0 {
			return nil, Deny("five hill player defeated")
		}
		if args.N("mapId") != p.Board || p.Pending != 0 {
			return nil, Deny("five hill event pending or map mismatch")
		}
		if args.B("highFlag") {
			return nil, Deny("five hill high roll unavailable")
		}
		points := args.N("points")
		item := int64(137012)
		if p.Board == 2 {
			item = 137015
		}
		if points != 0 {
			if points < 1 || points > 6 {
				return nil, Deny("invalid five hill dice")
			}
			item = 137014
		} else {
			points = int64(fiveHillSeed(begin, r.ID, p.Rolls+1)%6) + 1
		}
		if err = Spend(r, item, 1); err != nil {
			return nil, err
		}
		// Refresh the start from authoritative state, including consecutive PVP
		// rolls which settle without a separate executeEvent request.
		r.Set(Key(11154, p.Board), p.Pos)
		p.Rolls++
		p.Points = points
		tiles := fiveHillTiles(p.Board)
		index := (p.Pos - p.Board*1000 + points) % int64(len(tiles))
		if p.Board >= 3 {
			index = min(p.Pos-p.Board*1000+points, int64(len(tiles)-1))
		}
		p.Pos = p.Board*1000 + index
		p.Pending = tiles[index].Event
		if p.Board != 2 && tiles[index].Kind == 2 {
			social.Traps[r.ID] = FiveHillTrap{Begin: e.Sec(), Info: FiveHillFogInfo{PlayerID: r.ID, EndTime: e.Sec() + 300, EventID: p.Pending}}
			r.Set(Key(3154, 2), e.Sec()+300)
		}
		r.Set(Key(4154, p.Pos), Get(r, Key(4154, p.Pos))+1)
		out["points"] = points
		out["targetPos"] = p.Pos
		out["lastMoveEndMs"] = e.Sec()*1000 + points*200
		out["eventInfo"] = event()
	case "executeEvent":
		if p.Pending == 0 {
			return nil, Deny("no five hill event")
		}
		tile := fiveHillTiles(p.Board)[p.Pos-p.Board*1000]
		award := NewAward()
		win := true
		if tile.Kind == 2 && p.Passed == 0 {
			trap, exists := social.Traps[r.ID]
			if !exists {
				social.Traps[r.ID] = FiveHillTrap{Begin: e.Sec(), Info: FiveHillFogInfo{PlayerID: r.ID, EndTime: e.Sec() + 300, EventID: tile.Event}}
				out["eventInfo"] = event()
				break
			}
			if trap.Info.EndTime > e.Sec() {
				return nil, Deny("five hill fog active")
			}
		}
		if tile.Kind == 11 && p.Passed == 0 {
			team, er := e.FormationBattleTeam(r, 1)
			if er != nil {
				return nil, er
			}
			enemy := battle.Team{Name: "山中守卫", HP: 1000, MaxHP: 1000, Attack: 100, Giants: []battle.Giant{{Tid: 3, Slot: 1, Level: 1, HP: 1000, MaxHP: 1000, Attack: 100, Power: 100}}}
			result, er := battle.Run(e.Config, team, enemy, int64(fiveHillSeed(begin, r.ID, p.Rolls)&0x7fffffffffffffff))
			if er != nil {
				return nil, er
			}
			out["fightResult"] = result
			win = result.Win
			if !win {
				p.DeadAt = e.Sec()
				r.Set(17154, p.DeadAt)
			}
		}
		scoreDelta := int64(0)
		if win {
			for _, prize := range tile.Rewards {
				if err = e.Grant(r, award, prize.Item, prize.Count); err != nil {
					return nil, err
				}
			}
			p.Score += tile.Score
			scoreDelta = tile.Score
		}
		archive.Records[r.ID] = append(archive.Records[r.ID], FiveHillArchivedEvent{TimeSec: e.Sec(), Record: FiveHillEventRecord{EventCfgID: p.Pending, Points: p.Points, Score: scoreDelta, Index: p.Pos - p.Board*1000, MapID: p.Board, WinFlag: win, AwardData: award}})
		delete(social.Traps, r.ID)
		r.Set(Key(3154, 2), 0)
		p.Pending = 0
		p.Passed = 0
		if tile.Target > 0 {
			p.Pos = tile.Target
			p.Board = tile.Target / 1000
		}
		out["myPos"] = p.Pos
		out["targetPos"] = p.Pos
		out["eventInfo"] = nil
		out["score"] = p.Score
		out["awardData"] = award
		out["awardRatio"] = 1000
	case "localAction":
		if p.Pending == 0 {
			return nil, Deny("no five hill event")
		}
		action := args.N("action")
		tile := fiveHillTiles(p.Board)[p.Pos-p.Board*1000]
		if action == 1 && tile.Kind == 2 {
			p.Passed = 1
		} else if action == 3 && tile.Kind == 11 {
			if err = Spend(r, 137012, 2); err != nil {
				return nil, err
			}
			p.Passed = 1
		} else {
			return nil, Deny("invalid five hill event action")
		}
	case "helpFogAssist":
		target := args.N("targetPlayerId")
		other, ok := social.Members[target]
		trap, active := social.Traps[target]
		if !ok || !active || target == r.ID || other.Team != member.Team || trap.Info.EndTime <= e.Sec() || p.Helped >= 3 {
			return nil, Deny("five hill assistance unavailable")
		}
		for _, participant := range social.Members {
			if participant.Team == member.Team {
				arena.Notices = append(arena.Notices, FiveHillArenaNotice{Account: participant.Account, Opcode: 50370106, Data: map[string]any{"playerId": target, "endTime": trap.Info.EndTime}})
			}
		}
		trap.Info.EndTime = e.Sec()
		social.Traps[target] = trap
		p.Helped++
		r.Set(7154, 3-p.Helped)
	case "buyPvpEnergy":
		if p.Bought >= 100 {
			return nil, Deny("five hill energy purchase limit")
		}
		if err = Spend(r, 101000, 10); err != nil {
			return nil, err
		}
		award := NewAward()
		if err = e.Grant(r, award, 137015, 1); err != nil {
			return nil, err
		}
		p.Bought++
		r.Set(9154, p.Bought)
		out["awardData"] = award
	case "getWorshipReward":
		if p.Worship != 0 || p.Score < 10 {
			return nil, Deny("five hill worship unavailable")
		}
		award := NewAward()
		if err = e.Grant(r, award, 137012, 1); err != nil {
			return nil, err
		}
		p.Worship = 1
		out["awardData"] = award
	case "revive":
		if p.DeadAt == 0 || e.Sec()-p.DeadAt < 60 {
			return nil, Deny("five hill revive unavailable")
		}
		p.DeadAt = 0
		p.Board = 1
		p.Pos = 1000
		r.Set(17154, 0)
		out["mapId"] = p.Board
		out["pos"] = p.Pos
	case "exit":
	default:
		return nil, Deny("unsupported five hill operation")
	}
	// Native roll animation reads BOARD_TILE as its start after Changed applies.
	// Journey.Pos is already authoritative; project its destination on settlement
	// or re-entry, after the client has emitted the movement-end event.
	if op != "roll" {
		r.Set(Key(11154, p.Board), p.Pos)
	}
	r.Set(19154, p.Score)
	r.Set(2154, 1)
	if err = e.fiveHillArenaFinish(world, r, &p, social, &arena, op, out); err != nil {
		return nil, err
	}
	if err = writePrivate(r, fiveHillLocalKey, p); err != nil {
		return nil, err
	}
	if err = writePrivate(world, FiveHillSocialKey, social); err != nil {
		return nil, err
	}
	if err = writePrivate(world, FiveHillEventArchiveKey, archive); err != nil {
		return nil, err
	}
	total, claimed, err := e.fiveHillLocalGiftRoster(world, r, social)
	if err != nil {
		return nil, err
	}
	if op == "enterMap" {
		out["unionEnergyTotalCnt"] = total
		out["unionEnergyGetCnt"] = claimed
	}
	return out, nil
}
