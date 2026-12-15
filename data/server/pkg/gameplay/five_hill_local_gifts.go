package gameplay

import (
	"shiguang/pkg/storage"
)

func (e *Engine) fiveHillLocalGiftRoster(world, r *storage.Role, social FiveHillSocial) (int64, int64, error) {
	gifts, err := readPrivate[FiveHillGifts](world, fiveHillGiftKey)
	if err != nil {
		return 0, 0, err
	}
	if gifts.Begin != social.Begin {
		gifts = FiveHillGifts{Begin: social.Begin, End: social.End, ShowEnd: social.ShowEnd, Server: social.Server, EnergyItem: 137012, EnergyCount: 1, Members: map[int64]FiveHillGiftMember{}, Offers: map[int64]bool{863002: true}, Synced: map[string]int64{}}
	}
	if gifts.Members == nil {
		gifts.Members = map[int64]FiveHillGiftMember{}
	}
	for id, member := range social.Members {
		union := int64(0)
		if member.Team%2 == 0 {
			union = member.Team / 2
		}
		gifts.Members[id] = FiveHillGiftMember{Account: member.Account, Union: union}
	}
	if err = writePrivate(world, fiveHillGiftKey, gifts); err != nil {
		return 0, 0, err
	}
	member := gifts.Members[r.ID]
	progress, err := e.activityProgress(r, FiveHillActivityID)
	if err != nil {
		return 0, 0, err
	}
	progress.Joined = true
	progress.Union = member.Union
	if err = saveActivityProgress(r, FiveHillActivityID, progress); err != nil {
		return 0, 0, err
	}
	claims, err := readPrivate[fiveHillGiftClaims](r, fiveHillGiftKey)
	if err != nil {
		return 0, 0, err
	}
	total, claimed := int64(0), int64(0)
	if member.Union > 0 {
		for index, purchase := range gifts.Purchases {
			if purchase.Union == member.Union {
				total++
				if claims.Begin == gifts.Begin && claims.Used[int64(index+1)] {
					claimed++
				}
			}
		}
	}
	return total, claimed, nil
}

func (e *Engine) FiveHillLocalGiftPurchase(world, r *storage.Role, args map[string]any) (any, []FiveHillArenaNotice, error) {
	if _, err := e.FiveHillSocialQuery(world, r, FiveHillActivityID, "getTeamMateIdList"); err != nil {
		return nil, nil, err
	}
	social, err := readPrivate[FiveHillSocial](world, FiveHillSocialKey)
	if err != nil {
		return nil, nil, err
	}
	if _, _, err = e.fiveHillLocalGiftRoster(world, r, social); err != nil {
		return nil, nil, err
	}
	out, err := e.GenericActivityCommand(r, FiveHillActivityID, "buyMall", args)
	if err != nil {
		return nil, nil, err
	}
	notices := []FiveHillArenaNotice{}
	if social.Members[r.ID].Team%2 == 0 {
		if err = e.FiveHillSyncGiftPurchases(world, r); err != nil {
			return nil, nil, err
		}
		total, _, er := e.fiveHillLocalGiftRoster(world, r, social)
		if er != nil {
			return nil, nil, er
		}
		for _, member := range social.Members {
			if member.Team == social.Members[r.ID].Team {
				notices = append(notices, FiveHillArenaNotice{Account: member.Account, Opcode: 50370103, Data: map[string]any{"unionMallBuyCnt": total}})
			}
		}
	}
	return out, notices, nil
}
