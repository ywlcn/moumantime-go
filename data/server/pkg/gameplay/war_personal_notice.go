package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

type WarPersonalFinishPush struct {
	Account                string
	Slot, Created, Started int64
}

func (p *WarPersonalFinishPush) SharedAccount() string { return p.Account }
func (p *WarPersonalFinishPush) Refresh(r *storage.Role) (int, any, error) {
	state, err := readPrivate[WarPersonalState](r, "war:personal")
	if err != nil {
		return 0, nil, err
	}
	slot := state.Slots[p.Slot]
	if slot == nil || !slot.Finish || slot.Created != p.Created || slot.Start != p.Started {
		return 0, nil, nil
	}
	if slot.Battle != nil {
		team := func(role int64, v WarRecordTeam) map[string]any {
			return map[string]any{"roleId": role, "power": v.Power, "lossInfo": map[string]any{"soldierTid": v.Tid, "total": v.Total, "injury": v.Hurt, "die": v.Die, "left": v.Left}}
		}
		winner := int64(0)
		if slot.Battle.Win {
			winner = r.ID
		}
		return 80090108, map[string]any{"tid": slot.Event, "type": int64(202), "myTeam": team(r.ID, slot.Battle.Own), "enemyTeam": team(0, slot.Battle.Enemy), "winRoleId": winner, "defenders": int64(0), "unionId": Get(r, 1052), "cityTid": slot.City, "posTid": slot.Pos, "masterId": int64(0), "award": nil}, nil
	}
	return 800900552, slot, nil
}
func (e *Engine) WarPersonalFinishNotices(r *storage.Role) ([]*WarPersonalFinishPush, error) {
	state, err := readPrivate[WarPersonalState](r, "war:personal")
	if err != nil {
		return nil, err
	}
	out := []*WarPersonalFinishPush{}
	for _, slot := range state.Slots {
		row := e.Config.Get("GrabPersonalEvent", slot.Event)
		if row == nil || !slot.Finish || slot.Notified || (row.N("type") != 201 && row.N("type") != 203 && row.N("type") != 202) {
			continue
		}
		slot.Notified = true
		{
			out = append(out, &WarPersonalFinishPush{Account: r.Account, Slot: slot.ID, Created: slot.Created, Started: slot.Start})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slot < out[j].Slot })
	return out, writePrivate(r, "war:personal", state)
}
