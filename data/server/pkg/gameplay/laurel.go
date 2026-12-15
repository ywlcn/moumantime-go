package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type LaurelBox struct {
	Open     bool  `json:"open" msgpack:"open"`
	EffectID int64 `json:"effectId" msgpack:"effectId"`
}

type laurelState struct {
	Period, Round, Total, Day, Daily, Coins int64
	Ten, Settled                            bool
	Count, Quality, Axes                    int64
	Effects                                 []int64
	Boxes                                   []LaurelBox
	Replies                                 map[int64]map[string]any
}

func (e *Engine) laurelState(r *storage.Role) (*laurelState, error) {
	s, err := readPrivate[*laurelState](r, "laurel:v1")
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	if s == nil || s.Period != period {
		s = &laurelState{Period: period, Quality: 1, Settled: true, Boxes: []LaurelBox{}}
	}
	day := (e.Sec() + 28800) / 86400
	if s.Day != day {
		s.Day, s.Daily = day, 0
	}
	return s, nil
}

func laurelView(s *laurelState) map[string]any {
	boxes, count, quality := s.Boxes, s.Count, s.Quality
	if s.Settled {
		boxes, count, quality = []LaurelBox{}, 0, 1
	}
	return map[string]any{"boxes": boxes, "osmanthusCount": count, "osmanthusQuality": quality, "ten": s.Ten, "recvDailyRewardsTime": int64(0)}
}

