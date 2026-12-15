package message

import (
	"reflect"
	"shiguang/pkg/gameplay"
	"shiguang/proto"
)

// Owned by one connection's serialized gateway loop. No account broadcast.
type MobeiView struct {
	Stage              int
	Account            string
	RoleID             int64
	Day, Server, Union int64
	Known              map[int64]gameplay.MobeiPlayer
}

func (s *Session) MobeiEnter(v gameplay.MobeiSnapshot) {
	s.MobeiView = &MobeiView{Stage: v.Stage, Account: s.Account, RoleID: s.RoleID, Day: v.Day, Server: v.Server, Union: v.Union, Known: map[int64]gameplay.MobeiPlayer{}}
	for _, p := range v.Players {
		key := p.PlayerID
		if v.Stage == 2 {
			key = p.SlotTid
		}
		s.MobeiView.Known[key] = p
	}
}
func (s *Session) MobeiDiff(v gameplay.MobeiSnapshot) []proto.Push {
	old := s.MobeiView
	if old == nil {
		return nil
	}
	if old.Stage != v.Stage || !v.Eligible || old.Account != s.Account || old.RoleID != s.RoleID || old.Day != v.Day || old.Server != v.Server || old.Union != v.Union {
		s.MobeiView = nil
		return nil
	}
	current := map[int64]gameplay.MobeiPlayer{}
	up := []gameplay.MobeiPlayer{}
	del := []int64{}
	for _, p := range v.Players {
		key := p.PlayerID
		if v.Stage == 2 {
			key = p.SlotTid
		}
		current[key] = p
		if q, ok := old.Known[key]; !ok || !reflect.DeepEqual(p, q) {
			up = append(up, p)
		}
	}
	for id := range old.Known {
		if _, ok := current[id]; !ok {
			if v.Stage != 2 {
				del = append(del, id)
			} else {
				p := old.Known[id]
				p.PlayerID = 0
				p.HPCount = 0
				p.CurHP = 0
				up = append(up, p)
			}
		}
	}
	out := []proto.Push{}
	if len(del) > 0 {
		out = append(out, proto.Push{Sequence: -3, OpCode: 50350202, Data: map[string]any{"playerIdList": del}})
	}
	if len(up) > 0 {
		out = append(out, proto.Push{Sequence: -3, OpCode: 50350201, Data: map[string]any{"playerList": up}})
	}
	old.Known = current
	return out
}
