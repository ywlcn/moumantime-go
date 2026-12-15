package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

func (e *Engine) teamPveChooseBuff(team *teamPveRecord, row gameconfig.Row) error {
	raw, _ := row["buff"].(string)
	if raw == "" {
		team.Combat.BuffOptions = nil
		team.Combat.BuffSelected = 0
		team.Combat.BuffDeadline = 0
		team.Team.BuffOptions = nil
		return nil
	}
	choices := []gameconfig.Row{}
	for _, entry := range strings.Split(raw, "|") {
		parts := strings.Split(entry, "=")
		if len(parts) != 2 {
			return Deny("invalid stage buff table")
		}
		id, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			return err
		}
		weight, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return err
		}
		cfg := e.Config.Get("TeamPveBuff", id)
		if cfg == nil || weight <= 0 {
			return Deny("stage buff unavailable")
		}
		if team.Combat.Buffs[id] < cfg.N("max") {
			choices = append(choices, gameconfig.Row{"tid": id, "weight": weight})
		}
	}
	st := team.Combat
	st.BuffOptions = nil
	st.BuffSelected = 0
	st.BuffDeadline = 0
	for len(choices) > 0 && len(st.BuffOptions) < 2 {
		pick, err := weightedSea(choices)
		if err != nil {
			return err
		}
		id := pick.N("tid")
		st.BuffOptions = append(st.BuffOptions, id)
		next := []gameconfig.Row{}
		for _, candidate := range choices {
			if candidate.N("tid") != id {
				next = append(next, candidate)
			}
		}
		choices = next
	}
	if len(st.BuffOptions) == 1 {
		return e.teamPveSettleBuff(team, st.BuffOptions[0])
	}
	team.Team.BuffOptions = append([]int64{}, st.BuffOptions...)
	return nil
}
func (e *Engine) teamPveSettleBuff(team *teamPveRecord, id int64) error {
	st := team.Combat
	if st.BuffSelected > 0 {
		return Deny("buff selection already committed")
	}
	found := false
	for _, v := range st.BuffOptions {
		if id == v {
			found = true
		}
	}
	if !found {
		return Deny("buff option not offered")
	}
	cfg := e.Config.Get("TeamPveBuff", id)
	if cfg == nil || st.Buffs[id] >= cfg.N("max") {
		return Deny("buff stack limit")
	}
	if st.Buffs == nil {
		st.Buffs = map[int64]int64{}
	}
	st.Buffs[id]++
	st.BuffSelected = id
	team.Team.BuffOptions = nil
	return nil
}
func (e *Engine) teamPveBuffCommand(team *teamPveRecord, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	st := team.Combat
	if op == "buffList" {
		return map[string]any{"buffList": st.Buffs}, nil
	}
	if actor.ID != team.Team.Captain || args.N("storey") != team.Team.Storey || len(st.BuffOptions) == 0 {
		return nil, Deny("captain stage buff selection unavailable")
	}
	if op == "buffCountdown" {
		if st.BuffSelected > 0 {
			return nil, Deny("buff already selected")
		}
		if st.BuffDeadline == 0 {
			st.BuffDeadline = e.Sec()*1000 + e.Config.Constants.N("TEAM_PVE_BUFF_TIME")*1000
		}
	}
	if op == "buffVote" {
		if err := e.teamPveSettleBuff(team, args.N("buffTid")); err != nil {
			return nil, err
		}
	}
	selected := []map[string]any{}
	if st.BuffSelected > 0 {
		selected = append(selected, map[string]any{"playerId": actor.ID, "buffTid": st.BuffSelected})
	}
	sort.Slice(selected, func(i, j int) bool {
		return gameconfig.Number(selected[i]["playerId"]) < gameconfig.Number(selected[j]["playerId"])
	})
	return map[string]any{"storey": team.Team.Storey, "selected": selected, "choiceDeadline": st.BuffDeadline}, nil
}