func (e *Engine) LaurelCommand(world, actor *storage.Role, op string, args gameconfig.Row) (any, *LaurelNotice, []LaurelAudience, error) {
	if actor.ID <= 0 || actor.Account == "" || Get(actor, 1061) <= 0 || Get(actor, Key(2004, 6151)) == 0 {
		return nil, nil, nil, Deny("laurel locked")
	}
	if !e.activityOpen() {
		return nil, nil, nil, Deny("laurel activity closed")
	}
	s, err := e.laurelState(actor)
	if err != nil {
		return nil, nil, nil, err
	}
	b, err := e.laurelWorld(world, Get(actor, 1061))
	if err != nil {
		return nil, nil, nil, err
	}
	if old, ok := b.Members[actor.Account]; ok && old.ID != actor.ID {
		return nil, nil, nil, Deny("laurel member identity changed")
	}
	if _, ok := b.Members[actor.Account]; !ok && len(b.Members) >= 2048 {
		return nil, nil, nil, Deny("laurel population full")
	}
	b.Members[actor.Account] = LaurelAudience{Account: actor.Account, ID: actor.ID}
	var out any
	var notice *LaurelNotice
	switch op {
	case "getActivityInfo":
		out = laurelView(s)
	case "getPrizeReports":
		n := args.N("count")
		if n < 1 || n > 100 {
			return nil, nil, nil, Deny("invalid laurel record count")
		}
		records := []any{}
		for i := len(b.Notices) - 1; i >= 0 && len(records) < int(n); i-- {
			records = append(records, b.Notices[i].Data)
		}
		out = map[string]any{"records": records}
	case "prayer":
		if !s.Settled {
			return nil, nil, nil, Deny("finish current laurel prayer first")
		}
		cost := int64(1)
		if args.B("ten") {
			cost = 5
		}
		if s.Daily+cost > 500 {
			return nil, nil, nil, Deny("laurel daily prayer limit")
		}
		if err = Spend(actor, 110356, cost); err != nil {
			return nil, nil, nil, err
		}
		effects := []int64{7, 7}
		for len(effects) < 5 {
			n, er := randomBelow(6)
			if er != nil {
				return nil, nil, nil, er
			}
			effects = append(effects, n+1)
		}
		for i := len(effects) - 1; i > 0; i-- {
			j, er := randomBelow(int64(i + 1))
			if er != nil {
				return nil, nil, nil, er
			}
			effects[i], effects[j] = effects[j], effects[i]
		}
		s.Round++
		s.Ten, s.Settled, s.Count, s.Quality, s.Axes = args.B("ten"), false, 1, 1, 0
		s.Effects, s.Boxes, s.Replies = effects, make([]LaurelBox, 5), map[int64]map[string]any{}
		s.Total += cost
		s.Daily += cost
		out = laurelView(s)
	case "openBox":
		id := args.N("boxId")
		if id < 0 || id >= int64(len(s.Boxes)) {
			return nil, nil, nil, Deny("invalid laurel box")
		}
		if old := s.Replies[id]; old != nil {
			return old, nil, nil, nil
		}
		if s.Settled || len(s.Effects) != 5 {
			return nil, nil, nil, Deny("no active laurel prayer")
		}
		effect := s.Effects[id]
		s.Boxes[id] = LaurelBox{Open: true, EffectID: effect}
		switch effect {
		case 1, 2, 3:
			s.Count = min(int64(13), s.Count+effect)
		case 4, 5:
			s.Count = min(int64(13), s.Count*(effect-2))
		case 6:
			s.Quality = min(int64(5), s.Quality+2)
		case 7:
			s.Axes++
		default:
			return nil, nil, nil, Deny("invalid laurel saved effect")
		}
		award := NewAward()
		if s.Axes == 2 {
			multiplier := int64(1)
			if s.Ten {
				multiplier = 5
			}
			count := s.Count * multiplier
			prize, er := activityPoolPrize("laurel.quality", s.Quality-1)
			if er != nil {
				return nil, nil, nil, er
			}
			coins, er := activityPoolPrize("laurel.coins", s.Quality-1)
			if er != nil {
				return nil, nil, nil, er
			}
			if err = e.Grant(actor, award, prize.Item, count*prize.Count); err != nil {
				return nil, nil, nil, err
			}
			if err = e.Grant(actor, award, coins.Item, count*coins.Count); err != nil {
				return nil, nil, nil, err
			}
			s.Coins += count * coins.Count
			s.Settled = true
			b.Sequence++
			notice = &LaurelNotice{Sequence: b.Sequence, Period: s.Period, Server: Get(actor, 1061), Data: map[string]any{"playerId": actor.ID, "rewards": award, "osmanthusQuality": s.Quality, "osmanthusCount": s.Count, "ten": s.Ten, "time": e.Sec() * 1000}}
			b.Notices = append(b.Notices, *notice)
			if len(b.Notices) > 100 {
				b.Notices = b.Notices[len(b.Notices)-100:]
			}
		}
		out = map[string]any{"boxInfo": s.Boxes[id], "osmanthusCount": s.Count, "osmanthusQuality": s.Quality, "reward": award}
		s.Replies[id] = out.(map[string]any)
	default:
		return nil, nil, nil, Deny("unsupported laurel operation")
	}
	actor.Set(Key(4312, LaurelActivityID), s.Total)
	actor.Set(Key(5312, LaurelActivityID), s.Daily)
	actor.Set(Key(12312, LaurelActivityID), s.Coins)
	// getActivityInfo does not copy its ten field into LaurelDt; restoring the
	// authoritative scalar keeps a rejoined unfinished five-prayer round correct.
	if !s.Settled {
		actor.Set(1312, s.Ten)
	}
	p, err := e.activityProgress(actor, LaurelActivityID)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, c := range LaurelDefinition().Conditions {
		p.Progress[c.ID] = s.Total
	}
	if err = saveActivityProgress(actor, LaurelActivityID, p); err != nil {
		return nil, nil, nil, err
	}
	if err = writePrivate(actor, "laurel:v1", s); err != nil {
		return nil, nil, nil, err
	}
	if err = writePrivate(world, fmt.Sprintf("laurel:world:v1:%d", Get(actor, 1061)), b); err != nil {
		return nil, nil, nil, err
	}
	return out, notice, laurelAudiences(b), nil
}
