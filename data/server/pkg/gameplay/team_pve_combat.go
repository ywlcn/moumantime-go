package gameplay

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type teamPveFrozenCombat struct {
	Team         battle.Team     `json:"team"`
	Bonuses      map[int64]int64 `json:"bonuses"`
	EnemyBonuses map[int64]int64 `json:"enemyBonuses"`
	Passive      []bool          `json:"passive"`
}

func teamPveFreeze(t battle.Team) teamPveFrozenCombat {
	p := make([]bool, len(t.Skills))
	for i, s := range t.Skills {
		p[i] = s.Passive
	}
	return teamPveFrozenCombat{t, t.Bonuses, t.EnemyBonuses, p}
}
func (f teamPveFrozenCombat) restore() battle.Team {
	t := f.Team
	t.Skills = append([]battle.ExtraSkill{}, t.Skills...)
	t.Bonuses = f.Bonuses
	t.EnemyBonuses = f.EnemyBonuses
	for i, p := range f.Passive {
		if i < len(t.Skills) {
			t.Skills[i].Passive = p
		}
	}
	return t
}

type teamPveCombatState struct {
	Buffs        map[int64]int64     `json:"buffs"`
	BuffOptions  []int64             `json:"buffOptions"`
	BuffDeadline int64               `json:"buffDeadline"`
	BuffSelected int64               `json:"buffSelected"`
	Own          teamPveFrozenCombat `json:"own"`
	Attempt      int64               `json:"attempt"`
	LastBattle   int64               `json:"lastBattle"`
	CaptainAway  int64               `json:"captainAway"`
	Finished     bool                `json:"finished"`
}
type teamPveReport struct {
	TeamName   string          `json:"teamName" msgpack:"teamName"`
	Difficulty int64           `json:"difficulty" msgpack:"difficulty"`
	Storey     int64           `json:"storey" msgpack:"storey"`
	Time       int64           `json:"time" msgpack:"time"`
	Win        bool            `json:"win" msgpack:"win"`
	ReportID   string          `json:"reportId" msgpack:"reportId"`
	Teammate   []TeamPveMember `json:"teammate" msgpack:"teammate"`
	Result     battle.Result   `json:"result" msgpack:"-"`
}

