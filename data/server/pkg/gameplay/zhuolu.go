package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type zhuoluEquip struct {
	ID    int64            `json:"uniqueId" msgpack:"uniqueId"`
	Item  int64            `json:"equipId" msgpack:"equipId"`
	Level int64            `json:"level" msgpack:"level"`
	Base  int64            `json:"baseLevel" msgpack:"baseLevel"`
	Lock  bool             `json:"lock" msgpack:"lock"`
	Param []gameconfig.Row `json:"param" msgpack:"param"`
}
type zhuoluState struct {
	Period, Serial, Level, People, Top, Last, HP, TotalCoin, EnergyAnchor int64
	Equips                                                                map[int64]*zhuoluEquip
	Pos                                                                   map[int64]int64
	Buff                                                                  map[int64]int64
}
type zhuoluMember struct {
	Account    string
	ID, Server int64
	Score      int64
	Data       any
}
type zhuoluWorld struct {
	Period  int64
	Members map[int64]zhuoluMember
}

func ZhuoluWorldAccount(server int64) string { return fmt.Sprintf("\x00system/zhuolu/%d", server) }
func ZhuoluWorldInitial(account string) *storage.Role {
	return &storage.Role{ID: 9000000000856, Account: account, Attributes: map[string]any{}}
}
func (e *Engine) zhuoluState(r *storage.Role) (*zhuoluState, error) {
	s, er := readPrivate[*zhuoluState](r, "zhuolu:v1")
	if er != nil {
		return nil, er
	}
	p, _, _ := e.activityPeriod()
	if s == nil || s.Period != p {
		s = &zhuoluState{Period: p, Level: 1, Top: 0, Last: 1, HP: 100, EnergyAnchor: e.Sec(), Equips: map[int64]*zhuoluEquip{}, Pos: map[int64]int64{}, Buff: map[int64]int64{}}
		for i := int64(0); i < 25; i++ {
			s.Pos[i] = -1
		}
		s.Pos[12] = 0
		if n := Get(r, Key(13005, 167002)); n < 30 {
			if er := e.Grant(r, NewAward(), 167002, 30-n); er != nil {
				return nil, er
			}
		}
	}
	return s, nil
}

// ZhuoluRecoverItem handles the inventory timer without requiring a world write.
func (e *Engine) ZhuoluRecoverItem(r *storage.Role) error {
	if _, err := e.genericDefinition(r, 856); err != nil {
		return err
	}
	s, err := e.zhuoluState(r)
	if err != nil {
		return err
	}
	if err = e.zhuoluRecover(r, s); err != nil {
		return err
	}
	return writePrivate(r, "zhuolu:v1", s)
}

