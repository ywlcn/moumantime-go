package gameplay

import "shiguang/pkg/storage"

func (e *Engine) AppointEmbassy(r *storage.Role, id, build int64) error {
	s, err := e.embassyInit(r)
	if err != nil {
		return err
	}
	valid := false
	for _, rel := range s.Relations {
		if rel.Seat*1000000+rel.Giant.ID == id {
			valid = true
		}
	}
	if !valid {
		return Deny("envoy relation missing")
	}
	if build != 0 {
		b := e.Config.Get("Build", build)
		if b == nil || b.N("type") != 2 || Get(r, Key(3020, build)) == 0 {
			return Deny("production building locked")
		}
		limit := int64(0)
		for _, row := range e.Config.Tables["EmbassyAppoint"] {
			if row.N("count") <= int64(len(s.Relations)) && row.N("tid") > limit {
				limit = row.N("tid")
			}
		}
		appointed := int64(0)
		for _, rel := range s.Relations {
			key := rel.Seat*1000000 + rel.Giant.ID
			if key != id && Get(r, Key(14022, key)) > 0 {
				appointed++
			}
		}
		if appointed >= limit {
			return Deny("envoy appointment limit")
		}
		seats := int64(0)
		for _, row := range e.Config.Tables["BuildSeat"] {
			if row.N("build") == build && Get(r, Key(11020, row.N("tid"))) > 0 {
				seats++
			}
		}
		used := int64(0)
		for _, g := range e.Config.Tables["Giant"] {
			if Get(r, Key(14022, g.N("tid"))) == build {
				used++
			}
		}
		for _, rel := range s.Relations {
			key := rel.Seat*1000000 + rel.Giant.ID
			if key != id && Get(r, Key(14022, key)) == build {
				used++
			}
		}
		relatives, er := ReadRelatives(r)
		if er != nil {
			return er
		}
		for _, rel := range relatives.Relatives {
			if Get(r, Key(14022, rel.ID)) == build {
				used++
			}
		}
		if used >= seats {
			return Deny("building appointment seats full")
		}
	}
	if err = e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(Key(14022, id), build)
	return nil
}
