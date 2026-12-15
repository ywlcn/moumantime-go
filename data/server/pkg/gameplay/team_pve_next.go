package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Local policy: replay previously cleared floors, stopping ten below the
// weakest actual member. Each configured floor applies its real buff pool.
func (e *Engine) teamPveSweep(t *teamPveRecord, actor *storage.Role, roles map[string]*storage.Role) (any, error) {
	if t.Team.Captain != actor.ID || t.Team.Storey != 0 || t.Combat.Finished || len(t.Team.Teammate) == 0 {
		return nil, Deny("sweep requires starting captain")
	}
	target := int64(9007199254740991)
	gap := e.Config.Constants.N("TEAM_PVE_SWEEP_STOREY")
	if gap < 1 {
		return nil, Deny("sweep configuration missing")
	}
	for _, m := range t.Team.Teammate {
		r := roles[t.Accounts[m.PlayerID]]
		if r == nil || r.ID != m.PlayerID || m.State != 1 || Get(r, 6301) <= gap {
			return nil, Deny("all sweep members must have cleared threshold")
		}
		target = min(target, Get(r, 6301)-gap)
	}
	for stage := int64(1); stage <= target; stage++ {
		var row gameconfig.Row
		for _, v := range e.Config.Tables["TeamPve"] {
			if v.N("difficulty") == t.Team.Difficulty && v.N("level") == stage {
				row = v
				break
			}
		}
		if row == nil {
			return nil, Deny("sweep floor configuration missing")
		}
		t.Team.Storey = stage
		if err := e.teamPveChooseBuff(t, row); err != nil {
			return nil, err
		}
		if len(t.Combat.BuffOptions) > 0 && t.Combat.BuffSelected == 0 {
			if err := e.teamPveSettleBuff(t, t.Combat.BuffOptions[0]); err != nil {
				return nil, err
			}
		}
	}
	t.Team.OpTime = e.Sec() * 1000
	return map[string]any{"team": e.teamPveView(t, actor.ID)}, nil
}

type teamPveScore struct {
	Key      string           `json:"key"`
	Team     TeamPveTeam      `json:"team"`
	Accounts map[int64]string `json:"accounts"`
	Updated  int64            `json:"updated"`
}

// Called only after a committed-capable real battle. Sweep does not produce
// ranking credit, and snapshots survive roster changes and dissolution.
func (e *Engine) teamPveRecordScore(l *teamPveLobby, t *teamPveRecord) {
	if t.Team.Storey < 1 {
		return
	}
	ids := []int64{}
	for _, m := range t.Team.Teammate {
		ids = append(ids, m.PlayerID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	key := fmt.Sprint(t.Team.TeamID, ":", ids)
	if l.Scores == nil {
		l.Scores = map[string]teamPveScore{}
	}
	if old, ok := l.Scores[key]; ok && old.Team.Storey >= t.Team.Storey {
		return
	}
	// JSON round-trip detaches nested formation slices from the mutable lobby.
	b, _ := json.Marshal(t.Team)
	var team TeamPveTeam
	_ = json.Unmarshal(b, &team)
	accounts := map[int64]string{}
	for _, id := range ids {
		accounts[id] = t.Accounts[id]
	}
	l.Scores[key] = teamPveScore{key, team, accounts, e.Sec() * 1000}
}

type teamPveRankRow struct {
	ID              int64  `json:"id" msgpack:"id"`
	Rank            int64  `json:"rank" msgpack:"rank"`
	Score           int64  `json:"score" msgpack:"score"`
	ScoreUpdateTime int64  `json:"scoreUpdateTime" msgpack:"scoreUpdateTime"`
	Param           string `json:"param" msgpack:"param"`
}
type teamPveRankReceipt struct {
	Week    int64  `json:"week"`
	RoleID  int64  `json:"roleId"`
	Account string `json:"account"`
	Rank    int64  `json:"rank"`
	Key     string `json:"key"`
}

// Must execute with shared+actor in one transaction. Rank 1901 is deliberately
// same-server/same-difficulty; original cross-server allocation is unavailable.
func (e *Engine) TeamPveNextCommand(shared, r *storage.Role, op string, count int64) (any, error) {
	e.TeamPveDaily(r)
	week, phase := e.teamPveWeek()
	if r.ID <= 0 || Get(r, Key(2004, 6015)) == 0 || Get(r, 3301) <= 0 || phase == 0 {
		return nil, Deny("team pve period unavailable")
	}
	fixed, err := e.teamPvePermanentReward(r)
	if err != nil {
		return nil, err
	}
	if op == "rankRewardList" {
		return map[string]any{"rewardList": []any{map[string]any{"startRank": int64(1), "endRank": int64(100), "awardData": []teamPveRewardItem{fixed}}}}, nil
	}
	l, err := e.teamPveRead(shared)
	if err != nil {
		return nil, err
	}
	group := fmt.Sprint(Get(r, 1061), ":", Get(r, 3301))
	scores, frozen := l.Finals[group]
	if !frozen {
		scores = []teamPveScore{}
		for _, s := range l.Scores {
			if s.Team.ServerID == Get(r, 1061) && s.Team.Difficulty == Get(r, 3301) {
				scores = append(scores, s)
			}
		}
		sort.Slice(scores, func(i, j int) bool {
			a, b := scores[i], scores[j]
			if a.Team.Storey != b.Team.Storey {
				return a.Team.Storey > b.Team.Storey
			}
			if a.Updated != b.Updated {
				return a.Updated < b.Updated
			}
			return a.Key < b.Key
		})
		if phase == 2 {
			if l.Finals == nil {
				l.Finals = map[string][]teamPveScore{}
			}
			l.Finals[group] = scores
			if err = writePrivate(shared, TeamPveLobbyKey, l); err != nil {
				return nil, err
			}
		}
	}
	rank, value := int64(0), int64(0)
	key := ""
	rows := []teamPveRankRow{}
	for i, s := range scores {
		n := int64(i + 1)
		if rank == 0 && s.Accounts[r.ID] == r.Account {
			rank = n
			value = s.Team.Storey
			key = s.Key
		}
		if n <= count {
			power := int64(0)
			if s.Team.FightTeam != nil {
				power = s.Team.FightTeam.Power
			}
			p, _ := json.Marshal(map[string]any{"teamName": s.Team.TeamName, "power": power, "teammate": s.Team.Teammate})
			rows = append(rows, teamPveRankRow{s.Team.Captain, n, s.Team.Storey, s.Updated, string(p)})
		}
	}
	if op == "rank" {
		return map[string]any{"list": rows, "myRank": rank, "myValue": value}, nil
	}
	if op != "gainRankAward" {
		return nil, Deny("unsupported team rank operation")
	}
	receipt, err := readPrivate[teamPveRankReceipt](r, "teamPve:rankReceipt")
	if err != nil {
		return nil, err
	}
	if phase != 2 || rank < 1 || rank > 100 || Get(r, 13301) > 0 || receipt.Week == week {
		return nil, Deny("team pve rank reward unavailable or claimed")
	}
	a := NewAward()
	if err = e.Grant(r, a, fixed.ID, fixed.Count); err != nil {
		return nil, err
	}
	if err = writePrivate(r, "teamPve:rankReceipt", teamPveRankReceipt{week, r.ID, r.Account, rank, key}); err != nil {
		return nil, err
	}
	r.Set(13301, 1)
	return map[string]any{"award": a}, nil
}
