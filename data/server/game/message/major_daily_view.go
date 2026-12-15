package message

import "shiguang/proto"

func (s *Session) MajorDailyLoaded(key string) {
	if s.MajorView != nil {
		s.MajorView.DailyKey = key
		s.MajorView.DailyReady = true
	}
}
func (s *Session) MajorDailyDiff(server int64, key string, p map[string]any) []proto.Push {
	v := s.MajorView
	if v == nil || !v.DailyReady || v.Account != s.Account || v.RoleID != s.RoleID || v.Server != server {
		return nil
	}
	if key == v.DailyKey {
		return nil
	}
	v.DailyKey = key
	if key == "" {
		return nil
	}
	return []proto.Push{{Sequence: -3, OpCode: 58882007, Data: map[string]any{"lastClaimNum": p["lastClaimNum"], "lastParams": p["lastParams"], "lastMasterId": p["lastMasterId"]}}}
}
