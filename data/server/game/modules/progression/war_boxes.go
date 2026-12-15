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

func (m *Module) registerWarBoxes(reg *message.Registry, world string) {
	var nonceMu sync.Mutex
	for _, op := range []string{"useBox", "getBox", "getBoxList", "boxRecord"} {
		reg.Register("war", op, func(s *message.Session, q proto.Request) (message.Result, error) {

			fields := []string{}
			if op == "useBox" {
				fields = []string{"tid"}
			} else if op == "getBox" {
				fields = []string{"tidList", "countList"}
			}
			obj, err := egyptRequest(q, fields...)
			bad := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			if err != nil {
				return bad("invalid chest request")
			}
			args := gameconfig.Row{}
			if op == "useBox" {
				n, ok := message.Integer(obj["tid"])
				if !ok || n <= 0 || n > 9007199254740991 {
					return bad("invalid gift id")
				}
				args["tid"] = n
			}
			if op == "getBox" {
				for _, k := range fields {
					nums, er := integers(obj[k])
					if er != nil || len(nums) == 0 || len(nums) > 1000 {
						return bad("invalid chest list")
					}
					v := []any{}
					for _, n := range nums {
						if n <= 0 || n > 1000000 {
							return bad("invalid chest quantity")
						}
						v = append(v, n)
					}
					args[k] = v
				}
			}
			if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
				return bad("chest actor unavailable")
			}
			nonceMu.Lock()
			if !gameplay.SongRankNonceLive(s.WarBoxNonce, m.Context.Engine.Sec()) {
				var b [16]byte
				_, err = rand.Read(b[:])
				if err == nil {
					s.WarBoxNonce = fmt.Sprintf("%016x", m.Context.Engine.Sec()) + hex.EncodeToString(b[:])
					s.WarBoxSequenceFloor = s.WarBoxSequenceMax
				}
			}
			nonce := s.WarBoxNonce
			stale := q.Sequence <= s.WarBoxSequenceFloor
			if q.Sequence > s.WarBoxSequenceMax {
				s.WarBoxSequenceMax = q.Sequence
			}
			nonceMu.Unlock()
			if err != nil {
				return message.Result{}, err
			}
			if stale && (op == "useBox" || op == "getBox") {
				return bad("expired chest request")
			}
			initial := func() *storage.Role {
				return &storage.Role{Account: world, ID: 9000000000611, Attributes: map[string]any{}}
			}
			shared, err := m.Context.Store.LoadOrCreate(world, initial)
			if err != nil {
				return message.Result{}, err
			}
			accounts, err := gameplay.UnionParticipants(shared, s.RoleID, 0, 0)
			if err != nil {
				return message.Result{}, err
			}
			inits := map[string]func() *storage.Role{world: initial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			for _, a := range accounts {
				inits[a] = func() *storage.Role { return m.Context.Initialize(a) }
			}
			var out any
			var sent bool
			roles, err := m.Context.Store.TransactionMany(inits, func(roles map[string]*storage.Role) error {
				actor := roles[s.Account]
				if actor.ID != s.RoleID {
					return gameplay.Deny("war inspection owner mismatch")
				}
				if er := m.Context.Engine.WarWorldClockSync(roles[world], roles); er != nil {
					return er
				}
				need, er := gameplay.UnionParticipants(roles[world], s.RoleID, 0, 0)
				if er != nil {
					return er
				}
				for _, a := range need {
					if roles[a] == nil {
						return gameplay.ErrUnionParticipants
					}
					if er = m.Context.Engine.Sync(roles[a]); er != nil {
						return er
					}
				}
				gift := m.Context.Engine.Config.Get("WarAward", args.N("tid")).N("gift")
				before := gameplay.Get(actor, gameplay.Key(13005, gift))
				out, er = m.Context.Engine.WarBoxes(roles[world], actor, op, args, nonce, q.Sequence)
				sent = op == "useBox" && er == nil && gameplay.Get(actor, gameplay.Key(13005, gift)) < before
				return er
			})
			if err != nil {
				if gameplay.IsRefusal(err) || errors.Is(err, gameplay.ErrUnionParticipants) {
					return bad(err.Error())
				}
				return message.Result{}, err
			}
			if sent {
				records, er := m.Context.Engine.WarBoxes(roles[world], roles[s.Account], "boxRecord", nil, "", 0)
				if er != nil {
					return message.Result{}, er
				}
				for _, raw := range records.([]any) {
					record := raw.(*gameplay.WarBoxRecord)
					if record.PlayerID == s.RoleID {
						for _, acc := range accounts {
							m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 80090115, Data: record})
						}
					}
				}
			}
			dt, err := roles[s.Account].Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			for a := range roles {
				if a != world {
					m.Context.MarkChanged(a)
				}
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}, nil
		})
	}
}
