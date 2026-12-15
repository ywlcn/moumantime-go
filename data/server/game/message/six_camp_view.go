package message

import (
	"fmt"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strconv"
)

func sixCampVariantView(id int64) bool { _, ok := gameplay.SixCampVariant(id); return ok }
func sixCampKey(v any) (string, bool) {
	key := fmt.Sprint(v)
	n, e := strconv.ParseInt(key, 10, 64)
	return key, e == nil && n >= 0 && strconv.FormatInt(n, 10) == key && n%1000 == 147
}
func sixCampViewRequestRefusal(s *Session, q proto.Request) string {
	if q.Module == "sixCamp" && sixCampVariantView(s.SixCampViewActivity) {
		obj, _ := q.Data.(map[string]any)
		id, _ := Integer(obj["activityId"])
		if id != s.SixCampViewActivity && q.Operation != "enter" && q.Operation != "playerBaseData" {
			return "switch six camp view first"
		}
	}

	if q.Module == "role" && q.Operation == "updateDt" && s.SixCampViewActivity == 815 {
		if values, ok := q.Data.([]any); ok {
			for i := 0; i+1 < len(values); i += 2 {
				if key, is := sixCampKey(values[i]); is {
					n, _ := strconv.ParseInt(key, 10, 64)
					if (s.SixCampPageActivity == 815 && (n%100000 == 12147 || n%100000 == 51147)) || n == 76147 || n == 11147 || n == 81563147 || n == 2147 || n%100000 == 13147 {
						continue
					}
					return "peak display acknowledgement unsupported"
				}
			}
		}
	}
	if q.Module != "sixCamp" {
		return ""
	}
	obj, _ := q.Data.(map[string]any)
	id, _ := Integer(obj["activityId"])
	if id == 815 {
		switch q.Operation {
		case "huntScore", "memberScoreList", "autoSpeedUp", "backAutoSpeedUp", "getSpeedUpRecord", "autoUseItem", "backAutoUseItem", "getUseItemRecord", "getUnionTile", "setCommander", "setStrategicObj", "setPre", "getMemberScoreRank", "worship", "getGuessData", "guessSelect", "getGuessReward", "playerGuessDetail", "getCheerData", "cheer", "getRecordData", "backHome", "setAutoSummon", "setAutoMove", "getSelfReport", "getCityReport", "fight", "getGroupScoreList", "move", "speedUp", "getTileInfo", "getTileDetail", "tileTeamCount", "playerBaseData", "getPeakCampJoinList", "getImperialRecord", "getGroupList", "enter", "ping", "syncPower", "summon", "useCavalryItem":
			return ""
		}
		return "peak operation is not implemented"
	}
	if s.SixCampViewActivity == 815 && q.Operation != "playerBaseData" && q.Operation != "enter" {
		return "switch six camp view before normal operations"
	}
	return ""
}
func sixCampViewRequestCompleted(s *Session, q proto.Request) {
	if q.Module == "user" && (q.Operation == "login" || q.Operation == "logout") {
		s.SixCampPageActivity = 0
		s.SixCampViewActivity = 0
		s.SixCampProjectedKeys = nil
		s.SixCampViewReset = false
		return
	}
	if q.Module != "sixCamp" {
		return
	}
	obj, _ := q.Data.(map[string]any)
	id, _ := Integer(obj["activityId"])
	if q.Operation == "playerBaseData" && (id == 812 || id == 815 || sixCampVariantView(id)) && s.SixCampPageActivity != id {
		s.SixCampPageActivity = id
		s.SixCampViewReset = true
	}
	next := s.SixCampViewActivity
	if (q.Operation == "enter" || q.Operation == "playerBaseData") && sixCampVariantView(id) {
		next = id
	}
	if q.Operation == "enter" && id == 815 {
		next = 815
	}
	if (q.Operation == "enter" || q.Operation == "playerBaseData") && id == 812 {
		next = 812
	}
	if next != s.SixCampViewActivity {
		s.SixCampViewActivity = next
		s.SixCampViewReset = true
	}
}

