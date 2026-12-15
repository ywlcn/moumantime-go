package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

const skyBattleGuessKey = "sky-battle:guess:v1"

type SkyBattleGuessState struct {
	Period  int64
	Teams   []int64
	Claimed bool
}
type skyBattleGuessBook struct {
	Period int64
	Picks  map[int64][]int64
}

func (e *Engine) SkyBattleGuess(world, actor *storage.Role, op string, activity, round int64, picks []int64) (any, error) {
	if activity != 805 || round != 1 || Get(actor, Key(2004, 8029)) == 0 {
		return nil, Deny("sky guess unavailable")
	}
	p, _, _ := e.activityPeriod()
	if op == "getGuess" {
		if empty, err := e.skyBattleEmptyGuessRead(world, actor, p); err != nil {
			return nil, err
		} else if empty {
			actor.Set(Key(3329, 1), false)
			return map[string]any{"tierHits": []any{}, "round": int64(1), "candidateTeams": []any{}, "myGuessTeamIds": []int64{}, "guessed": false, "resultTier": int64(0), "rewardReceived": false}, nil
		}
	}
	q, err := e.skyBattleQualification(world)
	if err != nil {
		return nil, err
	}
	saved, err := readPrivate[*SkyBattleGuessState](actor, skyBattleGuessKey)
	if err != nil {
		return nil, err
	}
	if saved == nil || saved.Period != p {
		saved = &SkyBattleGuessState{Period: p, Teams: []int64{}}
	}
	book, err := readPrivate[*skyBattleGuessBook](world, "sky-battle:guess-counts:v1")
	if err != nil {
		return nil, err
	}
	if book == nil || book.Period != p {
		book = &skyBattleGuessBook{Period: p, Picks: map[int64][]int64{}}
	}
	candidates := []any{}
	known := map[int64]bool{}
	for _, r := range q.FinalRoom.Teams {
		v := skyBattleTeamView(&r.Team, false)
		power := int64(0)
		for _, m := range r.Team.Members {
			power += m.FormationPower
		}
		v["totalPower"] = power
		v["guessCount"] = int64(0)
		candidates = append(candidates, v)
		known[r.Team.ID] = true
	}
	if op == "setGuess" {
		if e.Sec() >= p+4*86400+3600 || len(picks) != 3 || len(candidates) < 3 {
			return nil, Deny("sky guess selection closed or incomplete")
		}
		seen := map[int64]bool{}
		for _, id := range picks {
			if !known[id] || seen[id] {
				return nil, Deny("sky guess invalid team")
			}
			seen[id] = true
		}
		saved.Teams = append([]int64(nil), picks...)
		if err = writePrivate(actor, skyBattleGuessKey, saved); err != nil {
			return nil, err
		}
		book.Picks[actor.ID] = append([]int64(nil), picks...)
		if err = writePrivate(world, "sky-battle:guess-counts:v1", book); err != nil {
			return nil, err
		}
	} else if op != "getGuess" && op != "guessReward" {
		return nil, Deny("unknown sky guess operation")
	}
	tier := int64(0)
	tierHits := []any{}
	if e.skyBattleFinalFinished() {
		result, er := e.skyBattleFinalFreeze(world)
		if er != nil {
			return nil, er
		}
		if len(result.Rooms) > 0 {
			for i, team := range result.Rooms[0].Teams {
				if i >= 3 {
					break
				}
				if len(saved.Teams) == 3 && saved.Teams[i] == team.Team.ID {
					tier++
				}
			}
		}
	}
	if e.skyBattleFinalFinished() {
		result, er := e.skyBattleFinalFreeze(world)
		if er != nil {
			return nil, er
		}
		for target := int64(1); target <= 3; target++ {
			players := []any{}
			for player, votes := range book.Picks {
				hit := int64(0)
				if len(votes) == 3 {
					for i, row := range result.Rooms[0].Teams {
						if i >= 3 {
							break
						}
						if votes[i] == row.Team.ID {
							hit++
						}
					}
				}
				if hit == target {
					players = append(players, map[string]any{"playerId": player})
				}
			}
			sort.Slice(players, func(i, j int) bool {
				return players[i].(map[string]any)["playerId"].(int64) < players[j].(map[string]any)["playerId"].(int64)
			})
			tierHits = append(tierHits, map[string]any{"tier": target, "players": players})
		}
	}

	if op == "guessReward" {
		if tier == 0 || saved.Claimed {
			return nil, Deny("sky guess reward unavailable or received")
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, specialFixedReward(fmt.Sprintf("Guess%d", tier))); err != nil {
			return nil, err
		}
		saved.Claimed = true
		if err = writePrivate(actor, skyBattleGuessKey, saved); err != nil {
			return nil, err
		}
		actor.Set(Key(3329, 1), true)
		return map[string]any{"awardData": award}, nil
	}
	actor.Set(Key(3329, 1), saved.Claimed)
	for _, row := range candidates {
		v := row.(map[string]any)
		count := int64(0)
		for _, votes := range book.Picks {
			for _, id := range votes {
				if id == v["teamId"].(int64) {
					count++
				}
			}
		}
		v["guessCount"] = count
	}
	return map[string]any{"tierHits": tierHits, "round": int64(1), "candidateTeams": candidates, "myGuessTeamIds": saved.Teams, "guessed": len(saved.Teams) == 3, "resultTier": tier, "rewardReceived": saved.Claimed}, nil
}

func (e *Engine) SkyBattleGuessProject(actor *storage.Role) error {
	p, _, _ := e.activityPeriod()
	s, err := readPrivate[*SkyBattleGuessState](actor, skyBattleGuessKey)
	if err != nil {
		return err
	}
	actor.Set(Key(3329, 1), s != nil && s.Period == p && s.Claimed)
	return nil
}
