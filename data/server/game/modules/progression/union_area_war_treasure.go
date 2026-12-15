package progression

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
)

func (m *Module) registerUnionAreaWarTreasure(reg *message.Registry, world string) {
	var nonceMu sync.Mutex
	for _, op := range []string{"treasureInfo", "optionalInfo", "optional", "draw"} {
		reg.Register("unionareawar", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			keys := []string{"activityId"}
			if op == "draw" {
				keys = append(keys, "idx", "level")
			}
			if op == "optional" {
				keys = append(keys, "round", "index")
			}
			obj, err := egyptRequest(q, keys...)
			args := gameconfig.Row{}
			if err == nil {
				for _, key := range keys {
					n, ok := message.Integer(obj[key])
					if !ok || n < 0 {
						err = gameplay.Deny("invalid territory number")
						break
					}
					args[key] = n
				}
			}
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid territory request")}, nil
			}
			nonceMu.Lock()
			if !gameplay.SeaTreasureNonceLive(s.TerritoryTreasureNonce, m.Context.Engine.Sec()) {
				var b [16]byte
				_, err = rand.Read(b[:])
				if err == nil {
					s.TerritoryTreasureNonce = fmt.Sprintf("%016x", m.Context.Engine.Sec()) + hex.EncodeToString(b[:])
					s.TerritoryTreasureFloor = s.TerritoryTreasureMax
				}
			}
			nonce := s.TerritoryTreasureNonce
			stale := (op == "draw" || op == "optional") && q.Sequence <= s.TerritoryTreasureFloor
			s.TerritoryTreasureMax = max(s.TerritoryTreasureMax, q.Sequence)
			nonceMu.Unlock()
			if err != nil {
				return message.Result{}, err
			}
			if stale {
				return message.Result{Response: proto.Refuse(q.Sequence, "expired territory treasure request")}, nil
			}
			maker := func() *storage.Role {
				return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
			}
			for attempt := 0; attempt < 3; attempt++ {
				shared, err := m.Context.Store.LoadOrCreate(world, maker)
				if err != nil {
					return message.Result{}, err
				}
				actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
				if err != nil {
					return message.Result{}, err
				}
				accounts, err := gameplay.UnionAreaWarDamageAccounts(shared, gameplay.Get(actor, 1061))
				if err != nil {
					return message.Result{}, err
				}
				makers := map[string]func() *storage.Role{world: maker, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
				for _, a := range accounts {
					makers[a] = func() *storage.Role { return m.Context.Initialize(a) }
				}
				var out any
				committed, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					if rs[s.Account].ID != s.RoleID {
						return gameplay.Deny("territory owner mismatch")
					}
					var er error
					out, er = m.Context.Engine.UnionAreaWarTreasure(rs[world], rs[s.Account], rs, op, nonce, q.Sequence, args)
					return er
				})
				if errors.Is(err, gameplay.ErrUnionParticipants) {
					continue
				}
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				if err != nil {
					return message.Result{}, err
				}
				dt, err := committed[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}, nil
			}
			return message.Result{Response: proto.Refuse(q.Sequence, "territory participants changed; retry request")}, nil
		})
	}
}
