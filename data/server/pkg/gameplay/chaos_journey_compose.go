package gameplay

import "shiguang/pkg/storage"

const chaosComposeKey = "chaos-journey:compose:v1"

type chaosComposeState struct{ Period, Draws int64 }

// Six fragments buy a configured prize; each period ends in a rare reward.
// The draw counter remains durable so changing display never resets pity.
func (e *Engine) ChaosJourneyCompose(r *storage.Role, activity int64) (any, error) {
	if activity != ChaosJourneyActivityID || Get(r, Key(2004, 8022)) == 0 {
		return nil, Deny("chaos journey locked")
	}
	state, err := readPrivate[*chaosComposeState](r, chaosComposeKey)
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	if state == nil || state.Period != period {
		state = &chaosComposeState{Period: period}
	}
	for id := int64(176075); id <= 176080; id++ {
		if Get(r, Key(13005, id)) < 1 {
			return nil, Deny("six distinct chaos fragments required")
		}
	}
	for id := int64(176075); id <= 176080; id++ {
		if err = Spend(r, id, 1); err != nil {
			return nil, err
		}
	}
	state.Draws++
	config := specialActivities.ChaosCompose
	if config.Period <= 0 || len(config.Normal) == 0 || len(config.Rare) == 0 {
		return nil, Deny("chaos treasure configuration unavailable")
	}
	big := state.Draws%config.Period == 0
	quality := int64(4)
	prizes := config.Normal
	if big {
		quality, prizes = 6, config.Rare
	}
	prize := prizes[((state.Draws-1)/config.Period)%int64(len(prizes))]
	award := NewAward()
	if err = e.Grant(r, award, prize.Item, prize.Count); err != nil {
		return nil, err
	}
	if err = writePrivate(r, chaosComposeKey, state); err != nil {
		return nil, err
	}
	r.Set(3326, state.Draws%config.Period)
	r.Set(15326, state.Draws)
	return map[string]any{"quality": quality, "bigReward": big, "awardData": award}, nil
}
