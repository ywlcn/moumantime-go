package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) TangMarketExtensionRefresh(r *storage.Role) error {
	if Get(r, Key(2004, 3150)) != 0 && Get(r, 30135) == 0 {
		r.Set(30135, (e.Sec()+28800)/86400)
	}
	return nil
}

func (e *Engine) tangButlerRequire(r *storage.Role, id int64) error {
	row := e.Config.Get("ButlerFun", id)
	if row == nil || row.N("belong") != 6 {
		return Deny("invalid tang assistant function")
	}
	if err := e.Require(r, row["unlock_con"], 0); err != nil {
		return err
	}
	// Original condition 278 is unlocked market age in China day indices.
	if (e.Sec()+28800)/86400-Get(r, 30135) < 8 {
		return Deny("tang assistant not yet available")
	}
	started := Get(r, Key(6161, e.Config.Constants.N("ASSISTANT_VERSION")))
	if !(Get(r, 1025) > 0 && Get(r, 1025) >= e.Sec() || started > 0 && started+e.Config.Constants.N("ASSISTANT_TRY_TIME") > e.Sec()) {
		return Deny("assistant card or trial inactive")
	}
	if ran := Get(r, Key(23161, id)); row.B("report") && ran > 0 && (ran+28800)/86400 == (e.Sec()+28800)/86400 {
		return Deny("tang assistant already ran today")
	}
	return nil
}

func (e *Engine) TangMarketExtensions(r *storage.Role, op string, count int64) (any, error) {
	c := songAutoClone(r)
	out, err := e.tangMarketExtensions(c, op, count)
	if err != nil {
		return nil, err
	}
	if fun := map[string]int64{"autoUpgradeBuild": 32, "autoUpgradeMateArt": 33, "autoUpgradeStar": 35}[op]; fun != 0 {
		c.Set(Key(23161, fun), e.Sec())
	}
	*r = *c
	return out, nil
}

