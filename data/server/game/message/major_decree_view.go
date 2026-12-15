package message

import (
	"shiguang/pkg/gameconfig"
	"shiguang/proto"
	"sort"
)

func (s *Session) MajorDecreesLoaded(rows []any) {
	if s.MajorView == nil {
		return
	}
	s.MajorView.Decrees = map[int64]bool{}
	for _, raw := range rows {
		if row, ok := raw.(map[string]any); ok {
			s.MajorView.Decrees[gameconfig.Number(row["index"])] = true
		}
	}
	s.MajorView.DecreesReady = true
}
func (s *Session) MajorDecreeDiff(server int64, rows []any) []proto.Push {
	v := s.MajorView
	if v == nil || !v.DecreesReady {
		return nil
	}
	if v.RoleID != s.RoleID || v.Account != s.Account || v.Server != server {
		s.MajorView = nil
		return nil
	}
	current := map[int64]bool{}
	out := []proto.Push{}
	for _, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id := gameconfig.Number(row["index"])
		current[id] = true
		if !v.Decrees[id] {
			// Native free only suppresses the publisher success dialog; ordinary
			// viewers retain the original false flag and still run broadcast hooks.
			out = append(out, proto.Push{Sequence: -3, OpCode: 588802004, Data: map[string]any{"index": id, "tid": row["tid"], "by": row["by"], "at": row["at"], "free": gameconfig.Number(row["by"]) == s.RoleID}})
		}
	}
	expired := []int64{}
	for id := range v.Decrees {
		if !current[id] {
			expired = append(expired, id)
		}
	}
	sort.Slice(expired, func(i, j int) bool { return expired[i] < expired[j] })
	for _, id := range expired {
		out = append(out, proto.Push{Sequence: -3, OpCode: 588802004, Data: map[string]any{"index": id, "expired": true}})
	}
	v.Decrees = current
	return out
}
