package gameplay

import "shiguang/pkg/storage"

// JoyLifeCivilizationUserSnapshot reads existing state without advancing practice, energy, or participation.
func (e *Engine) JoyLifeCivilizationUserSnapshot(r *storage.Role) (any, error) {
	period, _, _ := e.activityPeriod()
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
	energy, er := readPrivate[*JoyLifeEnergy](r, joyCivilEnergyKey(816))
	if er != nil {
		return nil, er
	}
	if energy == nil || energy.Period != period {
		energy = &JoyLifeEnergy{}
	}
	u := e.joyCivilChange(p)
	u["lastEnergyRecTime"] = energy.Anchor * 1000
	u["luckPoint"] = energy.Luck
	u["stateId"] = p.StateID
	u["lastBreakFailTime"] = int64(0)
	u["missionInfoList"] = joyLifeMissionList(&JoyLifePractice{PVE: &JoyLifePVE{Missions: p.Missions}})
	u["equipmentList"] = e.joyCivilEquipmentList(p)
	u["item"] = []any{}
	if p.Kind == 263 {
		adventure, er := readPrivate[*joyCivilAdventure](r, joyCivilAdventureKey(816))
		if er != nil {
			return nil, er
		}
		if adventure != nil && adventure.Period == period {
			u["item"] = joyLifeItems(&JoyLifePVE{Items: adventure.Items})
		}
	}
	u["behaviorDataList"] = []any{}
	u["property"], _ = e.joyCivilProperty(p)
	for _, k := range []string{"activityScore"} {
		u[k] = int64(0)
	}
	u["lockUnionId"] = Get(r, 1052)
	u["sectId"] = p.SectID
	u["mountId"] = p.MountID
	u["roomId"] = p.RoomID
	f := joyCivilForge(p)
	u["tripodLv"] = f.Level
	u["tripodExp"] = f.Exp
	u["score"] = f.Score
	u["drawTimes"] = f.Draws
	u["tripodEquipment"] = map[string]any{"equipmentId": int64(0)}
	if f.Pending != nil {
		u["tripodEquipment"] = f.Pending
	}
	return map[string]any{"userData": u}, nil
}
