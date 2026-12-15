package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

type LaurelAudience struct {
	Account string
	ID      int64
}
type LaurelNotice struct {
	Sequence, Period, Server int64
	Data                     map[string]any
}
type laurelWorld struct {
	Period, Sequence int64
	Members          map[string]LaurelAudience
	Notices          []LaurelNotice
}

func (e *Engine) laurelWorld(world *storage.Role, server int64) (*laurelWorld, error) {
	b, err := readPrivate[*laurelWorld](world, fmt.Sprintf("laurel:world:v1:%d", server))
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	if b == nil || b.Period != period {
		b = &laurelWorld{Period: period}
	}
	if b.Members == nil {
		b.Members = map[string]LaurelAudience{}
	}
	return b, nil
}
func laurelAudiences(b *laurelWorld) []LaurelAudience {
	list := []LaurelAudience{}
	for _, m := range b.Members {
		list = append(list, m)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Account < list[j].Account })
	return list
}

type LaurelNoticePush struct {
	Engine         *Engine
	World, Account string
	Audience       int64
	Notice         LaurelNotice
}

func (p *LaurelNoticePush) SharedAccount() string { return p.World }
func (p *LaurelNoticePush) Refresh(world *storage.Role) (int, any, error) {
	period, _, _ := p.Engine.activityPeriod()
	if period != p.Notice.Period || !p.Engine.activityOpen() {
		return 0, nil, nil
	}
	b, err := p.Engine.laurelWorld(world, p.Notice.Server)
	if err != nil {
		return 0, nil, err
	}
	member, ok := b.Members[p.Account]
	if !ok || member.ID != p.Audience {
		return 0, nil, nil
	}
	for _, n := range b.Notices {
		if n.Sequence == p.Notice.Sequence {
			return 2501004, n.Data, nil
		}
	}
	return 0, nil, nil
}
