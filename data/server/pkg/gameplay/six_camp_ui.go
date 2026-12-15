package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Original addActivityChatRoom(id) calls getChatRoomId(3,id): exactly "3-812".
func (e *Engine) SixCampActivityChatScope(actor *storage.Role, wire string) (string, error) {
	if wire != "3-812" || Get(actor, 1061) <= 0 {
		return "", Deny("invalid six camp activity chat")
	}
	if _, err := e.SixCampDetail(actor, SixCampActivityID); err != nil {
		return "", err
	}
	start, _, _ := e.activityPeriod()
	return fmt.Sprintf("\x00chat/%d/3/%d/%d", Get(actor, 1061), SixCampActivityID, start), nil
}

// The local activity currently has no recharge conditions or recharge producer.
// Empty actual ledgers yield no red dot and never award items.
func (e *Engine) SixCampUnionHelp(actor *storage.Role) (any, error) {
	if _, err := e.SixCampDetail(actor, SixCampActivityID); err != nil {
		return nil, err
	}
	return map[string]any{"getRewardData": []any{}, "rechargeUser": []any{}}, nil
}

func (e *Engine) SixCampGroupScore(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	if args.N("activityId") != SixCampActivityID || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp activity locked")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	guild := u.ForRole(actor.ID)
	if guild == nil || args.N("unionId") != guild.ID {
		return nil, Deny("six camp score union ownership")
	}
	reg := v.Unions[guild.ID]
	if reg == nil {
		return nil, Deny("six camp not registered")
	}
	scores, err := e.SixCampGroupMetrics(shared, reg.Group)
	if err != nil {
		return nil, err
	}
	return map[string]any{"groupScoreInfoList": []any{map[string]any{"floor": int64(10000), "groupId": reg.Group, "score": scores[guild.ID].Force, "rank": scores[guild.ID].Rank}}}, nil
}

func (e *Engine) SixCampDisplayAck(actor *storage.Role, id, value int64) error {
	if id%100000 == 6147 {
		start, _, _ := e.activityPeriod()
		stage := int64(0)
		switch {
		case e.Sec() >= start+96*3600:
			stage = 3
		case e.Sec() >= start+48*3600:
			stage = 2
		case e.Sec() >= start+3600:
			stage = 1
		}
		if stage == 0 || Get(actor, Key(2004, 1034)) == 0 || id != Key(6147, start*1000) || value != stage {
			return Deny("invalid six camp current progress acknowledgement")
		}
		actor.Set(id, value)
		return nil
	}
	if Get(actor, Key(2004, 1034)) == 0 || value != 1 || (id != 76147 && id != Key(63147, SixCampActivityID)) {
		return Deny("invalid six camp display acknowledgement")
	}
	actor.Set(id, true)
	return nil
}
