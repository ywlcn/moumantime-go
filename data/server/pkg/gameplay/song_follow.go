package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) SongFollow(r *storage.Role, pos, pet int64) error {
	if Get(r, Key(2004, 5901)) == 0 || Get(r, 6164) != 0 || Get(r, 54164) != 0 {
		return Deny("song follow locked or travelling")
	}
	row := e.Config.Get("SongFollowPos", pos)
	if row == nil {
		return Deny("unknown song follow position")
	}
	for _, con := range row.A("unlock_con") {
		if err := e.Require(r, con, 0); err != nil {
			return err
		}
	}
	if pet != 0 {
		p := e.Config.Get("Pet", pet)
		if p == nil || Get(r, Key(1071, pet)) == 0 || p.N("quality") < e.Config.Constants.N("SONG_PET_MIN_QUALITY") {
			return Deny("song following pet unavailable")
		}
	}
	// Native reassignment moves an already assigned pet, rather than duplicating it.
	old := Get(r, Key(20164, pos))
	if old != 0 {
		r.Set(Key(72164, old), 0)
	}
	if pet != 0 {
		for _, p := range e.Config.Tables["SongFollowPos"] {
			if Get(r, Key(20164, p.N("tid"))) == pet {
				r.Set(Key(20164, p.N("tid")), 0)
			}
		}
		r.Set(Key(72164, pet), pos)
	}
	r.Set(Key(20164, pos), pet)
	return nil
}

func (e *Engine) songFollowEffects(r *storage.Role, apply func(int64, int64, int64) error) error {
	seen := map[int64]bool{}
	for _, pos := range e.Config.Tables["SongFollowPos"] {
		id := Get(r, Key(20164, pos.N("tid")))
		if id == 0 {
			continue
		}
		pet := e.Config.Get("Pet", id)
		if seen[id] || pet == nil || Get(r, Key(1071, id)) == 0 || pet.N("quality") < e.Config.Constants.N("SONG_PET_MIN_QUALITY") {
			return Deny("invalid song following pet state")
		}
		seen[id] = true
		typ := e.Config.Get("SongFollowType", pos.N("type"))
		var value int64
		props, values := pet.A("pet_follow_prop"), pet.A("pet_follow_prop_value")
		if typ == nil || len(props) != len(values) {
			return Deny("song pet effect configuration unavailable")
		}
		for i, p := range props {
			if gameconfig.Number(p) == pos.N("type") {
				value = gameconfig.Number(values[i])
			}
		}
		if value < 0 || typ.N("value_rate") < 0 {
			return Deny("negative song pet effect")
		}
		v, err := songFloorProduct(value, typ.N("value_rate"), 1000)
		if err != nil {
			return err
		}
		if err = apply(typ.N("effect"), 0, v); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) songFollowDeparture(r *storage.Role, distance int64) error {
	var unit int64
	if err := e.companionEffects(r, func(effect, arg, value int64) error {
		if effect == 6333 && arg == 0 {
			if value < 0 || unit > songSafeMax-value {
				return Deny("song pet experience overflow")
			}
			unit += value
		}
		return nil
	}); err != nil {
		return err
	}
	divisor := e.Config.Constants.N("SONG_PET_TRAVEL_EXP_FIX")
	if divisor <= 0 {
		return Deny("song pet experience divisor unavailable")
	}
	// Compatibility policy: native getPetWilGetExp's route quantity is measured
	// in travelled distance, awarded once per saved journey, never idle time.
	exp, err := songFloorProduct(distance/divisor, unit, 1)
	if err != nil {
		return err
	}
	for _, pos := range e.Config.Tables["SongFollowPos"] {
		id := pos.N("tid")
		state(r)[fmt.Sprintf("song:trip:pet:%d", id)] = Get(r, Key(20164, id))
	}
	state(r)["song:trip:petexp"] = exp
	return nil
}

func (e *Engine) songFollowArrival(r *storage.Role, out *SongArrival) error {
	exp := state(r)["song:trip:petexp"]
	if exp < 0 {
		return Deny("invalid song pet journey experience")
	}
	seen := map[int64]bool{}
	for _, pos := range e.Config.Tables["SongFollowPos"] {
		id := state(r)[fmt.Sprintf("song:trip:pet:%d", pos.N("tid"))]
		if id == 0 {
			continue
		}
		if seen[id] || e.Config.Get("Pet", id) == nil || Get(r, Key(1071, id)) == 0 {
			return Deny("invalid saved song pet")
		}
		seen[id] = true
		if exp > 0 {
			if err := songCounter(r, Key(41071, id), exp); err != nil {
				return err
			}
			out.PetExpList = append(out.PetExpList, map[string]int64{"pet": id, "exp": exp})
		}
	}
	return nil
}
