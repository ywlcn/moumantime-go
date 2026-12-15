package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Original effect 23 is RandStone. These prayer rewards are unopened rune
// bags, unrelated to Egypt's timed tribute-producing StoneConfig buildings.
func (e *Engine) UseRuneStoneBag(r *storage.Role, id, count int64, targets, counts []int64) (*Award, error) {
	item := e.Config.Get("Item", id)
	params := item.A("effect_param")
	known := (id >= 122121 && id <= 122124 && item.N("type") == 38) || (id >= 122131 && id <= 122134 && item.N("type") == 43)
	if !known || item.N("effect") != 23 || len(params) != 1 || count < 1 || count > item.N("batch_use_limit") || len(targets) > 0 || len(counts) > 0 {
		return nil, Deny("invalid random rune bag")
	}
	pieces := gameconfig.Number(params[0])
	if pieces < 1 || pieces > 4 {
		return nil, Deny("unsupported rune bag piece count")
	}
	d, err := e.RuneSnapshot(r)
	if err != nil {
		return nil, err
	}
	if int64(len(d.Stones))+count > e.Config.Constants.N("RUNE_STONE_BAG_LIMIT") {
		return nil, Deny("rune inventory full")
	}
	if err = Spend(r, id, count); err != nil {
		return nil, err
	}
	a := NewAward()
	for n := int64(0); n < count; n++ {
		tid, err := e.runeShapeForCount(int(pieces))
		if err != nil {
			return nil, err
		}
		if err = e.GrantRuneStone(r, a, tid, 1); err != nil {
			return nil, err
		}
	}
	return a, nil
}
