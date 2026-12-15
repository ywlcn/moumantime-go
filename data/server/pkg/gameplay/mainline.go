package gameplay

import (
	"crypto/rand"
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
)

func (e *Engine) Appoint(r *storage.Role, giant, build int64) error {
	if giant >= 1000000 {
		return e.AppointEmbassy(r, giant, build)
	}
	if e.Config.Get("Giant", giant) == nil || Get(r, Key(1022, giant)) == 0 {
		return Deny("giant not owned")
	}
	if build != 0 {
		b := e.Config.Get("Build", build)
		if b == nil || b.N("type") != 2 || Get(r, Key(3020, build)) == 0 {
			return Deny("production building locked")
		}
		var seats, used int64
		for _, seat := range e.Config.Tables["BuildSeat"] {
			if seat.N("build") == build && Get(r, Key(11020, seat.N("tid"))) > 0 {
				seats++
			}
		}
		for raw, value := range r.Attributes {
			key, err := strconv.ParseInt(raw, 10, 64)
			if err == nil && key%100000 == 14022 && key != Key(14022, giant) && gameconfig.Number(value) == build {
				used++
			}
		}
		if used >= seats {
			return Deny("building appointment seats full")
		}
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(Key(14022, giant), build)
	return nil
}

func (e *Engine) ResearchSpeedUp(r *storage.Role, diamond bool) error {
	if Get(r, 3012) == 0 || Get(r, 5012) <= e.Sec() {
		return Deny("no active research")
	}
	if e.Sec() < Get(r, 6012)+e.Config.Constants.N("TECH_ACCELERATE_CD") {
		return Deny("research acceleration cooldown")
	}
	if diamond {
		if err := Spend(r, 101000, e.Config.Constants.N("DIAMOND_ACCELERATE_COST")); err != nil {
			return err
		}
	}
	r.Set(5012, max(e.Sec(), Get(r, 5012)-e.Config.Constants.N("AD_ACCELERATE_TIME")))
	r.Set(6012, e.Sec())
	return nil
}

// The client resolves the hunting minigame and sends no hit log. Local compatibility
// validates the spawned encounter, technology, cooldown and one settlement per spawn.
func (e *Engine) Hunt(r *storage.Role, op string) (any, error) {
	if Get(r, Key(2004, 104)) == 0 {
		return nil, Deny("hunting locked")
	}
	now, animal := e.Sec(), Get(r, 4031)
	switch op {
	case "refresh":
		if animal != 0 || Get(r, 8031) != 0 {
			return map[string]any{}, nil
		}
		fake := e.Config.Get("HuntFake", Get(r, 2031)+1)
		if fake != nil {
			if Get(r, Key(1012, fake.N("tech"))) == 0 || now < Get(r, 3031)+e.Config.Constants.N("HUNT_REFRESH_SEC") {
				return nil, Deny("hunt refresh locked")
			}
			animal = fake.N("animal")
		} else {
			var lib gameconfig.Row
			for _, row := range e.Config.Tables["HuntLib"] {
				if Get(r, Key(1012, row.N("tid"))) > 0 {
					lib = row
				}
			}
			if lib == nil {
				return nil, Deny("hunting technology locked")
			}
			zero, refresh := (now+28800)/86400*86400-28800, int64(0)
			for _, raw := range lib.A("refresh_time") {
				at := zero + gameconfig.Number(raw)
				if at <= now {
					refresh = max(refresh, at)
				}
			}
			if refresh <= Get(r, 3031) {
				return nil, Deny("hunt refresh not due")
			}
			roll, err := rand.Int(rand.Reader, big.NewInt(int64(len(e.Config.Tables["HuntAnimal"]))))
			if err != nil {
				return nil, err
			}
			animal = e.Config.Tables["HuntAnimal"][roll.Int64()].N("tid")
		}
		r.Set(4031, animal)
		r.Set(3031, now)
	case "reset":
		if animal != 0 || Get(r, 8031) == 0 || now < state(r)["hunt:failed_at"]+e.Config.Constants.N("HUNT_FAIL_RESET_SEC") {
			return nil, Deny("hunt reset not due")
		}
		r.Set(4031, Get(r, 8031))
		r.Set(8031, 0)
	case "fightFail", "fightWin":
		if e.Config.Get("HuntAnimal", animal) == nil {
			return nil, Deny("no active animal")
		}
		r.Set(4031, 0)
		if op == "fightFail" {
			r.Set(8031, animal)
			r.Set(9031, Get(r, 9031)+1)
			state(r)["hunt:failed_at"] = now
		} else {
			r.Set(Key(1031, animal), Get(r, Key(1031, animal))+1)
			r.Set(2031, Get(r, 2031)+1)
			// Reward formula is server-only in this release: local food award scales
			// with animal kind; never accept an amount supplied by the client.
			a := NewAward()
			if err := e.Grant(r, a, 100002, animal*50); err != nil {
				return nil, err
			}
			return map[string]any{"award": a}, nil
		}
	default:
		return nil, Deny("unknown hunting operation")
	}
	return map[string]any{}, nil
}

func (e *Engine) OpenBox(r *storage.Role, id, count int64) (*Award, error) {
	row := e.Config.Get("BoxReward", id)
	if row == nil || count < 1 || count > maxRandomConsumableCount {
		return nil, Deny("invalid box request")
	}
	var pool gameconfig.Row
	for _, p := range e.Config.Tables["BoxAgeReward"] {
		if p.N("box") == id && p.N("age") <= Get(r, 1007) && (pool == nil || p.N("age") > pool.N("age")) {
			pool = p
		}
	}
	if pool == nil {
		return nil, Deny("box age locked")
	}
	if err := Spend(r, id, count); err != nil {
		return nil, err
	}
	a := NewAward()
	if row.N("draw_count") < 1 || row.N("draw_count") > 100 {
		return nil, Deny("invalid box draws")
	}
	for i := int64(0); i < count*row.N("draw_count"); i++ {
		if err := e.DrawPack(r, a, pool.N("award"), 0); err != nil {
			return nil, err
		}
	}
	r.Set(1034, Get(r, 1034)+count)
	r.Set(Key(4034, id), Get(r, Key(4034, id))+count)
	r.Set(3034, Get(r, 3034)+row.N("box_score")*count)
	if Get(r, 5034) == 0 {
		r.Set(5034, 1)
	}
	return a, nil
}

func (e *Engine) OpenAllBoxes(r *storage.Role) (*Award, error) {
	a := NewAward()
	for _, row := range e.Config.Tables["BoxReward"] {
		count := min(Get(r, Key(13005, row.N("tid"))), maxRandomConsumableCount)
		if count == 0 {
			continue
		}
		b, err := e.OpenBox(r, row.N("tid"), count)
		if err != nil {
			return nil, err
		}
		a.IDs = append(a.IDs, b.IDs...)
		a.Counts = append(a.Counts, b.Counts...)
	}
	return a, nil
}

func (e *Engine) BoxScoreAward(r *storage.Role, batch bool) (*Award, error) {
	a := NewAward()
	for i := 0; i < 1000; i++ {
		gear := max(1, Get(r, 5034))
		row := e.Config.Get("BoxGears", gear)
		if row == nil || row.N("need_point") <= 0 || Get(r, 3034) < row.N("need_point") {
			break
		}
		if err := e.grantLists(r, a, row.A("reward_item"), row.A("reward_count")); err != nil {
			return nil, err
		}
		r.Set(3034, Get(r, 3034)-row.N("need_point"))
		r.Set(5034, row.N("next"))
		r.Set(2034, Get(r, 2034)+1)
		if !batch || row.N("next") == 0 {
			break
		}
	}
	return a, nil
}

func (e *Engine) grantLists(r *storage.Role, a *Award, ids, counts []any) error {
	if len(ids) != len(counts) {
		return Deny("reward length mismatch")
	}
	for i, id := range ids {
		if err := e.Grant(r, a, gameconfig.Number(id), gameconfig.Number(counts[i])); err != nil {
			return err
		}
	}
	return nil
}
