package gameplay

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const unionCongratulateKey = "union-congratulate:v1"

// Private persistence has explicit fields; public cards are separately projected.
type unionCongratulateRecord struct {
	ID                             string
	Tid, Owner, Begin, Skin, Union int64
	Members                        map[int64]string
	Participants                   map[int64]int64
	Settled                        bool
}
type unionCongratulateBook struct {
	Cards map[string]*unionCongratulateRecord
}
type unionCongratulatePlayer struct {
	Day, Granted int64
	Viewed       map[string]bool
}

func (c *unionCongratulateRecord) public() any {
	return map[string]any{"congratulateId": c.ID, "tid": c.Tid, "initiatorPlayerId": c.Owner, "beginTime": c.Begin, "giantSkin": c.Skin}
}
func (e *Engine) unionCongrats(world *storage.Role) (*unionCongratulateBook, error) {
	b, err := readPrivate[*unionCongratulateBook](world, unionCongratulateKey)
	if err != nil {
		return nil, err
	}
	if b == nil {
		b = &unionCongratulateBook{}
	}
	if b.Cards == nil {
		b.Cards = map[string]*unionCongratulateRecord{}
	}
	return b, nil
}
func (e *Engine) unionCongratulatePlayer(r *storage.Role) (*unionCongratulatePlayer, error) {
	p, err := readPrivate[*unionCongratulatePlayer](r, unionCongratulateKey)
	if err != nil {
		return nil, err
	}
	if p == nil {
		p = &unionCongratulatePlayer{}
	}
	day := (e.Sec() + 28800) / 86400
	if p.Day != day {
		p.Day = day
		p.Granted = 0
	}
	if p.Viewed == nil {
		p.Viewed = map[string]bool{}
	}
	return p, nil
}
func (e *Engine) UnionCongratulateSnapshot(world, actor *storage.Role) ([]any, []string, []string, error) {
	b, err := e.unionCongrats(world)
	if err != nil {
		return nil, nil, nil, err
	}
	p, err := e.unionCongratulatePlayer(actor)
	if err != nil {
		return nil, nil, nil, err
	}
	u, err := ReadUnions(world)
	if err != nil {
		return nil, nil, nil, err
	}
	g := u.ForRole(actor.ID)
	cards := []any{}
	got, viewed := []string{}, []string{}
	ids := []string{}
	for id := range b.Cards {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		c := b.Cards[id]
		if g == nil || c.Union != g.ID || c.Members[actor.ID] != actor.Account {
			continue
		}
		if _, ok := c.Participants[actor.ID]; ok {
			got = append(got, id)
		}
		if p.Viewed[id] {
			viewed = append(viewed, id)
		}
		if !c.Settled && (e.Sec()*1000 < c.Begin+e.Config.Constants.N("UNION_CONGRATULATE_DURATION")*1000 || c.Owner == actor.ID) {
			cards = append(cards, c.public())
		}
	}
	return cards, got, viewed, nil
}
func (e *Engine) UnionCongratulate(world, actor *storage.Role, op string, tid int64, id string, ids []string) (any, map[string]bool, error) {
	deny := func(s string) (any, map[string]bool, error) { return nil, nil, Deny(s) }
	u, err := ReadUnions(world)
	if err != nil {
		return nil, nil, err
	}
	g := u.ForRole(actor.ID)
	if Get(actor, Key(2004, 116)) == 0 || g == nil || g.Members[actor.ID].Account != actor.Account {
		return deny("union membership required")
	}
	b, err := e.unionCongrats(world)
	if err != nil {
		return nil, nil, err
	}
	p, err := e.unionCongratulatePlayer(actor)
	if err != nil {
		return nil, nil, err
	}
	recipients := map[string]bool{}
	var result any = map[string]any{}
	duration := e.Config.Constants.N("UNION_CONGRATULATE_DURATION")
	if duration <= 0 {
		return deny("congratulate duration unavailable")
	}
	for id, c := range b.Cards {
		if e.Sec()*1000 >= c.Begin+30*86400*1000 {
			delete(b.Cards, id)
		}
	}
	switch op {
	case "initiate":
		row := e.Config.Get("UnionCongratulate", tid)
		if row == nil {
			return deny("unknown congratulations milestone")
		}
		if err = e.Require(actor, row["need_con"], 0); err != nil {
			return nil, nil, err
		}
		if Get(actor, Key(1054, tid)) != 0 {
			return deny("milestone already shared")
		}
		if len(b.Cards) >= 16384 {
			return deny("congratulation records full")
		}
		id = fmt.Sprintf("%d:%d:%d", g.ID, actor.ID, tid)
		if b.Cards[id] != nil {
			return deny("duplicate congratulations card")
		}
		c := &unionCongratulateRecord{ID: id, Tid: tid, Owner: actor.ID, Begin: e.Sec() * 1000, Union: g.ID, Members: map[int64]string{}, Participants: map[int64]int64{}}
		kind, args := Args(row["need_con"])
		giant := int64(0)
		if len(args) > 0 {
			if kind == 38 {
				giant = gameconfig.Number(args[0])
			} else if kind == 362 {
				giant = e.Config.Get("GiantEffect", gameconfig.Number(args[0])).N("giant")
			}
		}
		if giant > 0 {
			index := int64(0)
			for _, skin := range e.Config.Tables["GiantSkin"] {
				if skin.N("giant") == giant {
					if c.Skin == 0 || index == Get(actor, Key(19022, giant)) {
						c.Skin = skin.N("tid")
					}
					index++
				}
			}
		}
		for mid, m := range g.Members {
			c.Members[mid] = m.Account
			recipients[m.Account] = true
		}
		b.Cards[id] = c
		actor.Set(Key(1054, tid), e.Sec()*1000)
		result = map[string]any{"card": c.public()}
	case "participationCount":
		if len(ids) > 100 {
			return deny("too many congratulations ids")
		}
		counts := map[string]int{}
		for _, id := range ids {
			c := b.Cards[id]
			if c == nil || c.Union != g.ID || c.Members[actor.ID] != actor.Account {
				return deny("foreign congratulations card")
			}
			counts[id] = len(c.Participants)
		}
		result = map[string]any{"countMap": counts}
	case "markViewed":
		if len(ids) < 1 || len(ids) > 100 {
			return deny("invalid viewed card list")
		}
		for _, id := range ids {
			c := b.Cards[id]
			if c == nil || c.Union != g.ID || c.Members[actor.ID] != actor.Account {
				return deny("foreign congratulations card")
			}
			p.Viewed[id] = true
		}
	case "congratulate", "settlement":
		c := b.Cards[id]
		if c == nil || c.Union != g.ID || c.Members[actor.ID] != actor.Account {
			return deny("foreign congratulations card")
		}
		if c.Settled {
			return deny("congratulations settled")
		}
		expired := e.Sec()*1000 >= c.Begin+duration*1000
		if op == "settlement" {
			if actor.ID != c.Owner || !expired {
				return deny("congratulations settlement unavailable")
			}
			participants := []int64{}
			total := int64(0)
			for pid, amount := range c.Participants {
				participants = append(participants, pid)
				total += amount
			}
			sort.Slice(participants, func(i, j int) bool { return participants[i] < participants[j] })
			if len(participants) > 2 {
				participants = participants[:2]
			}
			result = map[string]any{"participantNum": len(c.Participants), "totalDiamond": total, "randomTwoPlayerIds": participants}
			c.Settled = true
		} else {
			if actor.ID == c.Owner || expired {
				return deny("congratulation unavailable")
			}
			if _, ok := c.Participants[actor.ID]; ok {
				return deny("already congratulated")
			}
			row := e.Config.Get("UnionCongratulate", c.Tid)
			lo, hi := row.N("reward_count_min"), row.N("reward_count_max")
			if lo < 0 || hi < lo || hi > 1000000 {
				return deny("invalid congratulations reward")
			}
			sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", id, actor.ID)))
			amount := lo + int64(binary.BigEndian.Uint64(sum[:8])%uint64(hi-lo+1))
			limit := e.Config.Constants.N("UNION_CONGRATULATE_DAILY_DIAMOND_LIMIT")
			if limit < 0 {
				return deny("invalid daily cap")
			}
			amount = min(amount, max(0, limit-p.Granted))
			award := NewAward()
			if amount > 0 {
				if err = e.Grant(actor, award, 101000, amount); err != nil {
					return nil, nil, err
				}
			}
			p.Granted += amount
			c.Participants[actor.ID] = amount
			result = map[string]any{"awardData": award}
		}
	default:
		return deny("unknown congratulations operation")
	}
	for id, c := range b.Cards {
		if c.Settled && e.Sec()*1000 >= c.Begin+48*3600*1000 {
			delete(b.Cards, id)
		}
	}
	for id := range p.Viewed {
		if b.Cards[id] == nil {
			delete(p.Viewed, id)
		}
	}
	actor.Set(2054, p.Granted)
	if err = writePrivate(actor, unionCongratulateKey, p); err != nil {
		return nil, nil, err
	}
	if err = writePrivate(world, unionCongratulateKey, b); err != nil {
		return nil, nil, err
	}
	return result, recipients, nil
}

func (e *Engine) UnionCongratulateDaily(r *storage.Role) error {
	p, err := e.unionCongratulatePlayer(r)
	if err != nil {
		return err
	}
	r.Set(2054, p.Granted)
	return writePrivate(r, unionCongratulateKey, p)
}
