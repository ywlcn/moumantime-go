package battle

import "shiguang/pkg/gameconfig"

// This whitelist is deliberately narrow: other treasure effects require their
// own trigger/replay semantics before equipment may enable them.
func SupportsTreasureExtra(cfg *gameconfig.Catalog, id int64) bool {
	if id != 50040 {
		return false
	}
	extra, effect := cfg.Get("FightExtraEffect", id), cfg.Get("FightEffect", id)
	v, probability := effect.A("value"), effect.A("probability")
	return extra != nil && extra.B("pre") && extra.N("link_fight_effect") == 0 &&
		effect.N("type") == 6 && effect.N("target") == 1 && len(v) == 3 && at(v, 0) == 103 &&
		at(v, 1) == 300 && at(v, 2) == 60 && len(probability) == 2 && at(probability, 0) == 1000 && at(probability, 1) == 0 && len(effect.A("child_effect_list")) == 0
}
