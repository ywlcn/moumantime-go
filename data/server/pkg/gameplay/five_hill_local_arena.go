package gameplay

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/storage"
	"sort"
)

const fiveHillArenaKey = "five-hill:arena:863"

type FiveHillArenaPlayer struct {
	ID, Board, Pos, Score, PendingDelta, DeadAt, TeamID int64
	Account                                             string
	Name                                                string
	Team                                                battle.Team
}
type FiveHillArenaNotice struct {
	Account string
	Opcode  int
	Data    map[string]any
}
type FiveHillArena struct {
	Begin   int64
	Players map[int64]*FiveHillArenaPlayer
	Replays map[string]battle.Result
	Notices []FiveHillArenaNotice
}

func (e *Engine) fiveHillArenaRead(world, r *storage.Role, p *FiveHillJourney) (FiveHillArena, error) {
	a, err := readPrivate[FiveHillArena](world, fiveHillArenaKey)
	if err != nil {
		return a, err
	}
	if a.Begin != p.Begin {
		a = FiveHillArena{Begin: p.Begin, Players: map[int64]*FiveHillArenaPlayer{}, Replays: map[string]battle.Result{}}
	}
	a.Notices = nil
	if own := a.Players[r.ID]; own != nil {
		if own.Account != r.Account {
			return a, Deny("five hill arena identity mismatch")
		}
		p.Score = max(int64(0), p.Score+own.PendingDelta)
		own.PendingDelta = 0
		if own.DeadAt > 0 {
			p.DeadAt = own.DeadAt
		}
	}
	return a, nil
}

