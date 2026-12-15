package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SixCampPeakCheerBook struct {
	Period int64
	Counts map[int64]int64
}
type SixCampPeakCheerReceipt struct {
	Period, PlayerID, Choice int64
	Account                  string
}

func (e *Engine) SixCampPeakCheer(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if op != "getCheerData" && op != "cheer" {
		return nil, Deny("unknown peak support operation")
	}
	if _, err := e.SixCampPeakBootstrap(shared, actor, "getPeakCampJoinList", gameconfig.Row{"activityId": args.N("activityId")}); err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	book, err := readPrivate[*SixCampPeakCheerBook](shared, "six-camp-peak:cheer")
	if err != nil {
		return nil, err
	}
	if book == nil || book.Period != start {
		book = &SixCampPeakCheerBook{Period: start, Counts: map[int64]int64{}}
	}
	if book.Counts == nil {
		book.Counts = map[int64]int64{}
	}
	for _, n := range book.Counts {
		if n < 0 {
			return nil, fmt.Errorf("invalid persisted peak support count")
		}
	}
	receipt, err := readPrivate[*SixCampPeakCheerReceipt](actor, "six-camp-peak:cheer")
	if err != nil {
		return nil, err
	}
	var choice int64
	if receipt != nil && receipt.Period == start {
		if receipt.PlayerID != actor.ID || receipt.Account != actor.Account || receipt.Choice <= 0 {
			return nil, fmt.Errorf("peak support receipt identity mismatch")
		}
		choice = receipt.Choice
	}
	roster, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	list := []any{}
	eligible := map[int64]bool{}
	if roster != nil && roster.FrozenAt != 0 {
		for i, c := range roster.Candidates {
			if i >= 12 {
				break
			}
			g := u.Guilds[c.UnionID]
			if g == nil || len(g.Members) == 0 {
				continue
			}
			eligible[g.ID] = true
			list = append(list, map[string]any{"unionInfo": map[string]any{"unionId": g.ID, "name": g.Name, "flag": g.Flag, "serverId": c.ServerID}, "selectedCount": book.Counts[g.ID]})
		}
	}
	if op == "getCheerData" {
		return map[string]any{"myChoice": choice, "infoList": list}, nil
	}
	if e.Sec() < start+24*3600 || e.Sec() >= start+144*3600+60 {
		return nil, Deny("peak support phase closed")
	}
	target := args.N("unionId")
	if !eligible[target] || choice != 0 {
		return nil, Deny("peak support target invalid or already chosen")
	}
	if book.Counts[target] >= 1<<62 {
		return nil, fmt.Errorf("peak support count overflow")
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, specialFixedReward("SixCheer")); err != nil {
		return nil, err
	}
	book.Counts[target]++
	if err = writePrivate(shared, "six-camp-peak:cheer", book); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, "six-camp-peak:cheer", &SixCampPeakCheerReceipt{Period: start, PlayerID: actor.ID, Account: actor.Account, Choice: target}); err != nil {
		return nil, err
	}
	return award, nil
}
