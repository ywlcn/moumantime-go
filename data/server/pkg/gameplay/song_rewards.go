package gameplay

import "shiguang/pkg/storage"

func (e *Engine) SongRewardDaily(r *storage.Role) {
	if Get(r, Key(2004, 5901)) == 0 {
		return
	}
	day := (e.Sec() + 28800) / 86400
	old, ok := state(r)["song:ad:day"]
	if !ok {
		state(r)["song:ad:day"] = day
		return
	}
	if day > old {
		state(r)["song:ad:day"] = day
		r.Set(22164, 0)
	}
}

// The existing compatibility server makes advertisement completion optional
// telemetry. Keep that established contract; only the configured daily reward
// quota grants the actual item, never invent an SDK verification receipt.
func (e *Engine) SongAdAward(r *storage.Role) (*Award, error) {
	if Get(r, Key(2004, 5901)) == 0 || Get(r, Key(2004, 5904)) == 0 {
		return nil, Deny("song ad award locked")
	}
	copyRole := *r
	detachRoleCache(&copyRole)
	copyRole.Attributes = map[string]any{}
	for k, v := range r.Attributes {
		copyRole.Attributes[k] = v
	}
	copyRole.State = map[string]int64{}
	for k, v := range r.State {
		copyRole.State[k] = v
	}
	e.SongRewardDaily(&copyRole)
	limit := e.Config.Constants.N("SONG_DYNASTY_AD_COUNT")
	count := Get(&copyRole, 22164)
	if limit <= 0 || count < 0 || count >= limit {
		return nil, Deny("song daily ad limit")
	}
	award := NewAward()
	if err := e.grantLists(&copyRole, award, e.Config.Constants.A("SONG_DYNASTY_AD_AWARD"), e.Config.Constants.A("SONG_DYNASTY_AD_AWARD_COUNT")); err != nil {
		return nil, err
	}
	if len(award.IDs) == 0 {
		return nil, Deny("song ad reward unavailable")
	}
	copyRole.Set(22164, count+1)
	*r = copyRole
	return award, nil
}
