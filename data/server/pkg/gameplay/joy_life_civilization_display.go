package gameplay

import (
	"shiguang/pkg/storage"
	"strconv"
)

func (e *Engine) joyCivilDisplayUserData(r *storage.Role, period int64) (any, error) {
	if !e.JoyLifePublished(r) {
		return nil, Deny("civilization locked")
	}
	p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(816))
	if err != nil {
		return nil, err
	}
	if p == nil || p.Period != period || p.ActivityID != 816 || p.Kind != 263 || e.joyCivilRow("JoylifeState", 263, p.StateID) == nil {
		return nil, Deny("no current civilization participation")
	}
	if err = writePrivate(r, "joy-life:civilization:selected", int64(816)); err != nil {
		return nil, err
	}
	r.Set(16180, 816)
	for key := range r.Attributes {
		n, er := strconv.ParseInt(key, 10, 64)
		if er == nil && n%100000 == 26180 {
			r.Set(n, p.Buildings[n/100000])
		}
	}
	for build, unlocked := range p.Buildings {
		r.Set(Key(26180, build), unlocked)
	}
	return e.JoyLifeCivilizationUserSnapshot(r)
}