// The gateway calls this at its single encoding outlet, including heartbeats,
// pre-response pushes and queued broadcasts. Copy frame containers before edits.
// No role lock is held when the returned frame is written to the network.
func (c *Context) ProjectSixCampFrame(s *Session, frame any) (any, error) {
	if p, ok := frame.(proto.Push); ok && p.OpCode >= 10230001 && p.OpCode <= 10230008 {
		view := s.SixCampViewActivity
		if view == 0 {
			view = 812
		}
		source := p.SixCampActivityID
		if source == 0 {
			source = 812
		}
		if view != source {
			return nil, nil
		}
	}
	var changed []any
	switch f := frame.(type) {
	case proto.Response:
		changed = f.Changed
	case map[string]any:
		changed, _ = f["changed"].([]any)
	default:
		return frame, nil
	}
	if s.SixCampViewActivity != 815 && s.SixCampPageActivity != 815 && !sixCampVariantView(s.SixCampViewActivity) && !s.SixCampViewReset {
		return frame, nil
	}
	if len(changed) == 0 && !s.SixCampViewReset {
		return frame, nil
	}
	if !s.Authenticated || (s.CheckAuth != nil && !s.CheckAuth()) {
		return frame, nil
	}
	if len(changed)%2 != 0 {
		return nil, fmt.Errorf("malformed six camp delta")
	}
	role, err := c.Store.LoadOrCreate(s.Account, func() *storage.Role { return c.Initialize(s.Account) })
	if err != nil {
		return nil, err
	}
	if role.ID != s.RoleID {
		return nil, fmt.Errorf("six camp projection owner changed")
	}
	actual, err := role.Snapshot()
	if err != nil {
		return nil, err
	}
	projected := []any{}
	if sixCampVariantView(s.SixCampViewActivity) {
		if c.Engine == nil {
			return nil, fmt.Errorf("variant projection engine unavailable")
		}
		projected, err = c.Engine.SixCampVariantAttributes(role, s.SixCampViewActivity)
		if err != nil {
			return nil, err
		}
	} else if s.SixCampViewActivity == 815 {
		if c.Engine == nil {
			return nil, fmt.Errorf("peak projection engine unavailable")
		}
		projected, err = c.Engine.SixCampPeakAttributes(role)
		if err != nil {
			return nil, err
		}
	} else {
		for i := 0; i < len(actual); i += 2 {
			if _, ok := sixCampKey(actual[i]); ok {
				projected = append(projected, actual[i:i+2]...)
			}
		}
	}
	if s.SixCampPageActivity == 815 {
		if c.Engine == nil {
			return nil, fmt.Errorf("peak intro engine unavailable")
		}
		intro, er := c.Engine.SixCampPeakIntroAttributes(role)
		if er != nil {
			return nil, er
		}
		clean := []any{}
		for i := 0; i < len(projected); i += 2 {
			if fmt.Sprint(projected[i]) != fmt.Sprint(intro[0]) {
				clean = append(clean, projected[i:i+2]...)
			}
		}
		projected = append(clean, intro...)
		placement, er := c.Engine.SixCampPeakPlacementAttributes(role)
		if er != nil {
			return nil, er
		}
		clean = []any{}
		for i := 0; i < len(projected); i += 2 {
			if fmt.Sprint(projected[i]) != fmt.Sprint(placement[0]) {
				clean = append(clean, projected[i:i+2]...)
			}
		}
		projected = append(clean, placement...)
	}
	if s.SixCampViewActivity == 815 || s.SixCampPageActivity == 815 {
		worship, er := c.Engine.SixCampPeakWorshipAttributes(role)
		if er != nil {
			return nil, er
		}
		clean := []any{}
		for i := 0; i < len(projected); i += 2 {
			if fmt.Sprint(projected[i]) != fmt.Sprint(worship[0]) {
				clean = append(clean, projected[i:i+2]...)
			}
		}
		projected = append(clean, worship...)
	}
	keys := map[string]any{}
	for k, v := range s.SixCampProjectedKeys {
		keys[k] = v
	}
	// A full normal snapshot provides all stale normal-view keys on first entry.
	for i := 0; i < len(actual); i += 2 {
		if k, ok := sixCampKey(actual[i]); ok {
			keys[k] = actual[i+1]
		}
	}
	out := make([]any, 0, len(changed)+len(projected)+len(keys)*2)
	for i := 0; i < len(changed); i += 2 {
		if k, ok := sixCampKey(changed[i]); ok {
			keys[k] = changed[i+1]
		} else {
			out = append(out, changed[i:i+2]...)
		}
	}
	present := map[string]bool{}
	for i := 0; i < len(projected); i += 2 {
		present[fmt.Sprint(projected[i])] = true
	}
	for k, v := range keys {
		if !present[k] {
			zero := any(int64(0))
			if _, ok := v.(bool); ok {
				zero = false
			}
			if _, ok := v.(string); ok {
				zero = ""
			}
			out = append(out, k, zero)
		}
	}
	nextKeys := map[string]any{}
	for i := 0; i < len(projected); i += 2 {
		nextKeys[fmt.Sprint(projected[i])] = projected[i+1]
	}
	out = append(out, projected...)
	switch f := frame.(type) {
	case proto.Response:
		f.Changed = out
		frame = f
	case map[string]any:
		copy := make(map[string]any, len(f)+1)
		for k, v := range f {
			copy[k] = v
		}
		copy["changed"] = out
		frame = copy
	}
	s.SixCampProjectedKeys = nextKeys
	s.SixCampViewReset = false
	return frame, nil
}