func (e *Engine) zhuoluRecover(r *storage.Role, s *zhuoluState) error {
	now := min(e.Sec(), s.Period+6*86400)
	n := Get(r, Key(13005, 167002))
	if now > s.EnergyAnchor {
		if n >= 30 {
			s.EnergyAnchor = now
		} else if ticks := (now - s.EnergyAnchor) / 1200; ticks > 0 {
			if er := e.Grant(r, NewAward(), 167002, min(30-n, ticks)); er != nil {
				return er
			}
			s.EnergyAnchor += ticks * 1200
		}
	}
	r.Set(Key(4005, 167002), s.EnergyAnchor)
	return nil
}
func zhuoluLevel(s *zhuoluState) {
	for s.Level < 50 && s.People >= s.Level*100 && s.Top >= (s.Level-1)/5 {
		s.Level++
	}
}
func zhuoluEquipList(s *zhuoluState) []*zhuoluEquip {
	out := []*zhuoluEquip{}
	for _, id := range zhuoluKeys(s.Equips) {
		out = append(out, s.Equips[id])
	}
	return out
}
func zhuoluKeys[T any](m map[int64]T) []int64 {
	out := []int64{}
	for id := range m {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
func zhuoluPos(s *zhuoluState) []any {
	out := []any{}
	for i := int64(0); i < 25; i++ {
		out = append(out, map[string]any{"index": i, "uniqueId": s.Pos[i]})
	}
	return out
}
func zhuoluOpenCount(s *zhuoluState) int64 {
	n := int64(0)
	for _, id := range s.Pos {
		if id >= 0 {
			n++
		}
	}
	return n
}
func zhuoluWorn(s *zhuoluState, id int64) int64 {
	for pos, v := range s.Pos {
		if v == id {
			return pos
		}
	}
	return -1
}
func zhuoluTarget(pos, dir int64) int64 {
	x, y := pos%5, pos/5
	switch dir {
	case 1:
		y--
	case 2:
		x++
	case 3:
		y++
	case 4:
		x--
	}
	if x < 0 || x >= 5 || y < 0 || y >= 5 {
		return -1
	}
	return y*5 + x
}
func zhuoluPower(s *zhuoluState) int64 {
	base, adds, percent := map[int64]int64{}, map[int64]int64{}, map[int64]int64{}
	for pos, id := range s.Pos {
		eq := s.Equips[id]
		if eq == nil {
			continue
		}
		cfg := zhuoluWeapon(eq.Item)
		target := zhuoluTarget(pos, cfg.N("effectDirection"))
		switch cfg.N("type") {
		case 1:
			base[pos] = (eq.Level*50*cfg.N("baseAttack") + 999) / 1000
			adds[target] += (eq.Level*50*cfg.N("effectAttack") + 999) / 1000
			if pos == 12 {
				percent[pos] += 100
			}
		case 2:
			percent[target] += (cfg.N("effectAttack")*(1000+(eq.Level-eq.Base)*100) + 999) / 1000
		}
	}
	for pos, n := range base {
		base[pos] = ((n+adds[pos])*(1000+percent[pos]) + 999) / 1000
	}
	for pos, id := range s.Pos {
		eq := s.Equips[id]
		if eq == nil || zhuoluWeapon(eq.Item).N("type") != 3 {
			continue
		}
		cfg := zhuoluWeapon(eq.Item)
		target := zhuoluTarget(pos, cfg.N("effectDirection"))
		if other := s.Equips[s.Pos[target]]; other != nil && zhuoluWeapon(other.Item).N("type") == 1 {
			ratio := cfg.N("effectAttack")
			for _, p := range eq.Param {
				ratio += p.N("value")
			}
			base[pos] = (base[target]*ratio + 999) / 1000
		}
	}
	total := int64(100)
	for _, n := range base {
		total += n
	}
	return total
}
func zhuoluData(s *zhuoluState) map[string]any {
	buff := []any{}
	for id := int64(167009); id <= 167013; id++ {
		buff = append(buff, map[string]any{"buffId": id, "times": s.Buff[id]})
	}
	return map[string]any{"tribeLevel": s.Level, "topTreeLevel": s.Top, "attack": zhuoluPower(s), "lastLevel": s.Last, "lastHp": s.HP, "people": s.People, "rank": 0, "pos": zhuoluPos(s), "buff": buff}
}
func (e *Engine) zhuoluProject(r *storage.Role, s *zhuoluState) error {
	for k, v := range map[int64]int64{7305: s.TotalCoin, 10305: s.Level, 11305: s.Top, 12305: zhuoluPower(s), 13305: s.Last, 14305: s.HP, 15305: s.People} {
		r.Set(k, v)
	}
	for pos, id := range s.Pos {
		r.Set(Key(16305, pos), id)
	}
	for id := int64(167009); id <= 167013; id++ {
		r.Set(Key(9305, id), s.Buff[id])
	}
	p, er := e.activityProgress(r, 856)
	if er != nil {
		return er
	}
	p.Joined = true
	p.Score = s.Top
	p.Progress[1] = s.Level
	p.Progress[2] = s.Top
	p.Progress[3] = s.Top
	return writePrivate(r, "activity:856", p)
}
func (e *Engine) ZhuoluProject(r *storage.Role) error {
	p, _, _ := e.activityPeriod()
	last, er := readPrivate[int64](r, "zhuolu-project-period")
	if er != nil {
		return er
	}
	if last == p {
		return nil
	}
	for _, id := range []int64{7305, 8305, 10305, 11305, 12305, 13305, 14305, 15305} {
		r.Set(id, 0)
	}
	for i := int64(0); i < 25; i++ {
		r.Set(Key(16305, i), -1)
	}
	for i := int64(167009); i <= 167013; i++ {
		r.Set(Key(9305, i), 0)
	}
	return writePrivate(r, "zhuolu-project-period", p)
}
func (e *Engine) ZhuoluUISetting(r *storage.Role, id, value int64) error {
	if _, er := e.genericDefinition(r, 856); er != nil {
		return er
	}
	if id == 6305 {
		if value != 0 && value != 856 {
			return Deny("unknown Zhuolu acknowledgement")
		}
		r.Set(id, value)
		return nil
	}
	if id < 1305 || id > 5305 || id%1000 != 305 || value < 0 || value > 1 {
		return Deny("invalid Zhuolu preference")
	}
	if value == 1 && (id == 3305 && Get(r, 10305) < 3 || id == 4305 && Get(r, 11305) < 3) {
		return Deny("animation skip locked")
	}
	r.Set(id, value != 0)
	return nil
}
func (e *Engine) Zhuolu(w, r *storage.Role, op string, a gameconfig.Row) (any, error) {
	if _, er := e.genericDefinition(r, 856); er != nil {
		return nil, er
	}
	if er := e.ZhuoluProject(r); er != nil {
		return nil, er
	}
	s, er := e.zhuoluState(r)
	if er != nil {
		return nil, er
	}
	world, er := readPrivate[*zhuoluWorld](w, "zhuolu-world:v1")
	if er != nil {
		return nil, er
	}
	if world == nil || world.Period != s.Period {
		world = &zhuoluWorld{Period: s.Period, Members: map[int64]zhuoluMember{}}
	}
	if _, ok := world.Members[r.ID]; !ok && len(world.Members) >= 1000 {
		return nil, Deny("Zhuolu capacity reached")
	}
	if !e.activityOpen() && op != "getUserData" && op != "seeRankEquip" {
		return nil, Deny("Zhuolu settled")
	}
	if er := e.zhuoluRecover(r, s); er != nil {
		return nil, er
	}
	award := NewAward()
	grant := func(id, n int64) error {
		if id == 167003 {
			s.TotalCoin += n
		}
		return e.Grant(r, award, id, n)
	}
	out := any(map[string]any{})
	eq := s.Equips[a.N("uniqueId")]
	switch op {
	case "getUserData":
		out = map[string]any{"equip": zhuoluEquipList(s), "userData": zhuoluData(s)}
	case "recruit":
		if len(s.Equips) >= 100 {
			return nil, Deny("equipment bag full")
		}
		if er := Spend(r, 167002, 2); er != nil {
			return nil, er
		}
		lv := s.Level
		rate := 1000 + max(int64(0), s.Top-1)*50
		people := (lv*10*rate + 999) / 1000
		gold := people
		if s.Buff[167009] > 0 {
			gold = (gold*1200 + 999) / 1000
			s.Buff[167009]--
		}
		if er := grant(167003, gold); er != nil {
			return nil, er
		}
		if er := grant(167015, 2); er != nil {
			return nil, er
		}
		weights := append([]int64(nil), zhuoluEquipment.TypeWeights...)
		for i := range weights {
			rows, _ := zhuoluEquipmentCandidates(int64(i+1), lv)
			if len(rows) == 0 || i == 2 && s.Top < 5 {
				weights[i] = 0
			}
		}
		if s.Buff[167011] > 0 {
			weights[0] += 20
			s.Buff[167011]--
		}
		if s.Buff[167012] > 0 && lv >= 3 {
			weights[1] += 30
			s.Buff[167012]--
		}
		pick, er := bookRoll(weights)
		if er != nil {
			return nil, er
		}
		candidates, itemWeights := zhuoluEquipmentCandidates(int64(pick+1), lv)
		selected, er := bookRoll(itemWeights)
		if er != nil {
			return nil, er
		}
		s.Serial++
		item := candidates[selected].N("id")
		fresh := &zhuoluEquip{ID: s.Serial, Item: item, Level: lv, Base: lv, Param: []gameconfig.Row{}}
		if pick == 2 {
			fresh.Param = []gameconfig.Row{{"type": int64(1), "value": int64(0)}}
		}
		owned := false
		if pick > 0 {
			for _, old := range s.Equips {
				if old.Item == item {
					owned = true
					break
				}
			}
		}
		if owned {
			fresh.ID = 0
			duplicate := int64(167014)
			if pick == 1 {
				duplicate = item
			}
			if er := grant(duplicate, 1); er != nil {
				return nil, er
			}
		} else {
			s.Equips[s.Serial] = fresh
		}
		mat, er := bookRoll([]int64{1, 1, 1, 1, 1})
		if er != nil {
			return nil, er
		}
		matCount := int64(1)
		if s.Buff[167013] > 0 {
			matCount = 2
			s.Buff[167013]--
		}
		if er := grant(167004+int64(mat), matCount); er != nil {
			return nil, er
		}
		s.People += people
		zhuoluLevel(s)
		raw := NewAward()
		for i, key := range award.IDs {
			id := key / 100000
			if id != 167015 {
				raw.IDs = append(raw.IDs, id)
				raw.Counts = append(raw.Counts, award.Counts[i])
			}
		}
		out = map[string]any{"equip": zhuoluEquipList(s), "userData": zhuoluData(s), "people": people, "score": int64(2), "reward": []any{map[string]any{"equip": []*zhuoluEquip{fresh}, "reward": raw}}}
	case "openPos":
		pos := a.N("index")
		if pos < 0 || pos >= 25 || s.Pos[pos] >= 0 {
			return nil, Deny("position unavailable")
		}
		near := false
		for _, dir := range []int64{1, 2, 3, 4} {
			p := zhuoluTarget(pos, dir)
			if p >= 0 && s.Pos[p] >= 0 {
				near = true
			}
		}
		if !near {
			return nil, Deny("position must connect to army")
		}
		cost := min(zhuoluOpenCount(s)*20, int64(100))
		if er := Spend(r, 167003, cost); er != nil {
			return nil, er
		}
		s.Pos[pos] = 0
		out = map[string]any{"pos": zhuoluPos(s), "userData": zhuoluData(s)}
	case "wearEquip":
		pos := a.N("index")
		if a.N("uniqueId") == 0 {
			if pos < 0 || pos >= 25 || s.Pos[pos] <= 0 {
				return nil, Deny("no deployed equipment")
			}
			s.Pos[pos] = 0
			out = map[string]any{"userData": zhuoluData(s)}
			break
		}
		if eq == nil || pos < 0 || pos >= 25 || s.Pos[pos] < 0 {
			return nil, Deny("equipment or position unavailable")
		}
		typ := zhuoluWeapon(eq.Item).N("type")
		if typ > 1 {
			n := int64(0)
			for at, id := range s.Pos {
				if other := s.Equips[id]; other != nil && at != pos && id != eq.ID && zhuoluWeapon(other.Item).N("type") == typ {
					n++
				}
			}
			open := zhuoluOpenCount(s)
			cap := int64(0)
			if typ == 2 {
				if open >= 2 {
					cap = 1
				}
				if open >= 5 {
					cap = 2
				}
				if open >= 10 {
					cap = 3
				}
			} else {
				if open >= 3 {
					cap = 1
				}
				if open >= 10 {
					cap = 2
				}
			}
			if n >= cap {
				return nil, Deny("special equipment capacity locked")
			}
		}
		if old := zhuoluWorn(s, eq.ID); old >= 0 {
			s.Pos[old] = 0
		}
		s.Pos[pos] = eq.ID
		out = map[string]any{"userData": zhuoluData(s)}
	case "lockEquip":
		if eq == nil {
			return nil, Deny("equipment unavailable")
		}
		eq.Lock = a.B("lock")
		out = map[string]any{"equip": eq}
	case "recycleEquip":
		ids := a.A("uniqueId")
		if len(ids) == 0 || len(ids) > 100 {
			return nil, Deny("invalid recycle list")
		}
		seen := map[int64]bool{}
		for _, v := range ids {
			id := gameconfig.Number(v)
			eq := s.Equips[id]
			if seen[id] || eq == nil || eq.Lock || zhuoluWorn(s, id) >= 0 || zhuoluWeapon(eq.Item).N("type") != 1 {
				return nil, Deny("equipment cannot be recycled")
			}
			seen[id] = true
			refund := eq.Base * 5
			for lv := eq.Base; lv < eq.Level; lv++ {
				factor := []int64{1000, 1500, 2000}[min(lv-eq.Base, int64(2))]
				refund += ((lv+1)*10*factor + 999) / 1000
			}
			if er := grant(167003, refund); er != nil {
				return nil, er
			}
			delete(s.Equips, id)
		}
		out = map[string]any{"equip": zhuoluEquipList(s), "award": award}
	case "upgradeEquip":
		if eq == nil {
			return nil, Deny("equipment unavailable")
		}
		typ := zhuoluWeapon(eq.Item).N("type")
		if typ == 1 {
			delta := eq.Level - eq.Base
			if delta >= 10 || eq.Level >= 60 {
				return nil, Deny("hero upgrade capped")
			}
			factor := []int64{1000, 1500, 2000}[min(delta, int64(2))]
			if er := Spend(r, 167003, ((eq.Level+1)*10*factor+999)/1000); er != nil {
				return nil, er
			}
			eq.Level++
		} else if typ == 2 {
			delta := eq.Level - eq.Base
			if delta >= 5 {
				return nil, Deny("beast upgrade capped")
			}
			need := delta + 1
			if er := Spend(r, eq.Item, need); er != nil {
				return nil, er
			}
			eq.Level++
		} else {
			return nil, Deny("god equipment uses cleansing")
		}
		out = map[string]any{"equip": eq, "userData": zhuoluData(s)}
	case "equipClear":
		if eq == nil || zhuoluWeapon(eq.Item).N("type") != 3 {
			return nil, Deny("only god equipment can be cleansed")
		}
		slot := len(eq.Param) - 1
		cap := int64(100)
		if slot == 1 {
			cap = 200
		}
		if eq.Param[slot].N("value") >= cap {
			if slot == 1 {
				return nil, Deny("god cleansing capped")
			}
			eq.Param = append(eq.Param, gameconfig.Row{"type": int64(1), "value": int64(0)})
			slot = 1
			cap = 200
		}
		if er := Spend(r, 167014, int64(slot+1)); er != nil {
			return nil, er
		}
		eq.Param[slot]["value"] = min(cap, eq.Param[slot].N("value")+25)
		if slot == 0 && eq.Param[slot].N("value") == cap {
			eq.Param = append(eq.Param, gameconfig.Row{"type": int64(1), "value": int64(0)})
		}
		out = map[string]any{"equip": eq, "userData": zhuoluData(s)}
	case "resetPos":
		if zhuoluOpenCount(s) <= 1 {
			return nil, Deny("no expanded formation")
		}
		if er := Spend(r, 101000, 5); er != nil {
			return nil, er
		}
		refund := int64(0)
		for n := int64(1); n < zhuoluOpenCount(s); n++ {
			refund += min(n*20, int64(100))
		}
		for p := range s.Pos {
			s.Pos[p] = -1
		}
		s.Pos[12] = 0
		if er := grant(167003, refund); er != nil {
			return nil, er
		}
		out = map[string]any{"pos": zhuoluPos(s), "userData": zhuoluData(s), "award": award}
	case "makeBuffItem":
		id := a.N("itemId")
		if id < 167009 || id > 167013 || s.Top < 3 {
			return nil, Deny("elixir crafting locked")
		}
		if er := Spend(r, id-5, 2); er != nil {
			return nil, er
		}
		if er := grant(id, 1); er != nil {
			return nil, er
		}
		out = map[string]any{"award": award}
	case "useItem":
		id, n := a.N("itemId"), a.N("count")
		if n < 1 || n > 100 {
			return nil, Deny("invalid item count")
		}
		if id == 167001 {
			if er := Spend(r, id, n); er != nil {
				return nil, er
			}
			if er := grant(167002, n*2); er != nil {
				return nil, er
			}
		} else {
			if id < 167009 || id > 167013 || s.Top < 3 || s.Buff[id]+n*3 > 300 {
				return nil, Deny("elixir use unavailable")
			}
			if er := Spend(r, id, n); er != nil {
				return nil, er
			}
			s.Buff[id] += n * 3
		}
		out = map[string]any{"userData": zhuoluData(s), "award": award}
	case "crusade":
		worn := false
		for _, id := range s.Pos {
			if id > 0 {
				worn = true
			}
		}
		if !worn {
			return nil, Deny("deploy equipment before crusade")
		}
		damage := zhuoluPower(s)
		if s.Buff[167010] > 0 {
			damage = (damage*1200 + 999) / 1000
			s.Buff[167010]--
		}
		left := damage
		level := int64(1)
		for level < 100 && left >= level*100 {
			left -= level * 100
			level++
		}
		s.Last = level
		s.HP = max(int64(0), level*100-left)
		if level-1 > s.Top {
			for lv := s.Top + 1; lv < level; lv++ {
				if er := grant(167003, 10); er != nil {
					return nil, er
				}
				if er := grant(167015, 5); er != nil {
					return nil, er
				}
				if lv%3 == 0 {
					if er := grant(167014, 1); er != nil {
						return nil, er
					}
				}
			}
			s.Top = level - 1
		}
		zhuoluLevel(s)
		out = map[string]any{"userData": zhuoluData(s), "damage": damage, "awardData": award}
	case "seeRankEquip":
		if a.N("serverId") != Get(r, 1061) {
			return nil, Deny("ranked server unavailable")
		}
		target := world.Members[a.N("userId")]
		if a.N("userId") == r.ID {
			out = map[string]any{"equip": zhuoluEquipList(s), "pos": zhuoluPos(s)}
		} else {
			if target.Account == "" || target.Server != a.N("serverId") || target.Server != Get(r, 1061) {
				return nil, Deny("ranked equipment unavailable")
			}
			out = target.Data
		}
	default:
		return nil, Deny("unknown Zhuolu operation")
	}
	if er := e.zhuoluProject(r, s); er != nil {
		return nil, er
	}
	if er := writePrivate(r, "zhuolu:v1", s); er != nil {
		return nil, er
	}
	world.Members[r.ID] = zhuoluMember{Account: r.Account, ID: r.ID, Server: Get(r, 1061), Score: s.Top, Data: map[string]any{"equip": zhuoluEquipList(s), "pos": zhuoluPos(s)}}
	rank := int64(0)
	if s.Top > 0 {
		rank = 1
		for id, member := range world.Members {
			if id != r.ID && (member.Score > s.Top || member.Score == s.Top && id < r.ID) {
				rank++
			}
		}
	}
	r.Set(18305, rank)
	if obj, ok := out.(map[string]any); ok {
		if data, ok := obj["userData"].(map[string]any); ok {
			data["rank"] = rank
		}
	}
	if er := writePrivate(w, "zhuolu-world:v1", world); er != nil {
		return nil, er
	}
	return out, nil
}
