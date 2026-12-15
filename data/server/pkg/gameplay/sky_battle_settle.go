package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const skyBattleSettleKey = "sky-battle:settlement:v1"
const skyBattleScoreReceiptKey = "sky-battle:score-receipt:v1"

type SkyBattleSettlement struct {
	Period int64
	Rooms  []SkyBattleRoom
}
type SkyBattleScoreReceipt struct{ Period, Room, Team, Score int64 }

// Local points settlement freezes only actual registered rooms after the points
// window. Coin allocation is a documented local rule, independent of knockout.
func (e *Engine) SkyBattleRoomSettle(world, actor *storage.Role, args gameconfig.Row) (any, error) {
	if args.N("timeId") == 5 || args.N("timeId") == 0 && e.skyBattleFinalFinished() {
		return e.SkyBattleFinalSettle(world, actor, args)
	}
	start, _, _ := e.activityPeriod()
	if args.N("activityId") != 805 || Get(actor, Key(2004, 8029)) == 0 || e.Sec() < start+4*86400 {
		return nil, Deny("sky points settlement unavailable")
	}
	if id := args.N("timeId"); id != 0 && id != 3 {
		return nil, Deny("sky settlement session unavailable")
	}
	frozen, err := readPrivate[*SkyBattleSettlement](world, skyBattleSettleKey)
	if err != nil {
		return nil, err
	}
	if frozen == nil || frozen.Period != start {
		book, er := readPrivate[*SkyBattleRoomBook](world, skyBattleRoomKey)
		if er != nil {
			return nil, er
		}
		if book == nil || book.Period != start || len(book.Rooms) == 0 {
			return nil, Deny("sky settlement has no registered rooms")
		}
		frozen = &SkyBattleSettlement{Period: start, Rooms: append([]SkyBattleRoom(nil), book.Rooms...)}
		for i := range frozen.Rooms {
			room := &frozen.Rooms[i]
			room.Teams = append([]SkyBattleRoomTeam(nil), room.Teams...)
			for j := range room.Teams {
				room.Teams[j].Team.Members = append([]SkyBattleMember(nil), room.Teams[j].Team.Members...)
			}
			ranks := skyBattleRoomRanks(room)
			for j := range room.Teams {
				row := &room.Teams[j]
				row.Rank = ranks[row.Team.ID]
				row.Score = max(int64(1), 9-row.Rank)
			}
		}
		if err = writePrivate(world, skyBattleSettleKey, frozen); err != nil {
			return nil, err
		}
	}
	var room *SkyBattleRoom
	var own *SkyBattleRoomTeam
	for i := range frozen.Rooms {
		for j := range frozen.Rooms[i].Teams {
			entry := &frozen.Rooms[i].Teams[j]
			for _, member := range entry.Team.Members {
				if member.PlayerID == actor.ID && member.Account == actor.Account {
					room = &frozen.Rooms[i]
					own = entry
				}
			}
		}
	}
	if room == nil || own == nil {
		return nil, Deny("sky settlement participant unavailable")
	}
	if id := args.N("roomId"); id != 0 && id != room.ID {
		return nil, Deny("sky settlement room mismatch")
	}
	receipt, err := readPrivate[*SkyBattleScoreReceipt](actor, skyBattleScoreReceiptKey)
	if err != nil {
		return nil, err
	}
	if receipt == nil || receipt.Period != start {
		if err = e.skyBattleGrantScore(actor, own.Score); err != nil {
			return nil, err
		}
		receipt = &SkyBattleScoreReceipt{Period: start, Room: room.ID, Team: own.Team.ID, Score: own.Score}
		if err = writePrivate(actor, skyBattleScoreReceiptKey, receipt); err != nil {
			return nil, err
		}
	} else if receipt.Room != room.ID || receipt.Team != own.Team.ID || receipt.Score != own.Score {
		return nil, Deny("sky settlement receipt mismatch")
	}
	rows := []map[string]any{}
	for _, entry := range room.Teams {
		row := skyBattleTeamView(&entry.Team, false)
		power := int64(0)
		for _, m := range entry.Team.Members {
			power += m.FormationPower
		}
		row["totalPower"] = power
		row["floor"] = entry.Floor
		row["roomRank"] = entry.Rank
		row["settleRank"] = entry.Rank
		row["settleScore"] = entry.Score
		row["reachFloorTime"] = entry.ReachSeconds
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i]["settleRank"].(int64), rows[j]["settleRank"].(int64)
		if a != b {
			return a < b
		}
		return rows[i]["teamId"].(int64) < rows[j]["teamId"].(int64)
	})
	qualification, err := e.skyBattleQualification(world)
	if err != nil {
		return nil, err
	}
	promoted := qualification.FromRoom[own.Team.ID] != 0
	settle := map[string]any{"zoneId": int64(1), "timeId": int64(3), "roomId": room.ID, "schedule": int64(3), "round": int64(1), "teamList": rows}
	return map[string]any{"zoneId": int64(1), "roomId": room.ID, "timeId": int64(3), "myTeamId": own.Team.ID, "mySettleRank": own.Rank, "mySettleScore": own.Score, "settle": settle, "promoted": promoted, "settleTopN": int64(8)}, nil
}
func (e *Engine) SkyBattleScoreDisplayAck(r *storage.Role, id, value int64) error {
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SkyBattleScoreReceipt](r, skyBattleScoreReceiptKey)
	if err != nil {
		return err
	}
	if id != Key(7329, 805) || value != 3 || v == nil || v.Period != start || Get(r, Key(2004, 8029)) == 0 {
		return Deny("invalid sky score display acknowledgement")
	}
	r.Set(id, value)
	return nil
}

func (e *Engine) skyBattlePointsFinished() bool {
	start, _, _ := e.activityPeriod()
	return e.Sec() >= start+4*86400
}

// Only display acknowledgements are reset; currency and receipts remain durable.
func (e *Engine) SkyBattleDisplayPeriod(r *storage.Role) error {
	start, _, _ := e.activityPeriod()
	old, err := readPrivate[int64](r, "sky-battle:display-period:v1")
	if err != nil {
		return err
	}
	if old == start {
		return nil
	}
	for _, tid := range []int64{2310, 2311} {
		r.Set(Key(2017, 805*10000+tid), false)
	}
	for _, inner := range []int64{4329, 7329, 8329, 9329} {
		r.Set(Key(inner, 805), 0)
	}
	return writePrivate(r, "sky-battle:display-period:v1", start)
}

func (e *Engine) skyBattleGrantScore(r *storage.Role, n int64) error {
	row := e.Config.Get("Item", 179001)
	if row == nil || row.N("type") != 5 || row.N("effect") != 0 || n < 1 || n > 8 {
		return Deny("invalid sky score item")
	}
	for _, key := range []int64{Key(13005, 179001), Key(2005, 179001)} {
		old := Get(r, key)
		if old < 0 || old > 9007199254740991-n {
			return Deny("sky score overflow")
		}
	}
	for _, key := range []int64{Key(13005, 179001), Key(2005, 179001)} {
		r.Set(key, Get(r, key)+n)
	}
	return nil
}
