package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

func SkyBattleChatWire(wire string) bool {
	return wire == "3-805" || strings.HasPrefix(wire, "1004-805,")
}

// Canonical scope can be calculated before acquiring locks; authorization below
// always uses the authoritative world in the same transaction as history access.
func (e *Engine) SkyBattleChatScopeName(r *storage.Role, wire string) (string, error) {
	if !e.SkyBattlePublished(r) {
		return "", Deny("sky chat closed or locked")
	}
	if wire != "3-805" {
		parts := strings.Split(wire, ",")
		if len(parts) != 2 || parts[0] != "1004-805" {
			return "", Deny("invalid sky chat room")
		}
		n, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || n <= 0 || strconv.FormatInt(n, 10) != parts[1] {
			return "", Deny("invalid sky chat team")
		}
	}
	start, _, _ := e.activityPeriod()
	return fmt.Sprintf("\x00chat/sky/%d/%d/%s", Get(r, 1061), start, wire), nil
}
func (e *Engine) SkyBattleChatScope(world, r *storage.Role, wire string) (string, error) {
	scope, err := e.SkyBattleChatScopeName(r, wire)
	if err != nil {
		return "", err
	}
	if wire == "3-805" {
		return scope, nil
	}
	w, err := e.skyBattleTeams(world)
	if err != nil {
		return "", err
	}
	id, _ := strconv.ParseInt(strings.TrimPrefix(wire, "1004-805,"), 10, 64)
	team := w.Teams[id]
	if team == nil || w.Membership[r.ID] != id {
		return "", Deny("sky chat team membership changed")
	}
	idx := skyBattleFindMember(team, r.ID)
	if idx < 0 || team.Members[idx].Account != r.Account {
		return "", Deny("sky chat member unavailable")
	}
	return scope, nil
}
func (e *Engine) SkyBattleChatSend(world, room, r *storage.Role, wire, content string, kind int64) (ChatMessage, error) {
	return e.chatSend(room, r, wire, content, kind, false, world)
}