func (e *Engine) fiveHillArenaFinish(world, r *storage.Role, p *FiveHillJourney, social FiveHillSocial, a *FiveHillArena, op string, out map[string]any) error {
	own := a.Players[r.ID]
	if own == nil {
		own = &FiveHillArenaPlayer{ID: r.ID, Account: r.Account}
		a.Players[r.ID] = own
	}
	own.Board, own.Pos, own.Score, own.DeadAt, own.TeamID = p.Board, p.Pos, p.Score, p.DeadAt, social.Members[r.ID].Team
	own.Name, _ = r.Attributes["7001"].(string)
	fights, err := readPrivate[FiveHillFightArchive](world, FiveHillFightArchiveKey)
	if err != nil {
		return err
	}
	if fights.Begin != p.Begin {
		fights = FiveHillFightArchive{Begin: p.Begin, Records: map[int64][]FiveHillFightRecord{}}
	}
	if fights.Records == nil {
		fights.Records = map[int64][]FiveHillFightRecord{}
	}
	if _, ok := fights.Records[r.ID]; !ok {
		fights.Records[r.ID] = []FiveHillFightRecord{}
	}
	if err = writePrivate(world, FiveHillFightArchiveKey, fights); err != nil {
		return err
	}
	if p.Board == 2 && (op == "enterMap" || op == "roll") {
		team, err := e.FormationBattleTeam(r, 1)
		if err != nil {
			return err
		}
		team.RoleID = r.ID
		team.Name = fmt.Sprint(r.Attributes["7001"])
		own.Team = team
	}
	if op == "exit" {
		own.Board = 0
	}
	if op == "roll" && p.Board == 2 {
		p.Pending = 0
		out["eventInfo"] = nil
		// PVP tiles settle immediately; its native consumer never sends executeEvent.
		p.Score += 10
		own.Score = p.Score
		candidates := []int64{}
		for id, other := range a.Players {
			if id != r.ID && other.Board == 2 && other.Pos == p.Pos && other.DeadAt == 0 && other.TeamID != own.TeamID && len(other.Team.Giants) > 0 {
				candidates = append(candidates, id)
			}
		}
		sort.Slice(candidates, func(i, j int) bool { return candidates[i] < candidates[j] })
		if len(candidates) > 0 {
			enemy := a.Players[candidates[0]]
			result, err := battle.Run(e.Config, own.Team, enemy.Team, int64(fiveHillSeed(p.Begin, r.ID, p.Rolls)&0x7fffffffffffffff))
			if err != nil {
				return err
			}
			hash := sha256.Sum256([]byte(fmt.Sprintf("five-hill/%d/%d/%d/%d/%s", p.Begin, r.ID, enemy.ID, p.Rolls, result.Report)))
			result.ReportID = "local" + hex.EncodeToString(hash[:])
			a.Replays[result.ReportID] = result
			delta := int64(0)
			if result.Win {
				delta = min(int64(10), enemy.Score)
				p.Score += delta
				enemy.Score -= delta
				enemy.PendingDelta -= delta
				enemy.DeadAt = e.Sec()
			} else {
				delta = -min(int64(10), p.Score)
				p.Score += delta
				enemy.Score -= delta
				enemy.PendingDelta -= delta
				p.DeadAt = e.Sec()
			}
			own.Score, own.DeadAt = p.Score, p.DeadAt
			archive, err := readPrivate[FiveHillFightArchive](world, FiveHillFightArchiveKey)
			if err != nil {
				return err
			}
			if archive.Begin != p.Begin {
				archive = FiveHillFightArchive{Begin: p.Begin, Records: map[int64][]FiveHillFightRecord{}}
			}
			if archive.Records == nil {
				archive.Records = map[int64][]FiveHillFightRecord{}
			}
			record := FiveHillFightRecord{AttackPlayerID: r.ID, DefendPlayerID: enemy.ID, TimeSec: e.Sec(), DeltaScore: delta, WinFlag: result.Win, ReportID: result.ReportID}
			archive.Records[r.ID] = append(archive.Records[r.ID], record)
			record.DeltaScore = -delta
			record.WinFlag = !result.Win
			archive.Records[enemy.ID] = append(archive.Records[enemy.ID], record)
			if err = writePrivate(world, FiveHillFightArchiveKey, archive); err != nil {
				return err
			}
			for _, person := range []*FiveHillArenaPlayer{own, enemy} {
				change := delta
				if person.ID != own.ID {
					change = -delta
				}
				a.Notices = append(a.Notices, FiveHillArenaNotice{Account: person.Account, Opcode: 50370102, Data: map[string]any{"mapId": 2, "score": person.Score, "vigour": 100, "enemyVigour": 100, "lastDeadSec": person.DeadAt, "fightResult": map[string]any{"fightResult": result, "delta": change}}})
			}
		}
		a.Notices = append(a.Notices, FiveHillArenaNotice{Account: r.Account, Opcode: 50370108, Data: map[string]any{"mapId": 2, "personScore": p.Score, "unionScore": 0, "rank": 0, "unionRank": 0, "settleEventId": 0}})
	}
	ids := []int64{}
	for id := range a.Players {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	positions := []any{}
	for _, id := range ids {
		person := a.Players[id]
		if person.Board != p.Board {
			continue
		}
		state := int64(3)
		args := []int64{person.Pos}
		if person.DeadAt > 0 {
			state = 1
			args = []int64{0, 0, person.Score, 0}
		}
		union := int64(0)
		if person.TeamID%2 == 0 {
			union = person.TeamID / 2
		}
		positions = append(positions, map[string]any{"playerId": person.ID, "unionId": union, "mapId": person.Board, "state": state, "vigour": 100, "argList": args, "points": 0})
	}
	if op == "enterMap" {
		out["posInfoList"] = positions
	}
	if op == "roll" || op == "enterMap" || op == "revive" {
		for _, id := range ids {
			person := a.Players[id]
			if person.Board == p.Board {
				a.Notices = append(a.Notices, FiveHillArenaNotice{Account: person.Account, Opcode: 50370100, Data: map[string]any{"posInfoList": positions, "personScore": person.Score, "unionScore": 0, "rank": 0, "unionRank": 0}})
			}
		}
	}
	unionScore := int64(0)
	if own.TeamID%2 == 0 {
		for _, person := range a.Players {
			if person.TeamID == own.TeamID {
				unionScore += person.Score
			}
		}
	}
	out["score"] = p.Score
	out["unionScore"] = unionScore
	unionScores := map[int64]int64{}
	for _, person := range a.Players {
		if person.TeamID%2 == 0 {
			unionScores[person.TeamID] += person.Score
		}
	}
	rank := func(person *FiveHillArenaPlayer) int64 {
		if person.Score <= 0 {
			return 0
		}
		v := int64(1)
		for _, other := range a.Players {
			if other.Score > person.Score || other.Score == person.Score && other.ID < person.ID {
				v++
			}
		}
		return v
	}
	unionRank := func(team int64) int64 {
		score := unionScores[team]
		if team%2 != 0 || score <= 0 {
			return 0
		}
		v := int64(1)
		for id, n := range unionScores {
			if n > score || n == score && id < team {
				v++
			}
		}
		return v
	}
	out["rank"] = rank(own)
	out["unionRank"] = unionRank(own.TeamID)
	for i := range a.Notices {
		notice := &a.Notices[i]
		for _, person := range a.Players {
			if person.Account == notice.Account {
				notice.Data["unionScore"] = unionScores[person.TeamID]
				notice.Data["rank"] = rank(person)
				notice.Data["unionRank"] = unionRank(person.TeamID)
				break
			}
		}
	}
	r.Set(17154, p.DeadAt)
	r.Set(19154, p.Score)
	r.Set(20154, unionScore)
	return writePrivate(world, fiveHillArenaKey, a)
}

func FiveHillLocalNotices(world *storage.Role) ([]FiveHillArenaNotice, error) {
	a, err := readPrivate[FiveHillArena](world, fiveHillArenaKey)
	return a.Notices, err
}
func (e *Engine) FiveHillLocalReplay(world, r *storage.Role, id string) (any, error) {
	a, err := readPrivate[FiveHillArena](world, fiveHillArenaKey)
	if err != nil {
		return nil, err
	}
	person := a.Players[r.ID]
	result, ok := a.Replays[id]
	if person == nil || person.Account != r.Account || !ok {
		return nil, Deny("five hill replay unavailable")
	}
	return map[string]any{"fightResult": result}, nil
}
