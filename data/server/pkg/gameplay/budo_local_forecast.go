package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type BudoLocalChoice struct {
	Guess     []int64
	Support   int64
	Supported bool
}

func budoForecastPlayers(p *BudoLocalTournament, branch, stage, round int64) []int64 {
	seen := map[int64]bool{}
	for _, m := range p.Matches {
		if m.Branch == branch && m.Round == round {
			if m.Left > 0 {
				seen[m.Left] = true
			}
			if m.Right > 0 {
				seen[m.Right] = true
			}
		}
	}
	ids := []int64{}
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := p.Players[ids[i]], p.Players[ids[j]]
		if a.Power == b.Power {
			return a.ID < b.ID
		}
		return a.Power > b.Power
	})
	limit := 4
	if stage == 2 {
		limit = 8
	}
	if len(ids) > limit {
		ids = ids[:limit]
	}
	return ids
}
func (e *Engine) budoForecastSettle(world *storage.Role, p *BudoLocalTournament) error {
	ledger, err := readPrivate[BudoGuessSettlements](world, BudoGuessSettlementKey)
	if err != nil {
		return err
	}
	if ledger.Begin != p.Begin {
		ledger = BudoGuessSettlements{Begin: p.Begin, End: p.ShowEnd, Session: p.Session, Rounds: map[string]*BudoGuessRound{}}
	}
	if ledger.Rounds == nil {
		ledger.Rounds = map[string]*BudoGuessRound{}
	}
	for stage := int64(1); stage <= 2; stage++ {
		first, last := int64(1), int64(3)
		if stage == 2 {
			first, last = 4, 4
		}
		for round := first; round <= last; round++ {
			end := budoRoundEnd(p.Begin, round)
			if e.Sec() < end {
				continue
			}
			key := fmt.Sprintf("%d/%d", stage, round)
			if ledger.Rounds[key] != nil {
				continue
			}
			settlement := &BudoGuessRound{Stage: stage, Round: round, SettledAt: end, ClaimBegin: end, ClaimEnd: p.ShowEnd, Players: map[int64]*BudoGuessEntitlement{}}
			for id, choice := range p.Forecasts[key] {
				if len(choice.Guess) == 0 {
					continue
				}
				player := p.Players[id]
				if player == nil {
					continue
				}
				winners := map[int64]bool{}
				for _, m := range p.Matches {
					if m.Branch == player.Branch && m.Round == round && m.Winner > 0 {
						winners[m.Winner] = true
					}
				}
				n := 2
				if stage == 2 {
					n = 4
				}
				correct := int64(0)
				for _, guess := range choice.Guess[:min(n, len(choice.Guess))] {
					if winners[guess] {
						correct++
					}
				}
				rewards := []BudoGuessRewardItem{{Item: 100000, Count: 100}}
				if correct > 0 {
					rewards = append(rewards, BudoGuessRewardItem{Item: 101000, Count: correct})
				}
				settlement.Players[id] = &BudoGuessEntitlement{Account: player.Account, RightNum: correct, Rewards: rewards}
			}
			ledger.Rounds[key] = settlement
		}
	}
	return writePrivate(world, BudoGuessSettlementKey, ledger)
}

