package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type WarRecordTeam struct {
	Tid     int64 `json:"tid" msgpack:"tid"`
	Power   int64 `json:"power" msgpack:"power"`
	Total   int64 `json:"total" msgpack:"total"`
	Die     int64 `json:"die" msgpack:"die"`
	Left    int64 `json:"left" msgpack:"left"`
	Hurt    int64 `json:"hurt" msgpack:"hurt"`
	TrainLv int64 `json:"trainLv" msgpack:"trainLv"`
}
type WarFightDetail struct {
	OtherRid  int64         `json:"otherRid" msgpack:"otherRid"`
	OtherTeam WarRecordTeam `json:"otherTeam" msgpack:"otherTeam"`
}
type WarCityAttackRecord struct {
	Tid       int64          `json:"tid" msgpack:"tid"`
	Score     int64          `json:"score" msgpack:"score"`
	FightInfo WarFightDetail `json:"fightInfo" msgpack:"fightInfo"`
}
type WarPersonalRecord struct {
	Key    string               `json:"key" msgpack:"-"`
	Time   int64                `json:"timeSec" msgpack:"timeSec"`
	RoleID int64                `json:"myRid" msgpack:"myRid"`
	Win    bool                 `json:"win" msgpack:"win"`
	Team   WarRecordTeam        `json:"myTeam" msgpack:"myTeam"`
	Tid    int64                `json:"tid" msgpack:"tid"`
	Skin   int64                `json:"giantSkin" msgpack:"giantSkin"`
	Attack *WarCityAttackRecord `json:"cityAtk,omitempty" msgpack:"cityAtk,omitempty"`
	Robber *WarRobberRecord     `json:"robber,omitempty" msgpack:"robber,omitempty"`
}
type WarCityContribution struct{ Score, Kill, Die int64 }
type WarCityRecordRank struct {
	RoleID int64   `json:"rid" msgpack:"rid"`
	Score  int64   `json:"score" msgpack:"score"`
	Rank   int64   `json:"rank" msgpack:"rank"`
	Kill   int64   `json:"kill" msgpack:"kill"`
	Die    int64   `json:"die" msgpack:"die"`
	Items  []int64 `json:"itemList" msgpack:"itemList"`
	Counts []int64 `json:"countList" msgpack:"countList"`
}
type WarCityRecord struct {
	Key        string              `json:"key" msgpack:"-"`
	Time       int64               `json:"timeSec" msgpack:"timeSec"`
	City       int64               `json:"cityTid" msgpack:"cityTid"`
	Attack     bool                `json:"atk" msgpack:"atk"`
	Win        bool                `json:"win" msgpack:"win"`
	Enemy      int64               `json:"enemyUnion" msgpack:"enemyUnion"`
	Ranks      []WarCityRecordRank `json:"rankList" msgpack:"rankList"`
	FirstScore int64               `json:"firstAddScore" msgpack:"firstAddScore"`
	First      bool                `json:"firstOccupy" msgpack:"firstOccupy"`
}

