package gameplay

import (
	"shiguang/pkg/storage"
	"strconv"
)

func yanFireMarks(b *YanFireBattle, camp int64) map[string]any {
	out := map[string]any{}
	for id, text := range b.Strategic[camp] {
		out[strconv.FormatInt(id, 10)] = text
	}
	return out
}

type YanFireMarkNotice struct {
	World        string
	Period, Camp int64
}

func (n *YanFireMarkNotice) SharedAccount() string { return n.World }
func (n *YanFireMarkNotice) Refresh(shared *storage.Role) (int, any, error) {
	b, err := readPrivate[*YanFireBattle](shared, yanFireBattleKey)
	if err != nil {
		return 0, nil, err
	}
	if b == nil || b.Period != n.Period {
		return 0, nil, nil
	}
	return 2292007, yanFireMarks(b, n.Camp), nil
}
func NewYanFireMarkNotice(shared *storage.Role, world string, actor int64) (*YanFireMarkNotice, error) {
	b, err := readPrivate[*YanFireBattle](shared, yanFireBattleKey)
	if err != nil {
		return nil, err
	}
	if b != nil {
		for _, p := range b.Players {
			if p.ID == actor {
				return &YanFireMarkNotice{World: world, Period: b.Period, Camp: p.Camp}, nil
			}
		}
	}
	return nil, Deny("city mark actor not entered")
}
