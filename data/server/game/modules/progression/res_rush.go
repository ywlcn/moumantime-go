package progression

import (
	"bytes"
	"encoding/json"
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

var errRushSampleUnchanged = errors.New("res rush sample unchanged")
var errRushSampleSkipped = errors.New("res rush sample throttled")
var errRushReadOnly = errors.New("res rush read only")

// Prefer the live in-memory role. Otherwise open a Transaction and abort so a
// JSON store never rewrites the file and MySQL never commits. Heartbeat used to
// always pay BEGIN/SELECT/ROLLBACK twice per ping; LoadLive skips that when the
// role is already warm from Mutate/sample.
func (m *Module) resRushRead(account string, init func() *storage.Role) (*storage.Role, error) {
	if role, ok := m.Context.Store.LoadLive(account); ok {
		return role, nil
	}
	var role *storage.Role
	_, err := m.Context.Store.Transaction(account, init, func(r *storage.Role) error {
		role = r
		return errRushReadOnly
	})
	if errors.Is(err, errRushReadOnly) {
		return role, nil
	}
	return nil, err
}

func (m *Module) resRushSample(s *message.Session, namespace string, force bool) (string, error) {
	actor, err := m.resRushRead(s.Account, func() *storage.Role { return &storage.Role{Account: s.Account, Attributes: map[string]any{}} })
	if err != nil {
		return "", err
	}
	server := gameplay.Get(actor, 1061)
	if !s.Authenticated || actor.ID != s.RoleID || actor.Account != s.Account || server <= 0 || gameplay.Get(actor, gameplay.Key(2004, 5007)) == 0 {
		return "", gameplay.Deny("res rush role or module unavailable")
	}
	account := namespace
	if account == "" {
		account = gameplay.ResRushWorldAccount(server)
	}
	initWorld := func() *storage.Role {
		return &storage.Role{Account: account, ID: 9000000000129, Attributes: map[string]any{}}
	}
	world, err := m.resRushRead(account, initWorld)
	if err != nil {
		return "", err
	}
	w, err := gameplay.ReadResRush(world)
	if err != nil {
		return "", err
	}
	if !force && w != nil && w.Server == server && w.Identities[actor.ID] == actor.Account && w.Sampled <= m.Context.Engine.Sec() && m.Context.Engine.Sec()-w.Sampled < 5 {
		return account, nil
	}
	snapshots, err := m.Context.Store.RankingFactParticipants(server, 0, []string{"res-rush:eligible"})
	if err != nil {
		return "", err
	}
	inits := map[string]func() *storage.Role{account: initWorld}
	expected := map[string]int64{}
	seen := map[int64]bool{}
	for _, r := range snapshots {
		if gameplay.Get(r, 1061) != server || gameplay.Get(r, gameplay.Key(2004, 5007)) == 0 {
			continue
		}
		if seen[r.ID] {
			return "", gameplay.Deny("duplicate res rush role identity")
		}
		seen[r.ID] = true
		a := r.Account
		expected[a] = r.ID
		inits[a] = func() *storage.Role { return &storage.Role{Account: a, Attributes: map[string]any{}} }
	}
	if expected[s.Account] != s.RoleID {
		return "", gameplay.Deny("res rush actor absent from committed roster")
	}
	if len(inits) > 128 {
		return "", gameplay.Deny("res rush local participant limit exceeded")
	}
	changedAccounts := []string{}
	var checkpoint []byte
	_, err = m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		latest, er := gameplay.ReadResRush(rs[account])
		if er != nil {
			return er
		}
		before := map[string][]byte{}
		roles := map[int64]*storage.Role{}
		for a, id := range expected {
			r := rs[a]
			if r == nil || r.Account != a || r.ID != id || gameplay.Get(r, 1061) != server || gameplay.Get(r, gameplay.Key(2004, 5007)) == 0 {
				return gameplay.Deny("res rush participants changed; retry")
			}
			roles[id] = r
			before[a], er = json.Marshal(r)
			if er != nil {
				return er
			}
		}
		if !force && latest != nil && latest.Server == server && latest.Identities[s.RoleID] == s.Account && latest.Sampled <= m.Context.Engine.Sec() && m.Context.Engine.Sec()-latest.Sampled < 5 {
			return errRushSampleSkipped
		}
		checkpoint = append([]byte(nil), rs[account].Data[gameplay.ResRushWorldKey]...)
		next, er := m.Context.Engine.ResRushSample(rs[account], server, roles)
		if er != nil {
			return er
		}
		for a := range expected {
			after, er := json.Marshal(rs[a])
			if er != nil {
				return er
			}
			if !bytes.Equal(before[a], after) {
				changedAccounts = append(changedAccounts, a)
			}
		}
		// The existing Store saves all transaction participants. Abort a truly
		// unchanged sample, then checkpoint only the small world clock below.
		if latest != nil && len(changedAccounts) == 0 {
			next.Sampled = latest.Sampled
			oldBytes, er := json.Marshal(latest)
			if er != nil {
				return er
			}
			newBytes, er := json.Marshal(next)
			if er != nil {
				return er
			}
			if bytes.Equal(oldBytes, newBytes) {
				return errRushSampleUnchanged
			}
		}
		return nil
	})
	if errors.Is(err, errRushSampleSkipped) {
		return account, nil
	}
	if errors.Is(err, errRushSampleUnchanged) {
		_, err = m.Context.Store.Transaction(account, initWorld, func(r *storage.Role) error {
			if !bytes.Equal(checkpoint, r.Data[gameplay.ResRushWorldKey]) {
				return errRushSampleSkipped
			}
			return m.Context.Engine.ResRushCheckpoint(r)
		})
		if errors.Is(err, errRushSampleSkipped) {
			err = nil
		}
		return account, err
	}
	if err != nil {
		return "", err
	}
	for _, a := range changedAccounts {
		m.Context.MarkChanged(a)
	}
	return account, nil
}

