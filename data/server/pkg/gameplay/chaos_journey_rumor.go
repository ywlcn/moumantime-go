package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const chaosRumorKey = "chaos-journey:rumor:v1"

type ChaosRumor struct {
	Player int64 `json:"playerId" msgpack:"playerId"`
	Help   int64 `json:"helpPlayerId" msgpack:"helpPlayerId"`
	Event  int64 `json:"eventId" msgpack:"eventId"`
	At     int64 `json:"createTime" msgpack:"createTime"`
	Buff   int64 `json:"buffId" msgpack:"buffId"`
	Count  int64 `json:"buffNum" msgpack:"buffNum"`
}
type ChaosRumorBook struct {
	Period int64
	Rows   []ChaosRumor
}

func (e *Engine) chaosRumorBook(world *storage.Role) (*ChaosRumorBook, error) {
	p, _, _ := e.activityPeriod()
	b, err := readPrivate[*ChaosRumorBook](world, chaosRumorKey)
	if err != nil {
		return nil, err
	}
	if b == nil || b.Period != p {
		b = &ChaosRumorBook{Period: p}
	}
	if len(b.Rows) > 1000 {
		return nil, fmt.Errorf("invalid chaos public history")
	}
	return b, nil
}
func (e *Engine) chaosRumorAppend(world *storage.Role, player, help, event, buff, count int64) error {
	if player <= 0 || help == player || event < 101 || event > 107 {
		return fmt.Errorf("invalid chaos public event")
	}
	b, err := e.chaosRumorBook(world)
	if err != nil {
		return err
	}
	b.Rows = append(b.Rows, ChaosRumor{player, help, event, e.Sec() * 1000, buff, count})
	if len(b.Rows) > 1000 {
		b.Rows = b.Rows[len(b.Rows)-1000:]
	}
	return writePrivate(world, chaosRumorKey, b)
}
func (e *Engine) ChaosJourneyRumor(world, actor *storage.Role, activity int64) (any, error) {
	if activity != 818 || Get(actor, Key(2004, 8022)) == 0 {
		return nil, Deny("chaos rumor locked")
	}
	b, err := e.chaosRumorBook(world)
	if err != nil {
		return nil, err
	}
	rows := []ChaosRumor{}
	for i := len(b.Rows) - 1; i >= 0 && len(rows) < 100; i-- {
		r := b.Rows[i]
		if r.Player <= 0 || r.Help == r.Player || r.Event < 101 || r.Event > 107 || r.At < 0 {
			return nil, fmt.Errorf("invalid chaos rumor identity")
		}
		rows = append(rows, r)
	}
	return map[string]any{"itemList": rows}, nil
}
