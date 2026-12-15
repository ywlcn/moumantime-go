package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

type JoyLifePowerRow struct {
	PlayerID int64  `json:"playerId"`
	Rank     int64  `json:"rank"`
	Value    string `json:"value"`
	Param    string `json:"param"`
}
type JoyLifePowerSettlement struct {
	Period   int64
	Rows     []JoyLifePowerRow
	Accounts map[int64]string
}

// Local settlement: the first display-day read freezes committed current-period
// participants. This is not a reconstruction of the original server's rewards.
func (e *Engine) JoyLifePowerNeedsRoster(world, actor *storage.Role) (bool, error) {
	start, end, _ := e.activityPeriod()
	old, err := readPrivate[*JoyLifePowerSettlement](world, fmt.Sprintf("joy-life:power-settlement:%d", Get(actor, 1061)))
	if err != nil {
		return false, err
	}
	return !(e.Sec() >= end && old != nil && old.Period == start), nil
}

func (e *Engine) joyLifePowerSettlement(world, actor *storage.Role, roles []*storage.Role) (*JoyLifePowerSettlement, error) {
	if !e.JoyLifePublished(actor) {
		return nil, Deny("joy life power rank locked")
	}
	start, end, _ := e.activityPeriod()
	key := fmt.Sprintf("joy-life:power-settlement:%d", Get(actor, 1061))
	old, err := readPrivate[*JoyLifePowerSettlement](world, key)
	if err != nil {
		return nil, err
	}
	if e.Sec() >= end && old != nil && old.Period == start {
		return old, nil
	}
	out := &JoyLifePowerSettlement{Period: start, Rows: []JoyLifePowerRow{}, Accounts: map[int64]string{}}
	seen := map[int64]bool{}
	powers := map[int64]int64{}
	for _, r := range append([]*storage.Role{actor}, roles...) {
		if r == nil || r.ID <= 0 || seen[r.ID] || strings.HasPrefix(r.Account, "\x00") || Get(r, 1061) != Get(actor, 1061) || Get(r, Key(2004, 5150)) == 0 {
			continue
		}
		seen[r.ID] = true
		p, er := readPrivate[*JoyLifePractice](r, joyLifeStateKey)
		if er != nil {
			return nil, er
		}
		if p == nil || p.Period != start {
			continue
		}
		if e.joyLifeStateRow(p.StateID) == nil {
			return nil, Deny("invalid saved joy life rank state")
		}
		_, power := e.joyLifeProperty(p)
		if power < 0 || power > 9007199254740991 {
			return nil, Deny("joy life power outside safe range")
		}
		powers[r.ID] = power
		out.Accounts[r.ID] = r.Account
		out.Rows = append(out.Rows, JoyLifePowerRow{PlayerID: r.ID, Value: strconv.FormatInt(power, 10), Param: strconv.FormatInt(p.StateID, 10)})
	}
	sort.Slice(out.Rows, func(i, j int) bool {
		a, b := out.Rows[i].PlayerID, out.Rows[j].PlayerID
		if powers[a] == powers[b] {
			return a < b
		}
		return powers[a] > powers[b]
	})
	for i := range out.Rows {
		out.Rows[i].Rank = int64(i + 1)
	}
	if e.Sec() >= end {
		return out, writePrivate(world, key, out)
	}
	return out, nil
}

func (e *Engine) JoyLifePowerRank(world, actor *storage.Role, roles []*storage.Role, tid, partition int64) (*ActivityRankListResult, error) {
	if tid != 1201 || partition != 0 {
		return nil, Deny("joy life power rank partition unavailable")
	}
	book, err := e.joyLifePowerSettlement(world, actor, roles)
	if err != nil {
		return nil, err
	}
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	for _, row := range book.Rows {
		if row.PlayerID == actor.ID && book.Accounts[row.PlayerID] == actor.Account {
			out.RankMsg.MyRank = row.Rank
			out.RankMsg.MyValue = row.Value
			b, er := json.Marshal(row)
			if er != nil {
				return nil, er
			}
			out.RankMsg.MyRankMsg = string(b)
		}
	}
	limit := e.Config.Get("Rank", 1201).N("show_rank")
	if limit < 3 || limit > 200 {
		limit = 100
	}
	rows := book.Rows[:min(len(book.Rows), int(limit))]
	b, err := json.Marshal(struct {
		RankTemp []JoyLifePowerRow `json:"rankTemp"`
		RankInfo []JoyLifePowerRow `json:"rankInfo"`
	}{rows, rows})
	if err != nil {
		return nil, err
	}
	out.RankMsg.RankList = string(b)
	return out, e.JoyLifeWorshipProject(actor)
}

func (e *Engine) JoyLifeWorshipProject(actor *storage.Role) error {
	start, _, _ := e.activityPeriod()
	claimed, err := readPrivate[int64](actor, "joy-life:worship-period")
	if err != nil {
		return err
	}
	actor.Set(Key(17180, start*1000), claimed == start)
	return nil
}

func (e *Engine) JoyLifeWorship(world, actor *storage.Role, roles []*storage.Role, activity int64) (any, error) {
	_, end, show := e.activityPeriod()
	if activity != 814 || !e.JoyLifePublished(actor) || e.Sec() < end || e.Sec() >= show {
		return nil, Deny("joy life worship outside settlement display")
	}
	book, err := e.joyLifePowerSettlement(world, actor, roles)
	if err != nil {
		return nil, err
	}
	claimed, err := readPrivate[int64](actor, "joy-life:worship-period")
	if err != nil {
		return nil, err
	}
	if len(book.Rows) == 0 || book.Accounts[actor.ID] != actor.Account || claimed == book.Period || book.Rows[0].PlayerID == actor.ID {
		return nil, Deny("joy life worship not eligible or already claimed")
	}
	award := NewAward()
	// Explicit local reward: one jade to the actual voter, once per period.
	if err = e.Grant(actor, award, 101000, 1); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, "joy-life:worship-period", book.Period); err != nil {
		return nil, err
	}
	if err = e.JoyLifeWorshipProject(actor); err != nil {
		return nil, err
	}
	return map[string]any{"awardData": award}, nil
}
