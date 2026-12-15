package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) majorRolesByID(ids []int64) (map[int64]*storage.Role, error) {
	out := map[int64]*storage.Role{}
	for i := 0; i < len(ids); i += 100 {
		part, err := m.Context.Store.RolesByID(ids[i:min(i+100, len(ids))])
		if err != nil {
			return nil, err
		}
		for id, r := range part {
			out[id] = r
		}
	}
	return out, nil
}
func (m *Module) registerMajorRelationsWorld(reg *message.Registry, namespace string) {
	oldProject := reg.ProjectFrame
	reg.ProjectFrame = func(s *message.Session, frame any) (any, error) {
		if oldProject != nil {
			var err error
			frame, err = oldProject(s, frame)
			if err != nil || frame == nil {
				return frame, err
			}
		}
		return message.ProjectMajorFrame(s, frame), nil
	}
	for _, op := range []string{"applyBeSlave", "approvalBeSlave", "releaseSlave", "onlySameUnion"} {
		reg.Register("majorPowers", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			obj := map[string]any{}
			if q.Data != nil {
				var err error
				obj, err = message.Object(q.Data)
				if err != nil {
					return refuse("invalid major relation arguments")
				}
			}
			var other int64
			var agree bool
			var content string
			var ok bool
			switch op {
			case "applyBeSlave":
				other, ok = message.Integer(obj["master"])
				if !ok || other <= 0 || len(obj) != 2 {
					return refuse("invalid master")
				}
				content, ok = obj["content"].(string)
				if !ok {
					return refuse("invalid application content")
				}
			case "approvalBeSlave":
				other, ok = message.Integer(obj["slave"])
				if !ok || other < 0 || len(obj) != 2 {
					return refuse("invalid applicant")
				}
				agree, ok = obj["agree"].(bool)
				if !ok || other == 0 && agree {
					return refuse("invalid application approval")
				}
			case "releaseSlave":
				v, exists := obj["slave"]
				if !exists || len(obj) != 1 {
					return refuse("invalid follower release")
				}
				if v != nil {
					other, ok = message.Integer(v)
					if !ok || other <= 0 {
						return refuse("invalid follower")
					}
				}
			case "onlySameUnion":
				if len(obj) != 0 {
					return refuse("unexpected only-union arguments")
				}
			}
			for attempt := 0; attempt < 3; attempt++ {
				actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
				if err != nil {
					return message.Result{}, err
				}
				server := gameplay.Get(actor, 1061)
				worldAccount := namespace
				if worldAccount == "" {
					worldAccount = gameplay.MajorBoardAccount(server)
				}
				unionKey := unionAccount
				if namespace != "" {
					unionKey = namespace + "/unions"
				}
				initW := func() *storage.Role {
					return &storage.Role{ID: 9000000000588, Account: worldAccount, Attributes: map[string]any{}}
				}
				initU := func() *storage.Role {
					return &storage.Role{ID: 9000000000611, Account: unionKey, Attributes: map[string]any{}}
				}
				w, err := m.Context.Store.LoadOrCreate(worldAccount, initW)
				if err != nil {
					return message.Result{}, err
				}
				ids, err := gameplay.MajorRequiredIDs(w, server, s.RoleID, other)
				if err != nil {
					return message.Result{}, err
				}
				actual, err := m.majorRolesByID(ids)
				if err != nil {
					return message.Result{}, err
				}
				inits := map[string]func() *storage.Role{worldAccount: initW, unionKey: initU, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
				for _, r := range actual {
					a := r.Account
					if _, exists := inits[a]; !exists {
						inits[a] = func() *storage.Role { return &storage.Role{Account: a, Attributes: map[string]any{}} }
					}
				}
				if len(inits) > 128 {
					return refuse("major relation atomic participant capacity exceeded")
				}
				var data any
				var dt []any
				var projection map[string]any
				_, err = m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
					a := rs[s.Account]
					if a.ID != s.RoleID || a.Account != s.Account || gameplay.Get(a, 1061) != server {
						return gameplay.Deny("major relation actor changed")
					}
					needed, err := gameplay.MajorRequiredIDs(rs[worldAccount], server, a.ID, other)
					if err != nil {
						return err
					}
					hinted := map[int64]bool{}
					for _, id := range ids {
						hinted[id] = true
					}
					roles := map[int64]*storage.Role{a.ID: a}
					for _, id := range needed {
						if !hinted[id] {
							return gameplay.ErrUnionParticipants
						}
						if id == a.ID {
							continue
						}
						prev := actual[id]
						if prev == nil {
							return gameplay.Deny("major relation identity unavailable")
						}
						r := rs[prev.Account]
						if r == nil || r.ID != id || r.Account != prev.Account {
							return gameplay.ErrUnionParticipants
						}
						roles[id] = r
					}
					data, err = m.Context.Engine.MajorPowersRelation(rs[worldAccount], rs[unionKey], a, roles, op, other, agree, content)
					if err != nil {
						return err
					}
					projection, err = gameplay.MajorRelationProjection(rs[worldAccount], a)
					if err != nil {
						return err
					}
					dt, err = a.Snapshot()
					return err
				})
				if errors.Is(err, gameplay.ErrUnionParticipants) {
					continue
				}
				if gameplay.IsRefusal(err) {
					return refuse(err.Error())
				}
				if err != nil {
					return message.Result{}, err
				}
				for _, r := range actual {
					m.Context.MarkChanged(r.Account)
				}
				m.Context.MarkChanged(s.Account)
				pushes := s.MajorRelationDiff(server, projection)
				if op == "approvalBeSlave" {
					filtered := []proto.Push{}
					for _, p := range pushes {
						if p.OpCode != 588802001 {
							filtered = append(filtered, p)
						}
					}
					pushes = filtered
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}, BeforeResponse: pushes}, nil
			}
			return refuse("major relations changed; retry")
		})
	}
}
