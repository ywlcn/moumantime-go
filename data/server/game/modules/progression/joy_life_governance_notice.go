package progression

import (
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) enqueueJoyGovernanceNotices(world string, activity int64, roles map[string]*storage.Role, events []gameplay.JoyLifePVPEvent) {
	for _, event := range events {
		for _, account := range event.Accounts {
			r := roles[account]
			var data any = &gameplay.JoyLifePVPPlacePush{Engine: m.Context.Engine, World: world, Server: gameplay.Get(r, 1061), Audience: r.ID, Round: event.Round, Event: event}
			if activity == 816 {
				data = &gameplay.JoyLifeCivilPVPPlacePush{Engine: m.Context.Engine, World: world, Server: gameplay.Get(r, 1061), Audience: r.ID, Round: event.Round, Event: event}
			} else if activity == 817 {
				data = &gameplay.JoyLifeSkyPVPPlacePush{Engine: m.Context.Engine, World: world, Server: gameplay.Get(r, 1061), Audience: r.ID, Round: event.Round, Event: event}
			}
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: event.Kind, Data: data})
		}
	}
}
