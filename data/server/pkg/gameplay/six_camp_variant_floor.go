package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) SixCampVariantGainFloorAward(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	id := args.N("activityId")
	profile, ok := SixCampVariant(id)
	start, _, _ := e.activityPeriod()
	if !ok || Get(actor, Key(2004, profile.Module)) == 0 || args.N("floorId") != 10000 || e.Sec() < start+2*3600 || e.Sec() >= start+144*3600 {
		return nil, Deny("variant floor award unavailable")
	}
	world, unions, err := e.sixCampVariantWorld(shared, profile)
	if err != nil {
		return nil, err
	}
	st := world.Players[actor.ID]
	guild := unions.ForRole(actor.ID)
	if st == nil || !st.Entered || st.Period != start || guild == nil || guild.ID != st.Union || st.EntryAt >= start+24*3600 {
		return nil, Deny("actual variant entry required")
	}
	claimed, err := readPrivate[int64](actor, sixCampVariantKey(id, "floor-claimed"))
	if err != nil {
		return nil, err
	}
	if claimed == start {
		return nil, Deny("variant floor award claimed")
	}
	award := NewAward()
	if err = e.grantActivitySlots(actor, award, sixCampCatalogSlots(sixCampCatalog.VariantEntryRewards), nil, 1); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, sixCampVariantKey(id, "floor-claimed"), start); err != nil {
		return nil, err
	}
	return map[string]any{"awardData": award}, nil
}
