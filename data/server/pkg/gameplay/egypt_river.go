package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const egyptRiverKey = "egypt:river:pending"

type egyptRiverGift struct{ Item, Count, At int64 }

func (e *Engine) requireEgyptRiver(r *storage.Role) error {
	if err := e.requireEgypt(r); err != nil {
		return err
	}
	if Get(r, Key(2004, 2054)) == 0 {
		return Deny("Egypt river gift locked")
	}
	return nil
}

// The original consumer exposes only a pending item and a 20-second interval;
// no reward pool survived. Local rule: uniformly choose an actually producing
// Egypt resource and capture sixty seconds of its current production.
func (e *Engine) RefreshEgyptRiverGift(r *storage.Role) error {
	if err := e.requireEgyptRiver(r); err != nil {
		return err
	}
	cd := e.Config.Constants.N("EGYPT_RIVER_REFRESH_CD_TIME")
	if cd <= 0 {
		return Deny("Egypt river interval unavailable")
	}
	if Get(r, 44113) > 0 && e.Sec() < Get(r, 44113)+cd {
		return nil
	}
	rows := []gameconfig.Row{}
	amounts := []int64{}
	for _, row := range e.Config.Tables["EgyptBuild"] {
		id := row.N("tid")
		if row.N("type") != 102 || Get(r, Key(20113, id)) == 0 {
			continue
		}
		props, err := e.EgyptProps(r, id)
		if err != nil {
			return err
		}
		amount := math.Ceil(props[415] * 60)
		if amount <= 0 {
			continue
		}
		if amount > 9e15 {
			return Deny("Egypt river reward overflow")
		}
		rows = append(rows, row)
		amounts = append(amounts, int64(amount))
	}
	if len(rows) == 0 {
		return Deny("Egypt river needs a producing workshop")
	}
	pick, err := egyptRandom(int64(len(rows)))
	if err != nil {
		return err
	}
	gift := egyptRiverGift{Item: rows[pick].N("res_tid"), Count: amounts[pick], At: e.Sec()}
	if err = writePrivate(r, egyptRiverKey, gift); err != nil {
		return err
	}
	r.Set(44113, gift.At)
	r.Set(45113, gift.Item)
	return nil
}

func (e *Engine) ClaimEgyptRiverGift(r *storage.Role) (*Award, error) {
	if err := e.requireEgyptRiver(r); err != nil {
		return nil, err
	}
	a := NewAward()
	if Get(r, 45113) == 0 {
		return a, nil
	}
	gift, err := readPrivate[*egyptRiverGift](r, egyptRiverKey)
	if err != nil {
		return nil, err
	}
	if gift == nil || gift.Item != Get(r, 45113) || gift.At != Get(r, 44113) || gift.Count <= 0 {
		return nil, Deny("Egypt river pending state invalid")
	}
	if e.Sec() >= gift.At+e.Config.Constants.N("EGYPT_RIVER_REFRESH_CD_TIME") {
		return nil, Deny("Egypt river gift expired")
	}
	if err = e.Grant(r, a, gift.Item, gift.Count); err != nil {
		return nil, err
	}
	r.Set(45113, 0)
	delete(r.Data, egyptRiverKey)
	return a, nil
}