func (e *Engine) budoForecastCommand(p *BudoLocalTournament, r *storage.Role, op string, args gameconfig.Row) (any, error) {
	stage, round := args.N("stage"), args.N("round")
	if stage < 1 || stage > 2 {
		return nil, Deny("invalid budo forecast stage")
	}
	player := p.Players[r.ID]
	if player == nil {
		return nil, Deny("budo registration required")
	}
	if p.Forecasts == nil {
		p.Forecasts = map[string]map[int64]*BudoLocalChoice{}
	}
	if op == "myGuess" || op == "mySupport" {
		if stage == 1 && (round < 1 || round > 3) || stage == 2 && round != 4 {
			return nil, Deny("invalid budo forecast round")
		}
		start := p.Begin + round*86400 + 3600
		if e.Sec() < start || e.Sec() >= start+3600 {
			return nil, Deny("budo forecast window closed")
		}
		ids := budoForecastPlayers(p, player.Branch, stage, round)
		if len(ids) == 0 {
			return nil, Deny("budo contestants unavailable")
		}
		key := fmt.Sprintf("%d/%d", stage, round)
		if p.Forecasts[key] == nil {
			p.Forecasts[key] = map[int64]*BudoLocalChoice{}
		}
		choice := p.Forecasts[key][r.ID]
		if choice == nil {
			choice = &BudoLocalChoice{Support: -1}
			p.Forecasts[key][r.ID] = choice
		}
		if op == "mySupport" {
			index, valid := activityNumber(args["mySupportInfo"])
			if !valid || choice.Supported || index < 0 || index >= int64(len(ids)) {
				return nil, Deny("budo support unavailable")
			}
			award := NewAward()
			if err := e.Grant(r, award, 100000, 100); err != nil {
				return nil, err
			}
			choice.Supported = true
			choice.Support = index
			return map[string]any{"reward": award}, nil
		}
		guesses, err := activityList(args["myGuessInfo"])
		if err != nil {
			return nil, err
		}
		need := min(2, len(ids))
		if stage == 2 {
			need = len(ids)
		}
		if len(guesses) != need {
			return nil, Deny("invalid budo guess size")
		}
		allowed := map[int64]bool{}
		for _, id := range ids {
			allowed[id] = true
		}
		for _, id := range guesses {
			if !allowed[id] {
				return nil, Deny("invalid budo guess participant")
			}
			delete(allowed, id)
		}
		choice.Guess = append([]int64{}, guesses...)
		return map[string]any{}, nil
	}
	rows := []any{}
	first, last := int64(1), int64(3)
	if stage == 2 {
		first, last = 4, 4
	}
	for round := first; round <= last; round++ {
		key := fmt.Sprintf("%d/%d", stage, round)
		choice := p.Forecasts[key][r.ID]
		guess := []int64{}
		support := int64(-1)
		if choice != nil {
			guess = append(guess, choice.Guess...)
			if choice.Supported {
				support = choice.Support
			}
		}
		players := []any{}
		for index, id := range budoForecastPlayers(p, player.Branch, stage, round) {
			candidate := p.Players[id]
			hot := int64(0)
			for owner, selection := range p.Forecasts[key] {
				if other := p.Players[owner]; other != nil && other.Branch == player.Branch && selection.Supported && selection.Support == int64(index) {
					hot++
				}
			}
			scoreRank := int64(0)
			if candidate.Score > 0 {
				scoreRank = 1
				for _, other := range p.Players {
					if other.Branch == candidate.Branch && (other.Score > candidate.Score || other.Score == candidate.Score && other.ID < candidate.ID) {
						scoreRank++
					}
				}
			}
			players = append(players, map[string]any{"roleId": id, "playerId": id, "power": candidate.Power, "score": candidate.Score, "scoreRank": scoreRank, "hotScore": hot, "winTimes": 0, "supportNum": hot})
		}
		rows = append(rows, map[string]any{"round": round, "group": player.Branch, "roleInfoList": players, "myGuessInfo": guess, "mySupportInfo": support, "rightNum": 0, "reward": NewAward()})
	}
	if op == "supportBase" {
		return map[string]any{"supportList": rows}, nil
	}
	return map[string]any{"guessList": rows}, nil
}

func (e *Engine) BudoLocalAdvanceSettlement(world *storage.Role) error {
	if len(world.Data[BudoLocalKey]) == 0 {
		return nil
	}
	p, err := readPrivate[BudoLocalTournament](world, BudoLocalKey)
	if err != nil {
		return err
	}
	if err = e.budoLocalAdvance(world, &p); err != nil {
		return err
	}
	if err = e.budoForecastSettle(world, &p); err != nil {
		return err
	}
	return writePrivate(world, BudoLocalKey, p)
}