func (e *Engine) warRecordFight(r *storage.Role, a *WarAssault, c *WarCityBattle, npc, count, loss, enemyCount, enemyPower int64, win bool) error {
	all, err := readPrivate[[]WarPersonalRecord](r, "war:records")
	if err != nil {
		return err
	}
	key := fmt.Sprintf("%d:%d", a.ID, a.End)
	for _, v := range all {
		if v.Key == key {
			return nil
		}
	}
	tid := a.Stats.Soldier
	if tid == 0 {
		tid = Get(r, Key(2021, a.Kind))
	}
	if e.Config.Get("Soldier", tid) == nil {
		return Deny("battle record soldier missing")
	}
	cfg := e.Config.Get("WarSoldierNpc", npc)
	if cfg == nil || len(cfg.A("soldier_tid_list")) == 0 {
		return Deny("battle record NPC missing")
	}
	otherTid := gameconfig.Number(cfg.A("soldier_tid_list")[0])
	enemyDie := int64(0)
	score := int64(0)
	if win {
		enemyDie = enemyCount
		score = 1
	}
	own := WarRecordTeam{Tid: tid, Power: int64(float64(a.Stats.Power) * (float64(count) / float64(max(int64(1), a.Stats.Count)))), Total: count, Die: min(count, loss), Left: max(int64(0), count-loss), TrainLv: Get(r, Key(59041, a.Kind))}
	other := WarRecordTeam{Tid: otherTid, Power: enemyPower, Total: enemyCount, Die: enemyDie, Left: enemyCount - enemyDie}
	rec := WarPersonalRecord{Key: key, Time: e.Sec(), RoleID: r.ID, Win: win, Team: own, Tid: tid, Attack: &WarCityAttackRecord{Tid: a.City, Score: score, FightInfo: WarFightDetail{OtherTeam: other}}}
	all = append(all, rec)
	limit := int(e.Config.Constants.N("WAR_MY_RECORD"))
	if limit <= 0 {
		return Deny("war record cap missing")
	}
	if len(all) > limit {
		all = all[len(all)-limit:]
	}
	if c.Combatants == nil {
		c.Combatants = map[int64]map[int64]*WarCityContribution{}
	}
	if c.Combatants[a.UnionID] == nil {
		c.Combatants[a.UnionID] = map[int64]*WarCityContribution{}
	}
	v := c.Combatants[a.UnionID][r.ID]
	if v == nil {
		v = &WarCityContribution{}
		c.Combatants[a.UnionID][r.ID] = v
	}
	c.RankEvents = append(c.RankEvents, WarRankEvent{At: e.Sec(), Union: a.UnionID, Role: r.ID, Score: score, Kill: enemyDie, Die: own.Die})
	v.Score += score
	v.Kill += enemyDie
	v.Die += own.Die
	if err := e.warProduceFightLoot(r, key, npc, a.City, enemyDie); err != nil {
		return err
	}
	return writePrivate(r, "war:records", all)
}
func (e *Engine) warRecordCapture(shared *storage.Role, c *WarCityBattle, unionID int64, firstCapture bool) error {
	all, err := readPrivate[map[int64][]WarCityRecord](shared, "war:city-records")
	if err != nil {
		return err
	}
	if all == nil {
		all = map[int64][]WarCityRecord{}
	}
	key := fmt.Sprintf("%d:%d:%d", c.Round, c.City, c.OccupiedAt)
	for _, v := range all[unionID] {
		if v.Key == key {
			return nil
		}
	}
	ranks := []WarCityRecordRank{}
	for rid, v := range c.Combatants[unionID] {
		ranks = append(ranks, WarCityRecordRank{RoleID: rid, Score: v.Score, Kill: v.Kill, Die: v.Die, Items: []int64{}, Counts: []int64{}})
	}
	sort.Slice(ranks, func(i, j int) bool {
		if ranks[i].Score != ranks[j].Score {
			return ranks[i].Score > ranks[j].Score
		}
		return ranks[i].RoleID < ranks[j].RoleID
	})
	for i := range ranks {
		ranks[i].Rank = int64(i + 1)
	}
	all[unionID] = append(all[unionID], WarCityRecord{Key: key, Time: e.Sec(), City: c.City, Attack: true, Win: true, Ranks: ranks, First: firstCapture})
	limit := int(e.Config.Constants.N("WAR_UNION_RECORD"))
	if limit <= 0 {
		return Deny("union record cap missing")
	}
	if len(all[unionID]) > limit {
		all[unionID] = all[unionID][len(all[unionID])-limit:]
	}
	return writePrivate(shared, "war:city-records", all)
}
func (e *Engine) WarRecords(shared, r *storage.Role) (any, error) {
	if Get(r, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(r.ID)
	if g == nil {
		return nil, Deny("actual union membership required")
	}
	if err = e.WarUnionQualification(g); err != nil {
		return nil, err
	}
	own, err := readPrivate[[]WarPersonalRecord](r, "war:records")
	if err != nil {
		return nil, err
	}
	if own == nil {
		own = []WarPersonalRecord{}
	}
	all, err := readPrivate[map[int64][]WarCityRecord](shared, "war:city-records")
	if err != nil {
		return nil, err
	}
	cities := all[g.ID]
	if cities == nil {
		cities = []WarCityRecord{}
	}
	loot, err := WarFightLootRecords(r)
	if err != nil {
		return nil, err
	}
	return map[string]any{"selfRecordL": own, "cityRecordL": cities, "fightAwardRecordL": loot}, nil
}

// WarRobberRecord is the native personal-report variant for WarRobber battles.
type WarRobberRecord struct {
	Tid       int64          `json:"tid" msgpack:"tid"`
	FightInfo WarFightDetail `json:"fightInfo" msgpack:"fightInfo"`
}

// Project the durable result, including older returned armies, without replaying
// combat, costs, rewards or result popups. RecordSaved survives history pruning.
func (e *Engine) warRecordRobber(r *storage.Role, a *warRobberArmy) error {
	if a.RecordSaved || !a.Settled || a.Battle == nil {
		return nil
	}
	if e.Config.Get("WarRobber", a.Robber) == nil || e.Config.Get("Soldier", a.Battle.Own.Tid) == nil {
		return Deny("robber record configuration missing")
	}
	records, err := readPrivate[[]WarPersonalRecord](r, "war:records")
	if err != nil {
		return err
	}
	key := fmt.Sprintf("robber:%d:%d:%d:%d:%d:%d", a.Round, a.UnionID, a.Kind, a.Start, a.End, a.Robber)
	for _, rec := range records {
		if rec.Key == key {
			a.RecordSaved = true
			return nil
		}
	}
	limit := int(e.Config.Constants.N("WAR_MY_RECORD"))
	if limit <= 0 {
		return Deny("war record cap missing")
	}
	records = append(records, WarPersonalRecord{Key: key, Time: a.End, RoleID: r.ID, Win: a.Battle.Win, Team: a.Battle.Own, Tid: a.Battle.Own.Tid, Robber: &WarRobberRecord{Tid: a.Robber, FightInfo: WarFightDetail{OtherTeam: a.Battle.Enemy}}})
	sort.SliceStable(records, func(i, j int) bool { return records[i].Time < records[j].Time })
	if len(records) > limit {
		records = records[len(records)-limit:]
	}
	if err = writePrivate(r, "war:records", records); err != nil {
		return err
	}
	a.RecordSaved = true
	return nil
}
