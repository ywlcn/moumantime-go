package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

const petFightAccount = "\x00system/pet-fight-rooms"

func petFightInitial() *storage.Role {
	return &storage.Role{ID: 9000000000115, Account: petFightAccount, Attributes: map[string]any{}}
}

func (m *Module) registerPetFight(reg *message.Registry) {
	m.registerPetFightWorld(reg, petFightAccount)
}
func (m *Module) registerPetFightWorld(reg *message.Registry, world string) {
	for _, op := range []string{"addPet", "getJoinRoomList", "getRoomInfo", "getSettleRoom"} {
		reg.Register("petFight", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			want := 1
			if op == "addPet" {
				want = 2
			}
			// The original client sometimes passes the complete mainConfig to
			// these two queries; only activityId is authoritative on the server.
			queryConfig := op == "getRoomInfo" || op == "getSettleRoom"
			if err != nil || queryConfig && (len(obj) < 1 || len(obj) > 24) || !queryConfig && len(obj) != want {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid pet fight request")}, nil
			}
			activity, valid := message.Integer(obj["activityId"])
			if !valid {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid pet fight activity")}, nil
			}
			pet := int64(0)
			if op == "addPet" {
				pet, valid = message.Integer(obj["petTid"])
				if !valid || pet <= 0 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid pet fight contestant")}, nil
				}
			}
			var data any
			initialWorld := func() *storage.Role { r := petFightInitial(); r.Account = world; return r }
			for retry := 0; retry < 4; retry++ {
				actor, er := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
				if er != nil {
					return message.Result{}, er
				}
				shared, er := m.Context.Store.LoadOrCreate(world, initialWorld)
				if er != nil {
					return message.Result{}, er
				}
				accounts, er := m.Context.Engine.PetFightParticipants(shared, actor)
				if er != nil {
					return message.Result{}, er
				}
				initializers := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: initialWorld}
				for _, account := range accounts {
					account := account
					initializers[account] = func() *storage.Role { return m.Context.Initialize(account) }
				}
				roles, err := m.Context.Store.TransactionMany(initializers, func(roles map[string]*storage.Role) error {
					r := roles[s.Account]
					if r.ID != s.RoleID {
						return gameplay.Deny("pet fight role ownership mismatch")
					}
					required, er := m.Context.Engine.PetFightParticipants(roles[world], r)
					if er != nil {
						return er
					}
					for _, account := range required {
						if roles[account] == nil {
							return gameplay.ErrPetFightParticipants
						}
					}
					if er := m.Context.Engine.Sync(r); er != nil {
						return er
					}
					observed := map[string]any{}
					for key, value := range r.Attributes {
						observed[key] = value
					}
					before := string(roles[world].Data["petFight:rooms"])
					data, er = m.Context.Engine.PetFightCommand(roles[world], r, activity, op, pet)
					if er != nil {
						return er
					}
					if before != string(roles[world].Data["petFight:rooms"]) {
						for account, peer := range roles {
							if account != world && account != s.Account {
								peer.Set(8115, gameplay.Get(peer, 8115)+1)
							}
						}
					}
					if er = m.Context.Engine.Sync(r); er != nil {
						return er
					}
					return m.Context.Engine.ObserveActivities(r, observed)
				})
				if errors.Is(err, gameplay.ErrPetFightParticipants) {
					continue
				}
				if err != nil {
					if gameplay.IsRefusal(err) {
						return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
					}
					return message.Result{}, err
				}
				dt, err := roles[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
				for account := range roles {
					if account != world {
						m.Context.MarkChanged(account)
					}
				}
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
			}
			return message.Result{Response: proto.Refuse(q.Sequence, "pet fight room changed; retry request")}, nil
		})
	}
}