func (e *Engine) teamPveReplay(r *storage.Role, id string) (any, bool, error) {
	records, err := readPrivate[[]teamPveReport](r, "teamPve:reports")
	if err != nil {
		return nil, true, err
	}
	for _, record := range records {
		if record.ReportID == id && record.Result.Report != "" {
			return map[string]any{"fightResult": record.Result}, true, nil
		}
	}
	return nil, false, nil
}
func (e *Engine) teamPveCombatCommand(team *teamPveRecord, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if op == "fightReport" {
		records, err := readPrivate[[]teamPveReport](actor, "teamPve:reports")
		if records == nil {
			records = []teamPveReport{}
		}
		return map[string]any{"reportList": records}, err
	}
	if team == nil {
		return nil, Deny("team membership required")
	}
	index := teamPveMemberIndex(team, actor.ID)
	if index < 0 {
		return nil, Deny("actual team member required")
	}
	if op == "teamLock" {
		if team.Team.Captain != actor.ID || team.Team.TeamState != 0 {
			return nil, Deny("unlocked captain required")
		}
		for _, member := range team.Team.Teammate {
			r := roles[team.Accounts[member.PlayerID]]
			if r == nil || r.ID != member.PlayerID || Get(r, 4301) >= e.Config.Constants.N("TEAM_PVE_BATTLE_NUM") {
				return nil, Deny("member attempt exhausted")
			}
			if member.PlayerID != actor.ID && member.State != 1 {
				return nil, Deny("all actual members must be ready")
			}
		}
		own, err := e.teamPveOwnCombat(team, roles)
		if err != nil {
			return nil, err
		}
		team.Combat = &teamPveCombatState{Own: teamPveFreeze(own), Buffs: map[int64]int64{}}
		team.Team.TeamState = 1
		team.Team.Storey = 0
		team.Team.LoseCount = 0
		team.Team.OpTime = e.Sec() * 1000
		for i := range team.Team.Teammate {
			member := &team.Team.Teammate[i]
			r := roles[team.Accounts[member.PlayerID]]
			r.Set(4301, Get(r, 4301)+1)
			member.ChallengeCount = Get(r, 4301)
			member.State = 1
		}
		team.Applications = map[int64]TeamPveApplication{}
		team.ApplicantAccounts = map[int64]string{}
		return map[string]any{"team": e.teamPveView(team, actor.ID)}, nil
	}
	if team.Team.TeamState != 1 || team.Combat == nil {
		return nil, Deny("active challenge required")
	}
	st := team.Combat
	switch op {
	case "sweep":
		return e.teamPveSweep(team, actor, roles)
	case "buffList", "buffCountdown", "buffVote":
		return e.teamPveBuffCommand(team, actor, op, args)
	case "teamStepOut", "teamComeBack":
		if st.Finished || team.Team.Teammate[index].State == 5 {
			return nil, Deny("challenge ended")
		}
		state := int64(3)
		if op == "teamComeBack" {
			state = 1
		}
		team.Team.Teammate[index].State = state
		if actor.ID == team.Team.Captain {
			if op == "teamStepOut" {
				if st.CaptainAway == 0 {
					st.CaptainAway = e.Sec() * 1000
					team.Team.OpTime = st.CaptainAway
				}
			} else {
				st.CaptainAway = 0
				team.Team.OpTime = e.Sec() * 1000
			}
		}
		return map[string]any{}, nil
	case "teamTakeOver":
		if st.Finished || team.Team.Captain == actor.ID || team.Team.Teammate[index].State == 5 || st.CaptainAway == 0 || e.Sec()*1000 < st.CaptainAway+e.Config.Constants.N("TEAM_PVE_LEAVE_TIME")*60000 {
			return nil, Deny("captain takeover unavailable")
		}
		team.Team.Captain = actor.ID
		st.CaptainAway = 0
		team.Team.OpTime = e.Sec() * 1000
		for i := range team.Team.Teammate {
			if team.Team.Teammate[i].State != 5 {
				team.Team.Teammate[i].State = 1
			}
		}
		return map[string]any{}, nil
	case "battle":
		if st.Finished || team.Team.Captain != actor.ID || team.Team.Teammate[index].State != 1 || st.LastBattle == e.Sec()*1000 {
			return nil, Deny("challenge cannot start another fight")
		}
		var row gameconfig.Row
		for _, candidate := range e.Config.Tables["TeamPve"] {
			if candidate.N("difficulty") == team.Team.Difficulty && candidate.N("level") == team.Team.Storey+1 {
				row = candidate
				break
			}
		}
		if row == nil {
			return nil, Deny("next stage missing")
		}
		if len(st.BuffOptions) > 0 && st.BuffSelected == 0 {
			if st.BuffDeadline > 0 && e.Sec()*1000 >= st.BuffDeadline {
				if err := e.teamPveSettleBuff(team, st.BuffOptions[0]); err != nil {
					return nil, err
				}
			} else {
				return nil, Deny("team pve buff selection required")
			}
		}
		enemy, err := e.teamPveEnemyCombat(row)
		if err != nil {
			return nil, err
		}
		st.Attempt++
		own := st.Own.restore()
		for id, count := range st.Buffs {
			own.Skills = append(own.Skills, battle.ExtraSkill{Tid: e.Config.Get("TeamPveBuff", id).N("skill"), Level: count, Passive: true})
		}
		result, err := battle.RunTeamPveOrder(e.Config, own, enemy, team.Team.TeamID^st.Attempt^row.N("tid"), row.B("npc_first_attack"))
		if err != nil {
			return nil, err
		}
		st.LastBattle = e.Sec() * 1000
		team.Team.OpTime = st.LastBattle
		if result.Win {
			team.Team.Storey = row.N("level")
			if err := e.teamPveChooseBuff(team, row); err != nil {
				return nil, err
			}
		} else {
			team.Team.LoseCount++
		}
		hasNext := false
		for _, candidate := range e.Config.Tables["TeamPve"] {
			if candidate.N("difficulty") == team.Team.Difficulty && candidate.N("level") == team.Team.Storey+1 {
				hasNext = true
				break
			}
		}
		st.Finished = team.Team.LoseCount >= e.Config.Constants.N("TEAM_PVE_LOSE_NUM") || !hasNext
		ended := []TeamPveMember{}
		for i := range team.Team.Teammate {
			member := &team.Team.Teammate[i]
			r := roles[team.Accounts[member.PlayerID]]
			if r == nil || r.ID != member.PlayerID {
				return nil, Deny("battle member disappeared")
			}
			if result.Win {
				r.Set(6301, max(Get(r, 6301), team.Team.Storey))
				member.Storey = Get(r, 6301)
			}
			if st.Finished {
				member.State = 5
				ended = append(ended, *member)
			}
			records, err := readPrivate[[]teamPveReport](r, "teamPve:reports")
			if err != nil {
				return nil, err
			}
			identity, _ := json.Marshal([]any{r.ID, team.Team.TeamID, st.Attempt, st.LastBattle, result})
			hash := sha256.Sum256(identity)
			saved := result
			saved.ReportID = "local" + hex.EncodeToString(hash[:])
			record := teamPveReport{team.Team.TeamName, team.Team.Difficulty, row.N("level"), st.LastBattle, result.Win, saved.ReportID, append([]TeamPveMember{}, team.Team.Teammate...), saved}
			records = append(records, record)
			if len(records) > 50 {
				records = records[len(records)-50:]
			}
			if err = writePrivate(r, "teamPve:reports", records); err != nil {
				return nil, err
			}
		}
		return map[string]any{"team": e.teamPveView(team, actor.ID), "result": result, "teammateList": ended, "buffOptions": st.BuffOptions}, nil
	}
	return nil, Deny("unsupported team combat action")
}
