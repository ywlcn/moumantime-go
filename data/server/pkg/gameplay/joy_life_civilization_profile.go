package gameplay

import "shiguang/pkg/storage"

func (e *Engine) JoyLifeCivilizationOtherUserInfo(actor, target *storage.Role, activityID int64) (any, error) {
	if activityID != JoyLifeCivilizationActivityID || actor == nil || Get(actor, Key(2004, 5150)) == 0 {
		return nil, Deny("joy life locked")
	}
	if target == nil || target.ID <= 0 || Get(target, Key(2004, 5150)) == 0 {
		return nil, Deny("joy life target unavailable")
	}
	start, end, _ := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= end {
		return nil, Deny("joy life outside active period")
	}
	p, err := readPrivate[*JoyLifeCivilization](target, joyCivilKey(816))
	if err != nil {
		return nil, err
	}
	if p == nil || p.Period != start {
		return nil, Deny("target has not entered current joy life activity")
	}
	if e.joyCivilRow("JoylifeState", 263, p.StateID) == nil {
		return nil, Deny("invalid target state")
	}
	// Old saved participants derive the same migration value as login, without writing on a public read.
	if p.SectID == 0 {
		p.SectID = target.ID%4 + 101
	}
	if p.SectID < 101 || p.SectID > 104 {
		return nil, Deny("invalid target faction")
	}
	prop, power := e.joyCivilProperty(p)
	name, _ := target.Attributes["7001"].(string)
	return map[string]any{"otherUserInfo": map[string]any{
		"userMountInfo": map[string]any{"userId": target.ID, "serverId": Get(target, 1061), "name": name, "sectId": p.SectID, "mountId": p.MountID, "roomId": p.RoomID, "stateId": p.StateID},
		"equipList":     e.joyCivilEquipmentList(p), "attrList": prop["attrList"], "powerVal": power,
	}}, nil
}
