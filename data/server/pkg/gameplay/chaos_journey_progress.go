package gameplay

import "shiguang/pkg/storage"

type ChaosJourneyExploreLog struct {
	Damage   string `json:"damage,omitempty" msgpack:"damage,omitempty"`
	Attacker int64  `json:"attackerPlayerId,omitempty" msgpack:"attackerPlayerId,omitempty"`
	Defeated bool   `json:"defeated" msgpack:"defeated"`
	BuffID   int64  `json:"buffId,omitempty" msgpack:"buffId,omitempty"`
	BuffNum  int64  `json:"buffNum,omitempty" msgpack:"buffNum,omitempty"`
	Created  int64  `json:"createTime" msgpack:"createTime"`
	Event    int64  `json:"eventId" msgpack:"eventId"`
	Type     int64  `json:"type" msgpack:"type"`
	Award    string `json:"award" msgpack:"award"`
}

func chaosJourneyNextRegions(s *ChaosJourneyExploreState) []int64 {
	if s.Region < 7 && s.Score >= s.Region*10 {
		return []int64{s.Region + 1}
	}
	return []int64{}
}
func (e *Engine) ChaosJourneyProgress(actor *storage.Role, op string, activity, region int64, consume bool) (any, error) {
	if activity != 818 || Get(actor, Key(2004, 8022)) == 0 {
		return nil, Deny("chaos journey locked")
	}
	p, _, _ := e.activityPeriod()
	s, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil {
		return nil, err
	}
	if op == "logPersonal" {
		rows := []ChaosJourneyExploreLog{}
		if s != nil && s.Period == p {
			for i := len(s.Logs) - 1; i >= 0; i-- {
				rows = append(rows, s.Logs[i])
			}
		}
		return map[string]any{"itemList": rows}, nil
	}
	if op != "goRegion" || s == nil || s.Period != p || !s.Entered || s.Event != nil || region != s.Region+1 || region > 7 || e.Config.Get("ChaosJourneyArea", region) == nil {
		return nil, Deny("chaos next region unavailable")
	}
	if consume {
		if err = Spend(actor, 101000, 1); err != nil {
			return nil, err
		}
	} else if len(chaosJourneyNextRegions(s)) == 0 {
		return nil, Deny("chaos next region score required")
	}
	s.Region = region
	s.HitSeq++
	if err = writePrivate(actor, chaosJourneyStateKey, s); err != nil {
		return nil, err
	}
	return e.ChaosJourneyExplore(actor, "enter", 818, 0, 0, 0)
}

// This is a display snapshot of actual persisted presence, never an authority
// for attacks or resource mutations. No anonymous opponents are fabricated.
func (e *Engine) ChaosJourneyRegionPlayers(actor *storage.Role, roles []*storage.Role) ([]any, error) {
	p, _, _ := e.activityPeriod()
	own, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil {
		return nil, err
	}
	out := []any{}
	if own == nil || own.Period != p {
		return out, nil
	}
	for _, r := range roles {
		if r.ID == actor.ID {
			continue
		}
		s, er := readPrivate[*ChaosJourneyExploreState](r, chaosJourneyStateKey)
		if er != nil {
			return nil, er
		}
		if s != nil && s.Period == p && s.Entered && s.Region == own.Region {
			out = append(out, map[string]any{"playerId": r.ID, "sameUnion": Get(actor, 1052) > 0 && Get(actor, 1052) == Get(r, 1052)})
		}
	}
	return out, nil
}
