package progression

import (
	"shiguang/pkg/gameplay"
	"shiguang/proto"
)

func (m *Module) enqueueWonderlandRealtime(events map[string][]*gameplay.WonderlandRealtimePush) {
	for account, pushes := range events {
		for _, push := range pushes {
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: push.OpCode, Data: push})
		}
	}
}
