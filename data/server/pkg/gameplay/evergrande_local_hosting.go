package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/storage"
	"sort"
)

// Each approved participant receives at most one automatic attempt per actual
// generated round. Execution and its receipt are committed with the bid.
func (e *Engine) localEvergrandeAutoBid(world, unions *storage.Role, a *evergrandeLocalAuction, round *evergrandeLocalRound, roles map[string]*storage.Role) error {
	snapshot, err := readPrivate[EvergrandeUnionSnapshot](unions, "evergrande:union-snapshot:865")
	if err != nil {
		return err
	}
	if round.Hosted == nil {
		round.Hosted = map[int64]bool{}
	}
	if a.HostingRecords == nil {
		a.HostingRecords = map[int64][]map[string]any{}
	}
	guilds := []int64{}
	for id := range snapshot.Registry.Guilds {
		guilds = append(guilds, id)
	}
	sort.Slice(guilds, func(i, j int) bool { return guilds[i] < guilds[j] })
	for _, guildID := range guilds {
		guild := snapshot.Registry.Guilds[guildID]
		hosting, err := readPrivate[evergrandeHostingState](world, fmt.Sprintf("evergrande:hosting:865:%d", guildID))
		if err != nil {
			return err
		}
		if hosting.Begin != a.Begin {
			continue
		}
		members := []int64{}
		for id, state := range hosting.States {
			if state == 2 {
				members = append(members, id)
			}
		}
		sort.Slice(members, func(i, j int) bool { return members[i] < members[j] })
		for _, id := range members {
			if round.Hosted[id] {
				continue
			}
			member, ok := guild.Members[id]
			if !ok {
				continue
			}
			actor := roles[member.Account]
			if actor == nil || actor.ID != id {
				return ErrUnionParticipants
			}
			left := Get(actor, 4181)
			if (Get(actor, 5181)+28800)/86400 != (e.Sec()+28800)/86400 {
				left = max(left, a.Rules.DailyCount)
			}
			kind := int64(2)
			params := []string{fmt.Sprint((round.Begin + 28800) / 86400), fmt.Sprint(localEvergrandeRoundView(round, guildID)["todayRoundIndex"]), fmt.Sprint(round.End - round.Begin)}
			if left <= 0 {
				kind = 3
			} else {
				for i := range round.Lands {
					land := &round.Lands[i]
					count := int64(0)
					exists := false
					for _, bid := range land.Bids {
						if bid.Player == id {
							exists = true
						}
						if bid.Union == guildID {
							count++
						}
					}
					if exists || count >= a.Rules.MemberLimit {
						continue
					}
					total := Get(actor, Key(13005, 156103))
					holding, err := readPrivate[EvergrandeHoldings](actor, "evergrande:holdings:865")
					if err != nil {
						return err
					}
					for _, estate := range holding.Estates {
						if estate.PurchaseCost < 0 || estate.PurchaseCost > 9007199254740991-total {
							return Deny("invalid evergrande hosted assets")
						}
						total += estate.PurchaseCost
					}
					if total <= 0 {
						kind = 3
						break
					}
					quote := int64(math.Ceil(100 * math.Pow(math.Sqrt(float64(total)), .5)))
					land.Bids = append(land.Bids, evergrandeLocalBid{Player: id, Union: guildID, Price: quote, Account: member.Account})
					actor.Set(4181, left-1)
					actor.Set(5181, e.Sec())
					kind = 1
					sum := int64(0)
					for _, bid := range land.Bids {
						if bid.Union == guildID {
							sum += bid.Price
						}
					}
					params = append(params, fmt.Sprint(land.Name), fmt.Sprint(quote), fmt.Sprint(sum))
					break
				}
			}
			round.Hosted[id] = true
			a.HostingRecords[id] = append(a.HostingRecords[id], map[string]any{"type": kind, "params": params})
		}
	}
	return nil
}
