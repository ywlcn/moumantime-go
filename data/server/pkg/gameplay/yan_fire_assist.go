package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

type YanFireChatPermit struct {
	World        string
	Period, Camp int64
}

func (e *Engine) yanFireChatBind(shared, actor *storage.Role, b *YanFireBattle, p *YanFirePlayer) error {
	if p.Entered == 0 {
		return nil
	}
	return writePrivate(actor, "yanFire:chat:v1", YanFireChatPermit{shared.Account, b.Period, p.Camp})
}
func (e *Engine) YanFireChatScope(actor *storage.Role, wire string) (string, error) {
	permit, err := readPrivate[*YanFireChatPermit](actor, "yanFire:chat:v1")
	if err != nil {
		return "", err
	}
	period, _, _ := e.activityPeriod()
	if permit == nil || permit.World == "" || permit.Period != period || permit.Camp < 1 || permit.Camp > 3 || Get(actor, Key(2004, 5038)) == 0 || Get(actor, 16195) != permit.Camp || wire != fmt.Sprintf("3-813,%d", permit.Camp) {
		return "", Deny("yan fire camp chat unavailable")
	}
	return fmt.Sprintf("\x00chat/yanfire/%s/%d/%d", permit.World, period, permit.Camp), nil
}
func (e *Engine) YanFireAssist(shared, actor, room *storage.Role, id, tile int64) (ChatMessage, error) {
	var empty ChatMessage
	if _, err := e.YanFireBattleCommand(shared, actor, "ping", YanFireBattleArgs{ActivityID: id}); err != nil {
		return empty, err
	}
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return empty, err
	}
	b, err := e.yanFireBattle(shared, roster.Period)
	if err != nil {
		return empty, err
	}
	p := b.Players[actor.Account]
	city := b.Tiles[tile]
	if p == nil || city == nil || e.Sec() < b.Period+34*3600 || e.Sec() >= b.Period+106*3600 {
		return empty, Deny("assist target unavailable")
	}
	cooldown := e.Config.Constants.N("YAN_FIRE_CHAT_TIME_LIMIT")
	if cooldown <= 0 {
		return empty, Deny("assist cooldown configuration unavailable")
	}
	if last := Get(actor, 49195); last > 0 && e.Sec()-last < cooldown {
		return empty, Deny("assist cooldown")
	}
	template := int64(0)
	for _, row := range e.Config.Tables["YanFireChat"] {
		if id := row.N("tid"); id > 0 && (template == 0 || id < template) {
			template = id
		}
	}
	if template == 0 {
		return empty, Deny("assist message configuration unavailable")
	}
	wire := fmt.Sprintf("3-813,%d", p.Camp)
	scope, err := e.YanFireChatScope(actor, wire)
	if err != nil {
		return empty, err
	}
	if room.Account != scope {
		return empty, Deny("assist room membership changed")
	}
	h, err := readPrivate[ChatHistory](room, "chat")
	if err != nil {
		return empty, err
	}
	if h.Sequence >= 9007199254740991 {
		return empty, Deny("assist message sequence overflow")
	}
	h.Sequence++
	kind := int64(2)
	if city.Camp == p.Camp {
		kind = 1
	}
	msg := ChatMessage{ID: h.Sequence, RoomID: wire, SenderID: actor.ID, SendTime: e.Sec() * 1000, Content: fmt.Sprintf("%d|%d|%d|%d", kind, p.Camp, template, tile), ContentType: 13, ExtraParams: []any{}}
	h.Messages = append(h.Messages, msg)
	if len(h.Messages) > 100 {
		h.Messages = h.Messages[len(h.Messages)-100:]
	}
	if err = writePrivate(room, "chat", h); err != nil {
		return empty, err
	}
	actor.Set(49195, e.Sec())
	return msg, nil
}
