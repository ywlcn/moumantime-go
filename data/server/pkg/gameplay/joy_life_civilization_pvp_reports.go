package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Reports expose already committed gameplay. Reads never award or settle rewards.
func (e *Engine) JoyLifeCivilPVPReports(world, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 816 || !e.JoyLifePublished(actor) {
		return nil, Deny("joy life reports locked")
	}
	selected, err := readPrivate[int64](actor, "joy-life:civilization:selected")
	if err != nil {
		return nil, err
	}
	if selected != 816 || Get(actor, 16180) != 816 {
		return nil, Deny("civilization not current")
	}
	book, err := e.joyCivilPVPBook(world, Get(actor, 1061))
	if err != nil {
		return nil, err
	}
	rounds := []int64{}
	for round := range book.Rounds {
		rounds = append(rounds, round)
	}
	sort.Slice(rounds, func(i, j int) bool { return rounds[i] < rounds[j] })
	id := args.N("playerId")
	if op == "getPvpReport" {
		id = args.N("userId")
	}
	if op != "getCampScoreRecord" && op != "getPlayerPvpScore" && op != "getPvpReport" {
		return nil, Deny("unknown joy life report")
	}
	camp := args.N("campId")
	if op == "getCampScoreRecord" && (camp < 101 || camp > 104) {
		return nil, Deny("invalid camp")
	}
	if op != "getCampScoreRecord" {
		known := id == actor.ID
		for _, r := range book.Rounds {
			known = known || r.Members[id] != nil
		}
		if id <= 0 || !known {
			return nil, Deny("unknown pvp participant")
		}
	}
	scores, person, camps := []any{}, []any{}, []any{}
	for _, round := range rounds {
		r := book.Rounds[round]
		if op == "getCampScoreRecord" {
			scores = append(scores, map[string]any{"round": round, "score": r.CampScore[camp]})
			continue
		}
		if p := r.Members[id]; p != nil {
			scores = append(scores, map[string]any{"round": round, "score": p.SeizeScore})
			person = append(person, map[string]any{"round": round, "kill": p.Kills, "killScore": int64(0), "seize": p.Seizes, "seizeScore": p.SeizeScore})
		}
		if op == "getPvpReport" {
			order := []int64{101, 102, 103, 104}
			sort.SliceStable(order, func(i, j int) bool { return r.CampScore[order[i]] > r.CampScore[order[j]] })
			list := []any{}
			rank := int64(1)
			for i, c := range order {
				if i > 0 && r.CampScore[c] != r.CampScore[order[i-1]] {
					rank = int64(i + 1)
				}
				list = append(list, map[string]any{"campId": c, "rank": rank, "score": r.CampScore[c]})
			}
			camps = append(camps, map[string]any{"round": round, "camp": list})
		}
	}
	if op == "getPvpReport" {
		return map[string]any{"person": person, "camp": camps}, nil
	}
	return map[string]any{"score": scores}, nil
}
