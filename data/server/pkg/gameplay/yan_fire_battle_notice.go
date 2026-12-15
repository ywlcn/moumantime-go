package gameplay

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type YanFireBattleNotice struct {
	World  string
	Period int64
	Code   int
	Since  int64
}

func (n *YanFireBattleNotice) SharedAccount() string { return n.World }
func (n *YanFireBattleNotice) Refresh(shared *storage.Role) (int, any, error) {
	b, err := readPrivate[*YanFireBattle](shared, yanFireBattleKey)
	if err != nil {
		return 0, nil, err
	}
	if b == nil || b.Period != n.Period {
		return 0, nil, nil
	}
	if n.Code == 2292005 {
		ids := []int64{}
		for id := range b.Tiles {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		list := []any{}
		for _, id := range ids {
			list = append(list, map[string]any{"tileTid": id, "inFight": b.Tiles[id].InFight})
		}
		return n.Code, map[string]any{"tileStateList": list}, nil
	}
	if n.Code == 2292001 {
		changes := map[int64]map[string]any{}
		if b.Combat != nil {
			for _, record := range b.Combat.Cities {
				if gameconfig.Number(record["seq"]) <= n.Since {
					continue
				}
				id := gameconfig.Number(record["city"])
				old := gameconfig.Number(record["oldCamp"])
				if tile := b.Tiles[id]; tile != nil && old != tile.Camp {
					changes[id] = map[string]any{"tileTid": id, "oldCamp": old, "newCamp": tile.Camp}
				}
			}
		}
		ids := []int64{}
		for id := range changes {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		list := []any{}
		for _, id := range ids {
			list = append(list, changes[id])
		}
		if len(list) == 0 {
			return 0, nil, nil
		}
		return n.Code, map[string]any{"changeTileList": list}, nil
	}
	list := []*YanFireTeam{}
	for _, p := range b.Players {
		for _, team := range p.Teams {
			list = append(list, team)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].TeamID < list[j].TeamID })
	return 2292003, map[string]any{"changeList": list}, nil
}
func YanFireBattleRecipients(shared *storage.Role) ([]string, *YanFireBattleNotice, error) {
	b, err := readPrivate[*YanFireBattle](shared, yanFireBattleKey)
	if err != nil {
		return nil, nil, err
	}
	if b == nil {
		return nil, nil, nil
	}
	accounts := []string{}
	for account, p := range b.Players {
		if p.Entered > 0 {
			accounts = append(accounts, account)
		}
	}
	sort.Strings(accounts)
	return accounts, &YanFireBattleNotice{World: shared.Account, Period: b.Period}, nil
}

type YanFireBattleVersion struct {
	Sequence      int64
	Teams, States string
}

func YanFireBattleRevision(shared *storage.Role) (YanFireBattleVersion, error) {
	v := YanFireBattleVersion{}
	b, err := readPrivate[*YanFireBattle](shared, yanFireBattleKey)
	if err != nil || b == nil {
		return v, err
	}
	if b.Combat != nil {
		v.Sequence = b.Combat.Sequence
	}
	for _, code := range []int{2292003, 2292005} {
		n := &YanFireBattleNotice{World: shared.Account, Period: b.Period, Code: code}
		_, data, err := n.Refresh(shared)
		if err != nil {
			return v, err
		}
		raw, err := json.Marshal(data)
		if err != nil {
			return v, err
		}
		hash := fmt.Sprintf("%x", sha256.Sum256(raw))
		if code == 2292003 {
			v.Teams = hash
		} else {
			v.States = hash
		}
	}
	return v, nil
}
