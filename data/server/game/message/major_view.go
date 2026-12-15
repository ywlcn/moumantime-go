package message

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/proto"
	"sort"
)

// Connection-owned baseline; load replaces it before further log deltas.
type MajorView struct {
	Account                  string
	RoleID, Server, Sequence int64
	DailyReady               bool
	DailyKey                 string
	RelationReady            bool
	Slaves                   map[int64]bool
	Applications             string
	DecreesReady             bool
	Decrees                  map[int64]bool
}

func majorRelationView(p map[string]any) (map[int64]bool, string) {
	ids := map[int64]bool{}
	if rows, ok := p["slaves"].([]any); ok {
		for _, row := range rows {
			if m, ok := row.(map[string]any); ok {
				ids[gameconfig.Number(m["slaveId"])] = true
			}
		}
	}
	b, _ := json.Marshal(p["applyBeSlave"])
	return ids, string(b)
}
func (s *Session) MajorRelationsLoaded(p map[string]any) {
	if s.MajorView == nil {
		return
	}
	s.MajorView.Slaves, s.MajorView.Applications = majorRelationView(p)
	s.MajorView.RelationReady = true
}
func (s *Session) MajorRelationDiff(server int64, p map[string]any) []proto.Push {
	v := s.MajorView
	if v == nil || !v.RelationReady {
		return nil
	}
	if v.Account != s.Account || v.RoleID != s.RoleID || v.Server != server {
		s.MajorView = nil
		return nil
	}
	ids, apps := majorRelationView(p)
	out := []proto.Push{}
	oldIDs, newIDs := []int64{}, []int64{}
	for id := range v.Slaves {
		oldIDs = append(oldIDs, id)
	}
	for id := range ids {
		newIDs = append(newIDs, id)
	}
	sort.Slice(oldIDs, func(i, j int) bool { return oldIDs[i] < oldIDs[j] })
	sort.Slice(newIDs, func(i, j int) bool { return newIDs[i] < newIDs[j] })
	for _, id := range oldIDs {
		if !ids[id] {
			out = append(out, proto.Push{Sequence: -3, OpCode: 588802002, Data: map[string]any{"add": false, "slave": id}})
		}
	}
	for _, id := range newIDs {
		if !v.Slaves[id] {
			out = append(out, proto.Push{Sequence: -3, OpCode: 588802002, Data: map[string]any{"add": true, "slave": id}})
		}
	}
	if apps != v.Applications {
		out = append(out, proto.Push{Sequence: -3, OpCode: 588802001, Data: map[string]any{}})
	}
	v.Slaves, v.Applications = ids, apps
	return out
}

// Native 588802002 increments/decrements slave_count itself. Before a pending
// relationship delta, project the connection's previous count; the delta then
// reaches the committed count exactly once. Server state is never modified.
func ProjectMajorFrame(s *Session, frame any) any {
	v := s.MajorView
	if v == nil || !v.RelationReady || v.Account != s.Account || v.RoleID != s.RoleID {
		return frame
	}
	project := func(dt []any) []any {
		out := append([]any{}, dt...)
		for i := 0; i+1 < len(out); i += 2 {
			if gameconfig.Number(out[i]) == 9158 {
				out[i+1] = int64(len(v.Slaves))
			}
		}
		return out
	}
	switch f := frame.(type) {
	case proto.Response:
		f.Changed = project(f.Changed)
		return f
	case map[string]any:
		if dt, ok := f["changed"].([]any); ok {
			out := map[string]any{}
			for k, v := range f {
				out[k] = v
			}
			out["changed"] = project(dt)
			return out
		}
	}
	return frame
}

func (s *Session) MajorLoaded(server int64, logs []any) {
	s.MajorView = &MajorView{Account: s.Account, RoleID: s.RoleID, Server: server}
	for _, v := range logs {
		if m, ok := v.(map[string]any); ok {
			s.MajorView.Sequence = max(s.MajorView.Sequence, gameconfig.Number(m["eventId"]))
		}
	}
}
func (s *Session) MajorDiff(server int64, logs []any) []proto.Push {
	v := s.MajorView
	if v == nil {
		return nil
	}
	if v.Account != s.Account || v.RoleID != s.RoleID || v.Server != server {
		s.MajorView = nil
		return nil
	}
	out := []proto.Push{}
	for _, raw := range logs {
		log, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id := gameconfig.Number(log["eventId"])
		if id > v.Sequence {
			out = append(out, proto.Push{Sequence: -3, OpCode: 588802003, Data: map[string]any{"log": log}})
			v.Sequence = id
		}
	}
	return out
}