func (m *Module) registerResRush(reg *message.Registry, namespace string) {
	// Poll before Changed is captured, so the very same heartbeat opens/projects
	// the real activity. No synthetic opcode or listener is introduced.
	previous := reg.PollChanges
	reg.PollChanges = func(s *message.Session) ([]any, error) {
		if s.Authenticated && (s.CheckAuth == nil || s.CheckAuth()) {
			// Soft-fail + TryLock: MySQL timeouts here used to return err, log
			// "heartbeat state refresh failed", and stall the socket so the
			// client stuck on 努力加载中 while waiting for any response.
			if m.rushSampleMu.TryLock() {
				_, err := m.resRushSample(s, namespace, false)
				m.rushSampleMu.Unlock()
				_ = err // refusals and storage errors must never fail the pong
			}
		}
		if previous != nil {
			return previous(s)
		}
		return m.Context.PollChanges(s)
	}
	for _, op := range []string{"getTaskAward", "getAchieveAward", "getServerAward", "thumbsUp", "getRank", "tryCompensateTaskAward"} {
		reg.Register("resRush", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			obj := map[string]any{}
			if q.Data != nil {
				var er error
				obj, er = message.Object(q.Data)
				if er != nil {
					return refuse("invalid res rush arguments")
				}
			}
			tid := int64(0)
			if op == "getAchieveAward" || op == "tryCompensateTaskAward" {
				if len(obj) != 0 {
					return refuse("unexpected res rush arguments")
				}
			} else {
				var ok bool
				tid, ok = message.Integer(obj["tid"])
				if !ok || tid <= 0 || len(obj) != 1 {
					return refuse("invalid res rush tid")
				}
			}
			account, err := m.resRushSample(s, namespace, true)
			if gameplay.IsRefusal(err) {
				return refuse(err.Error())
			}
			if err != nil {
				return message.Result{}, err
			}
			inits := map[string]func() *storage.Role{account: func() *storage.Role { return &storage.Role{Account: account, Attributes: map[string]any{}} }, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
			var data any
			var dt []any
			_, err = m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
				actor := rs[s.Account]
				if actor.ID != s.RoleID || actor.Account != s.Account {
					return gameplay.Deny("res rush role changed")
				}
				var er error
				data, er = m.Context.Engine.ResRushAction(rs[account], actor, op, tid)
				if er != nil {
					return er
				}
				dt, er = actor.Snapshot()
				return er
			})
			if gameplay.IsRefusal(err) {
				return refuse(err.Error())
			}
			if err != nil {
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
		})
	}
}
