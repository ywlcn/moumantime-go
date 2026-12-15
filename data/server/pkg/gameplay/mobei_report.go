package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strings"
)

type MobeiReportReceipt struct {
	Message ChatMessage
	Scope   string
}

// A normal, persisted union text message. No special chat type is invented.
func (e *Engine) mobeiReport(d *MobeiDay, registry *UnionRegistry, actor *storage.Role, roles map[string]*storage.Role, u, enemy *MobeiUnion, slot int64) (any, error) {
	a := mobeiActor(d.Combat, actor.ID)
	for _, p := range mobeiSorted(enemy) {
		if p.SlotTid != slot {
			continue
		}
		if !a.Revealed[p.PlayerID] {
			return nil, Deny("mobei target identity is hidden")
		}
		target := roles[enemy.Members[p.PlayerID].Account]
		if !mobeiValid(enemy, registry.Guilds[enemy.ID], target, roles, d.Day, d.Server) {
			return nil, Deny("mobei report target changed")
		}
		scope, err := e.ChatScope(actor, "2-")
		if err != nil {
			return nil, err
		}
		room := roles[scope]
		if room == nil {
			return nil, ErrUnionParticipants
		}
		name, _ := target.Attributes["7001"].(string)
		name = strings.NewReplacer("[", "［", "]", "］", "<", "＜", ">", "＞", "\n", " ", "\r", " ").Replace(name)
		runes := []rune(name)
		if len(runes) > 20 {
			name = string(runes[:20])
		}
		content := fmt.Sprintf("漠北情报：阵位%d，族长%s（%d），剩余生命%d。", p.SlotTid, name, p.PlayerID, p.HPCount)
		msg, err := e.ChatSend(room, actor, "2-", content, 1)
		if err != nil {
			return nil, err
		}
		return MobeiReportReceipt{msg, scope}, nil
	}
	return nil, Deny("mobei report slot unavailable")
}
