package gameplay

import "shiguang/pkg/storage"

// Refresh at the gateway's single output path so an older queued map snapshot
// cannot overwrite a later concurrent occupation.
type SixCampVariantPush struct {
	Engine           *Engine
	World            string
	Activity, Viewer int64
	OpCode           int
}

func (p *SixCampVariantPush) SharedAccount() string { return p.World }
func (p *SixCampVariantPush) Refresh(shared *storage.Role) (int, any, error) {
	profile, ok := SixCampVariant(p.Activity)
	if !ok {
		return 0, nil, nil
	}
	v, err := readPrivate[*SixCampVariantWorld](shared, sixCampVariantKey(p.Activity, "world"))
	if err != nil || v == nil {
		return 0, nil, err
	}
	start, _, _ := p.Engine.activityPeriod()
	if v.Period != start {
		return 0, nil, nil
	}
	st := v.Players[p.Viewer]
	if st == nil || !st.Entered {
		return 0, nil, nil
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return 0, nil, err
	}
	guild := u.ForRole(p.Viewer)
	if guild == nil || guild.ID != st.Union {
		return 0, nil, nil
	}
	g := v.Groups[st.Group]
	if g == nil {
		return 0, nil, nil
	}
	entry := p.Engine.sixCampVariantEntry(v, g, profile, st, u, &storage.Role{ID: p.Viewer}).(map[string]any)
	switch p.OpCode {
	case 10230001:
		rows := []any{}
		for _, raw := range entry["tileInfoList"].([]any) {
			r := raw.(map[string]any)
			rows = append(rows, map[string]any{"tileTid": r["tileTid"], "newCamp": r["camp"]})
		}
		return p.OpCode, map[string]any{"changeTileList": rows, "backHome": entry["backHome"]}, nil
	case 10230002:
		return p.OpCode, map[string]any{"changeSoldierList": entry["myTeamList"]}, nil
	case 10230008:
		if profile.Map == 4 {
			return p.OpCode, entry["flyGeneralInfoList"], nil
		}
	}
	return 0, nil, nil
}
