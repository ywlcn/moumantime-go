package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type SixCampPeakGuess struct {
	Account, Name      string
	PlayerID, ServerID int64
	Choice             []int64
	Claimed            bool
}
type SixCampPeakGuesses struct {
	Period, Settled int64
	Bets            map[int64]*SixCampPeakGuess
	Winners         []int64
}

func sixCampPeakGuessConditions() []any {
	out := []any{}
	for n := int64(1); n <= 3; n++ {
		out = append(out, map[string]any{"activityId": 815, "conditionId": 31600 + n, "type": 316, "title": "三甲竞猜", "desc": fmt.Sprintf("猜中%d个对应名次", n), "param": []string{fmt.Sprint(n)}, "rewards": specialFixedRewardString(fmt.Sprintf("Guess%d", n)), "masterRewards": "", "extendParam": "", "extendParam2": "", "jumpId": 0, "group": 1, "refresh": 0, "limitOptionalGroup": 0, "serverRound": 1})
	}
	return out
}

// Local prediction rules: three ordered real candidates, two hours to edit,
// actual final territory standings, one jade per correctly positioned guild.
func (e *Engine) SixCampPeakGuessCommand(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if _, err := e.SixCampPeakBootstrap(shared, actor, "getPeakCampJoinList", gameconfig.Row{"activityId": args.N("activityId")}); err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	book, err := readPrivate[*SixCampPeakGuesses](shared, "six-camp-peak:guesses")
	if err != nil {
		return nil, err
	}
	if book == nil || book.Period != start {
		book = &SixCampPeakGuesses{Period: start, Bets: map[int64]*SixCampPeakGuess{}, Winners: []int64{}}
	}
	if book.Bets == nil {
		book.Bets = map[int64]*SixCampPeakGuess{}
	}
	roster, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	campUnion := map[int64]int64{}
	unionServer := map[int64]int64{}
	cityCamp := map[int64]int64{}
	if roster != nil && roster.FrozenAt != 0 {
		for i, c := range roster.Candidates {
			if i >= 12 {
				break
			}
			g := u.Guilds[c.UnionID]
			if g == nil || len(g.Members) == 0 {
				continue
			}
			ids = append(ids, g.ID)
			unionServer[g.ID] = c.ServerID
			camp := int64(101 + i)
			campUnion[camp] = g.ID
			cityCamp[e.Config.Get("SixCampType", camp).N("city")] = camp
		}
	}
	for id, b := range book.Bets {
		if b == nil || b.PlayerID != id || b.Account == "" || b.ServerID <= 0 || len(b.Choice) != 3 {
			return nil, fmt.Errorf("invalid persisted peak prediction")
		}
		seen := map[int64]bool{}
		for _, x := range b.Choice {
			if x <= 0 || seen[x] {
				return nil, fmt.Errorf("invalid persisted peak selections")
			}
			seen[x] = true
		}
	}
	bet := book.Bets[actor.ID]
	if bet != nil && bet.Account != actor.Account {
		return nil, fmt.Errorf("peak prediction identity mismatch")
	}
	if book.Settled == 0 && e.Sec() >= start+144*3600 {
		entered := map[int64]bool{}
		for _, entry := range v.Entered {
			entered[entry.Union] = true
		}
		scores := map[int64]int64{}
		seen := map[int64]bool{}
		for _, row := range e.Config.Tables["SixCampTile"] {
			if row.N("mapType") != 2 {
				continue
			}
			id, er := e.sixCampPeakCanonicalTile(row.N("tid"))
			if er != nil {
				return nil, er
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			camp := cityCamp[row.N("city")]
			if tile := v.Tiles[id]; tile != nil {
				camp = tile.Camp
			}
			if uid := campUnion[camp]; uid > 0 && entered[uid] {
				scores[uid] += sixCampLocalTerritoryForce
			}
		}
		for _, id := range ids {
			if entered[id] {
				book.Winners = append(book.Winners, id)
			}
		}
		sort.Slice(book.Winners, func(i, j int) bool {
			a, b := book.Winners[i], book.Winners[j]
			if scores[a] != scores[b] {
				return scores[a] > scores[b]
			}
			return a < b
		})
		if len(book.Winners) > 3 {
			book.Winners = book.Winners[:3]
		}
		book.Settled = start + 144*3600
	}
	hits := func(b *SixCampPeakGuess) int64 {
		if b == nil || book.Settled == 0 || len(book.Winners) != 3 {
			return 0
		}
		var n int64
		for i, id := range b.Choice {
			if id == book.Winners[i] {
				n++
			}
		}
		return n
	}
	counts := map[int64]int64{}
	achieve := []int64{0, 0, 0}
	for _, b := range book.Bets {
		for _, id := range b.Choice {
			counts[id]++
		}
		if n := hits(b); n > 0 {
			achieve[n-1]++
		}
	}
	result := func() any {
		list := []any{}
		for _, id := range ids {
			g := u.Guilds[id]
			list = append(list, map[string]any{"unionInfo": map[string]any{"unionId": id, "name": g.Name, "flag": g.Flag, "serverId": unionServer[id]}, "selectedCount": counts[id], "isOut": false})
		}
		choice := []int64{}
		claimed := false
		if bet != nil {
			choice = append(choice, bet.Choice...)
			claimed = bet.Claimed
		}
		return map[string]any{"infoList": list, "unionIdArr": choice, "receiveReward": claimed, "rewardParam": hits(bet), "rewardRankAchieve": achieve}
	}
	switch op {
	case "getGuessData":
		if err = writePrivate(shared, "six-camp-peak:guesses", book); err != nil {
			return nil, err
		}
		return result(), nil
	case "guessSelect":
		if e.Sec() < start+24*3600 || e.Sec() >= start+26*3600 {
			return nil, Deny("peak prediction closed")
		}
		arr := args.A("unionIdArr")
		if len(arr) != 3 {
			return nil, Deny("three peak guilds required")
		}
		choice := []int64{}
		seen := map[int64]bool{}
		for _, raw := range arr {
			id := gameconfig.Number(raw)
			exists := false
			for _, gid := range ids {
				if id == gid {
					exists = true
				}
			}
			if !exists || seen[id] {
				return nil, Deny("invalid peak prediction candidate")
			}
			seen[id] = true
			choice = append(choice, id)
		}
		if bet == nil && len(book.Bets) >= 4096 {
			return nil, Deny("peak prediction capacity reached")
		}
		name, _ := actor.Attributes["7001"].(string)
		if name == "" || Get(actor, 1061) <= 0 {
			return nil, Deny("real prediction player name required")
		}
		book.Bets[actor.ID] = &SixCampPeakGuess{Account: actor.Account, PlayerID: actor.ID, ServerID: Get(actor, 1061), Name: name, Choice: choice}
		if err = writePrivate(shared, "six-camp-peak:guesses", book); err != nil {
			return nil, err
		}
		return map[string]any{"unionIdArr": choice}, nil
	case "getGuessReward":
		n := hits(bet)
		if e.Sec() <= start+144*3600+60 || bet == nil || bet.Claimed || n == 0 {
			return nil, Deny("peak prediction reward unavailable")
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, specialFixedReward(fmt.Sprintf("Guess%d", n))); err != nil {
			return nil, err
		}
		bet.Claimed = true
		if err = writePrivate(shared, "six-camp-peak:guesses", book); err != nil {
			return nil, err
		}
		return map[string]any{"awardData": award}, nil
	case "playerGuessDetail":
		tier := args.N("param")
		if tier < 1 || tier > 3 || e.Sec() <= start+144*3600+60 {
			return nil, Deny("peak prediction detail unavailable")
		}
		players := []any{}
		keys := []int64{}
		for id, b := range book.Bets {
			if hits(b) == tier {
				keys = append(keys, id)
			}
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
		for _, id := range keys {
			b := book.Bets[id]
			players = append(players, map[string]any{"playerId": id, "name": b.Name, "serverId": b.ServerID})
		}
		if err = writePrivate(shared, "six-camp-peak:guesses", book); err != nil {
			return nil, err
		}
		return map[string]any{"playerList": players}, nil
	default:
		return nil, Deny("unknown peak prediction operation")
	}
}
