package gameplay

import (
	"shiguang/pkg/storage"
)

// PowerGuideType 3 is a tab container, not a claimable award.
func (e *Engine) ClaimPowerGuide(r *storage.Role, id int64) (*Award, error) {
	row := e.Config.Get("PowerGuideType", id)
	if row == nil || len(row.A("awards")) == 0 {
		return nil, Deny("unknown power guide award")
	}
	for _, con := range row.A("show_con") {
		if err := e.Require(r, con, 0); err != nil {
			return nil, err
		}
	}
	a := NewAward()
	if Get(r, Key(1133, id)) != 0 {
		return a, nil
	}
	if err := e.GrantPairs(r, a, row.A("awards")); err != nil {
		return nil, err
	}
	r.Set(Key(1133, id), 1)
	return a, nil
}