func (e *Engine) tangMarketExtensions(r *storage.Role, op string, count int64) (any, error) {
	if Get(r, Key(2004, 3150)) == 0 {
		return nil, Deny("tang market locked")
	}
	if err := e.tangMarketAccrue(r); err != nil {
		return nil, err
	}
	if op == "getAdAward" || op == "watchAllAd" {
		remain := e.Config.Constants.N("TANG_MARKET_AD_COUNT") - Get(r, 9135)
		if remain <= 0 {
			return nil, Deny("tang advertisement daily limit")
		}
		n := int64(1)
		if op == "watchAllAd" {
			if err := e.tangButlerRequire(r, 31); err != nil {
				return nil, err
			}
			n = remain
		}
		items, counts := e.Config.Constants.A("TANG_MARKET_AD_AWARD"), e.Config.Constants.A("TANG_MARKET_AD_AWARD_COUNT")
		if len(items) == 0 || len(items) != len(counts) {
			return nil, Deny("invalid tang advertisement rewards")
		}
		award := NewAward()
		for i := range items {
			amount, err := songFloorProduct(gameconfig.Number(counts[i]), n, 1)
			if err != nil {
				return nil, err
			}
			if err = e.Grant(r, award, gameconfig.Number(items[i]), amount); err != nil {
				return nil, err
			}
		}
		r.Set(9135, Get(r, 9135)+n)
		return award, nil
	}
	if op == "itemSettle" {
		if count <= 0 || count > e.Config.Get("Item", 110247).N("batch_use_limit") {
			return nil, Deny("invalid tang summon count")
		}
		out := &TangMarketSettlement{MateInfoL: []TangMateSettlement{}, MarketInfoL: []any{}}
		people, err := songFloorProduct(count, e.Config.Constants.N("TANG_MARKET_ITEM_ADD_PEOPLE"), 1)
		if err != nil {
			return nil, err
		}
		// Each recruited visitor visits every unlocked shop. The original server's
		// distribution is unknown; this is the documented local simulation policy.
		for _, b := range e.Config.Tables["TangMarket"] {
			id := b.N("tid")
			if Get(r, Key(1135, id)) == 0 {
				continue
			}
			hourly, profit, err := e.tangMarketRates(r, id)
			if err != nil {
				return nil, err
			}
			if hourly <= 0 {
				return nil, Deny("tang shop has no visitor rate")
			}
			money := int64(math.Floor(float64(profit) * float64(people) / float64(hourly)))
			if money < 0 || out.Money > songSafeMax-money || out.People > songSafeMax-people {
				return nil, Deny("tang summon reward overflow")
			}
			out.Money += money
			out.People += people
			out.MarketInfoL = append(out.MarketInfoL, map[string]any{"tid": id, "money": money, "people": people, "time": int64(0)})
		}
		if len(out.MarketInfoL) == 0 {
			return nil, Deny("no tang shop unlocked")
		}
		if err := Spend(r, 110247, count); err != nil {
			return nil, err
		}
		if err := e.Grant(r, NewAward(), 110245, out.Money); err != nil {
			return nil, err
		}
		for _, v := range [][2]int64{{18135, count}, {7135, out.People}, {8135, out.Money}} {
			if err := songCounter(r, v[0], v[1]); err != nil {
				return nil, err
			}
		}
		return out, e.TangMarketRefresh(r)
	}
	fun := map[string]int64{"autoUpgradeBuild": 32, "autoUpgradeMateArt": 33, "autoUpgradeStar": 35}[op]
	if fun == 0 {
		return nil, Deny("unknown tang automatic operation")
	}
	if err := e.tangButlerRequire(r, fun); err != nil {
		return nil, err
	}
	switch op {
	case "autoUpgradeStar":
		from := Get(r, 27135)
		for range e.Config.Tables["TangMarketStar"] {
			if _, err := e.TangMarketFoundation(r, "upgradeStar", 0); err != nil {
				if !IsRefusal(err) {
					return nil, err
				}
				break
			}
		}
		if Get(r, 27135) == from {
			return nil, Deny("no eligible tang star upgrade")
		}
		return map[string]any{"fromStarLv": from, "toStarLv": Get(r, 27135)}, nil
	case "autoUpgradeBuild":
		result := []any{}
		for _, b := range e.Config.Tables["TangMarket"] {
			id := b.N("tid")
			from, pub, train := Get(r, Key(1135, id)), Get(r, Key(2135, id)), Get(r, Key(3135, id))
			for _, upgrade := range []string{"upgradeBuild", "upgradePublicize", "upgradeTrain"} {
				for steps := 0; steps < 2000; steps++ {
					if _, err := e.TangMarketFoundation(r, upgrade, id); err != nil {
						if !IsRefusal(err) {
							return nil, err
						}
						break
					}
				}
			}
			to := Get(r, Key(1135, id))
			p, t := Get(r, Key(2135, id)) > pub, Get(r, Key(3135, id)) > train
			if to != from || p || t {
				result = append(result, map[string]any{"buildTid": id, "fromLv": from, "toLv": to, "publicizeUpgraded": p, "trainUpgraded": t})
			}
		}
		if len(result) == 0 {
			return nil, Deny("no affordable tang upgrade")
		}
		return result, nil
	case "autoUpgradeMateArt":
		result := []int64{}
		for _, m := range e.Config.Tables["Mate"] {
			id := m.N("tid")
			if Get(r, Key(1023, id)) == 0 {
				continue
			}
			changed := false
			for index, skill := range m.A("art_skill") {
				maxLv := e.Config.Get("MateArtSkill", gameconfig.Number(skill)).N("max_level")
				for Get(r, Key(15023, id*10+int64(index))) < maxLv {
					if _, err := e.Mate(r, "upgradeArt", id, int64(index), 1); err != nil {
						if !IsRefusal(err) {
							return nil, err
						}
						break
					}
					changed = true
				}
			}
			if changed {
				result = append(result, id)
			}
		}
		if len(result) == 0 {
			return nil, Deny("no affordable mate art upgrade")
		}
		return result, e.TangMarketRefresh(r)
	}
	return nil, Deny("unknown tang extension")
}
