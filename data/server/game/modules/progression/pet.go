package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerPets(reg *message.Registry) {
	reg.Register("pet", "activatePotential", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid pet potential request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid pet id")
			}
			return map[string]any{}, m.Context.Engine.UpgradePetPotential(r, id)
		})
	})
	reg.Register("pet", "assistantAutoUpgradePotential", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return nil, gameplay.Deny("unexpected pet potential arguments")
				}
			}
			return m.Context.Engine.AutoPetPotential(r)
		})
	})
	for _, op := range []string{"link", "releaseLink", "rise", "evolve"} {
		reg.Register("pet", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				want := 1
				if op == "link" {
					want = 2
				}
				if err != nil || len(obj) != want {
					return nil, gameplay.Deny("invalid pet progression request")
				}
				if op == "link" || op == "releaseLink" {
					slot, ok := message.Integer(obj["slot"])
					if !ok {
						return nil, gameplay.Deny("invalid pet slot")
					}
					id := int64(0)
					if op == "link" {
						id, ok = message.Integer(obj["tid"])
						if !ok || id <= 0 {
							return nil, gameplay.Deny("invalid pet id")
						}
					}
					return map[string]any{}, m.Context.Engine.LinkPet(r, id, slot)
				}
				id, ok := message.Integer(obj["tid"])
				if !ok {
					return nil, gameplay.Deny("invalid pet id")
				}
				return map[string]any{}, m.Context.Engine.EvolvePet(r, op, id)
			})
		})
	}
	reg.Register("pet", "catchPet", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 2 {
				return nil, gameplay.Deny("invalid pet capture request")
			}
			count, ok := message.Integer(obj["count"])
			ad, valid := obj["isAd"].(bool)
			if !ok || !valid {
				return nil, gameplay.Deny("invalid pet capture arguments")
			}
			return m.Context.Engine.CatchPets(r, count, ad)
		})
	})
	reg.Register("pet", "refreshLuckList", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return nil, gameplay.Deny("unexpected pet luck arguments")
				}
			}
			return map[string]any{}, m.Context.Engine.RefreshPetLuck(r)
		})
	})
	reg.Register("pet", "getLuckPet", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid pet luck selection")
			}
			ids, err := integers(obj["tidList"])
			if err != nil {
				return nil, err
			}
			return m.Context.Engine.ClaimPetLuck(r, ids)
		})
	})
	reg.Register("pet", "activeSuit", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid pet suit request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid pet suit id")
			}
			return map[string]any{}, m.Context.Engine.ActivatePetSuit(r, id)
		})
	})
	reg.Register("pet", "setWish", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid pet wish request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid pet wish id")
			}
			return map[string]any{}, m.Context.Engine.SetPetWish(r, id)
		})
	})
	reg.Register("pet", "resetLv", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid pet reset request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid pet reset id")
			}
			return m.Context.Engine.ResetPet(r, id)
		})
	})
	for _, op := range []string{"levelUp", "starUp"} {
		reg.Register("pet", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid pet request")
				}
				id, ok := message.Integer(obj["tid"])
				if !ok {
					return nil, gameplay.Deny("invalid pet ID")
				}
				count := int64(1)
				if op == "levelUp" {
					count, ok = message.Integer(obj["addLv"])
					if !ok {
						return nil, gameplay.Deny("invalid pet level count")
					}
				}
				return map[string]any{}, m.Context.Engine.PetDevelop(r, op, id, count)
			})
		})
	}
}
