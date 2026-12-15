package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func treasureTestEngine(t *testing.T) *Engine {
	t.Helper()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	// This helper checks the production loader, rather than hiding missing tables.
	for _, table := range []string{"Treasure", "TreasureBuild", "TreasureQuality", "TreasureStarUp", "TreasurePropSlot", "TreasurePropPool", "TreasurePropItem", "TreasureEffectItem", "TreasureCombine", "TreasureCombineLv"} {
		if len(cfg.Tables[table]) == 0 {
			t.Fatalf("production loader missing %s", table)
		}
	}
	return &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1800000000, 0) }}
}
func treasureTestRole(e *Engine) *storage.Role {
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(3061, e.Sec()-365*86400)
	for _, id := range []int64{5103, 5106, 5107, 5108} {
		r.Set(Key(2004, id), 1)
	}
	return r
}
func treasureSeed(e *Engine, r *storage.Role, tid, count int64) ([]TreasureInfo, error) {
	s, err := treasureRead(r)
	if err != nil {
		return nil, err
	}
	out := []TreasureInfo{}
	for i := int64(0); i < count; i++ {
		v, err := e.treasureCreate(r, &s, tid)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, writePrivate(r, TreasureKey, s)
}
func TestTreasureEquipmentLifecycleAndEffects(t *testing.T) {
	e := treasureTestEngine(t)
	r := treasureTestRole(e)
	items, err := treasureSeed(e, r, 136001, 6)
	if err != nil {
		t.Fatal(err)
	}
	id := items[0].ID
	giant := int64(102001)
	r.Set(Key(1022, giant), 1)
	worn, err := e.TreasureWearEquipment(r, []TreasureWear{{id, giant}})
	if err != nil || len(worn) != 1 || Get(r, Key(40022, giant)) != id {
		t.Fatal(worn, err)
	}
	before := map[[2]int64]int64{}
	if err := e.TreasureEffects(r, func(effect, arg, value int64) error { before[[2]int64{effect, arg}] += value; return nil }); err != nil || len(before) < 3 {
		t.Fatal("effects", before, err)
	}
	r.Set(Key(13005, 110250), 20)
	preview, err := e.TreasureRefine(r, id, 1, false)
	if err != nil || preview.PropMap[1].TempEffectID == 0 || Get(r, Key(13005, 110250)) != 10 {
		t.Fatal(preview, err)
	}
	after := map[[2]int64]int64{}
	if err := e.TreasureEffects(r, func(effect, arg, value int64) error { after[[2]int64{effect, arg}] += value; return nil }); err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("preview applied before confirm", err)
	}
	confirmed, err := e.TreasureRefine(r, id, 1, true)
	if err != nil || confirmed.PropMap[1].EffectID != preview.PropMap[1].TempEffectID || confirmed.PropMap[1].Value != preview.PropMap[1].TempValue || confirmed.PropMap[1].TempEffectID != 0 {
		t.Fatal(confirmed, err)
	}
	if _, err := e.TreasureRefine(r, id, 1, true); err == nil {
		t.Fatal("duplicate preview accepted")
	}
	if _, err := e.TreasureRefine(r, id, 2, false); err == nil {
		t.Fatal("locked slot accepted")
	}
	materials := []int64{items[1].ID, items[2].ID, items[3].ID, items[4].ID}
	star, err := e.TreasureStarUp(r, id, materials, 0)
	if err != nil || star.Star != 1 {
		t.Fatal(star, err)
	}
	r.Set(Key(13005, 101000), 500)
	inherit, err := e.TreasureInherit(r, id, items[5].ID)
	if err != nil || inherit[0].Star != 0 || inherit[1].Star != 1 || Get(r, Key(13005, 101000)) != 0 {
		t.Fatal(inherit, err)
	}
	off, err := e.TreasureTakeOff(r, giant)
	if err != nil || off.ID != id || off.GiantID != 0 || Get(r, Key(40022, giant)) != 0 {
		t.Fatal(off, err)
	}
	aw, err := e.TreasureDiscompose(r, []int64{items[5].ID}, false)
	if err != nil || len(aw.Counts) != 1 || aw.Counts[0] != 25 {
		t.Fatal("star equivalent recycling", aw, err)
	}
	if _, err := e.TreasureDiscompose(r, []int64{items[5].ID}, false); err == nil {
		t.Fatal("duplicate recycle accepted")
	}
	combo := e.Config.Get("TreasureCombine", 101)
	for _, raw := range combo.A("treasures") {
		r.Set(Key(15143, gameconfig.Number(raw)), 1)
	}
	if err := e.TreasureUpgradeCombine(r, 101); err != nil || Get(r, Key(14143, 101)) != 1 {
		t.Fatal(err)
	}
	if err := e.TreasureUpgradeCombine(r, 101); err == nil {
		t.Fatal("combination upgraded without collection")
	}
}
func TestTreasureDrawForgeSmeltAndUnsupportedEffects(t *testing.T) {
	e := treasureTestEngine(t)
	r := treasureTestRole(e)
	r.Set(Key(13005, 110251), 100)
	r.Set(3143, 30)
	draw, err := e.TreasureDrawEquipment(r, "forge", 110251, 2, false, true)
	if err != nil || len(draw.TreasureInfoList) != 2 || Get(r, Key(13005, 110251)) != 0 {
		t.Fatal(draw, err)
	}
	// Guarantee forces quality >=5 on the 100th luck draw.
	s, _ := treasureRead(r)
	s.Day = (e.Sec() + 28800) / 86400
	if err := writePrivate(r, TreasureKey, s); err != nil {
		t.Fatal(err)
	}
	r.Set(4143, 99)
	r.Set(Key(13005, 110221), 1)
	draw, err = e.TreasureDrawEquipment(r, "grub", 0, 1, false, false)
	if err != nil || e.Config.Get("Treasure", draw.TreasureInfoList[0].Tid).N("quality") < 5 || Get(r, 4143) != 0 {
		t.Fatal("pity", draw, err)
	}
	for i := 0; i < 2; i++ {
		if _, err := e.TreasureDrawEquipment(r, "grub", 0, 1, true, false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.TreasureDrawEquipment(r, "grub", 0, 1, true, false); err == nil {
		t.Fatal("ad limit bypass")
	}
	items, err := treasureSeed(e, r, 136021, 2)
	if err != nil {
		t.Fatal(err)
	}
	aw, err := e.TreasureDiscompose(r, []int64{items[0].ID}, true)
	if err != nil || len(aw.Counts) != 1 || aw.Counts[0] != 1 || Get(r, Key(13005, 110601)) != 1 {
		t.Fatal(aw, err)
	}
	r.Set(Key(22143, items[1].ID), true)
	if _, err := e.TreasureDiscompose(r, []int64{items[1].ID}, true); err == nil {
		t.Fatal("locked treasure recycled")
	}
	s, _ = treasureRead(r)
	item := s.Items[items[1].ID]
	item.SpecialEffectMap = map[int64]TreasureSpecial{1: {SpecialEffectID: 11}}
	s.Items[item.ID] = item
	if err := writePrivate(r, TreasureKey, s); err != nil {
		t.Fatal(err)
	}
	r.Set(Key(1022, 102001), 1)
	if _, err := e.TreasureWearEquipment(r, []TreasureWear{{item.ID, 102001}}); err == nil {
		t.Fatal("unsupported FightEffect silently dropped")
	}
	r.Set(Key(13005, 110255), 1)
	r.Set(Key(13005, 110253), 300)
	r.Set(Key(19143, 136041), 4)
	red, err := e.TreasureDrawEquipment(r, "forge", 110255, 1, false, false)
	if err != nil || len(red.TreasureInfoList) != 1 || !e.Config.Get("TreasureEffectItem", red.TreasureInfoList[0].SpecialEffectMap[1].SpecialEffectID).B("exclusive") || Get(r, Key(19143, 136041)) != 5 {
		t.Fatal("red fifth forge guarantee", red, err)
	}
}

func TestTreasureConfiguredEffectsAndRefineGuarantee(t *testing.T) {
	e := treasureTestEngine(t)
	for _, row := range e.Config.Tables["Treasure"] {
		for _, special := range e.Config.Tables["TreasureEffectItem"] {
			if special.N("pool") != row.N("effectPool") || len(special.A("fight_extra_effects")) != 0 {
				continue
			}
			r := treasureTestRole(e)
			giant := int64(102001)
			if special.N("giantId") > 0 {
				giant = special.N("giantId")
			}
			r.Set(Key(40022, giant), 1)
			item := TreasureInfo{ID: 1, Tid: row.N("tid"), Star: 10, GiantID: giant, PropMap: map[int64]TreasureProp{}, SpecialEffectMap: map[int64]TreasureSpecial{1: {SpecialEffectID: special.N("tid")}}}
			if err := writePrivate(r, TreasureKey, treasureState{Items: map[int64]TreasureInfo{1: item}}); err != nil {
				t.Fatal(err)
			}
			if _, err := e.TreasurePower(r); err != nil {
				t.Fatalf("treasure %d effect %d: %v", item.Tid, special.N("tid"), err)
			}
		}
	}
	r := treasureTestRole(e)
	items, err := treasureSeed(e, r, 136001, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Set(Key(13005, 110250), 1000)
	preview, err := e.TreasureRefine(r, items[0].ID, 1, false)
	if err != nil || preview.PropGuaranteeCnt != 1 || preview.PropMap[1].TempEffectID != 10101 || preview.PropMap[1].TempValue != 20 {
		t.Fatal("cfg first refinement", preview, err)
	}
	s, _ := treasureRead(r)
	item := s.Items[items[0].ID]
	item.PropGuaranteeCnt = 99
	s.Items[item.ID] = item
	if err := writePrivate(r, TreasureKey, s); err != nil {
		t.Fatal(err)
	}
	preview, err = e.TreasureRefine(r, item.ID, 1, false)
	if err != nil || preview.PropGuaranteeCnt != 100 || e.Config.Get("TreasurePropItem", preview.PropMap[1].TempEffectID).N("quality") < 4 {
		t.Fatal("quality guarantee", preview, err)
	}
}
func TestTreasureAtomicConcurrentDebitRollbackAndReopen(t *testing.T) {
	e := treasureTestEngine(t)
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	account := fmt.Sprintf("treasure-test-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := treasureTestRole(e)
		r.ID = time.Now().UnixNano() % 1000000000000
		r.Account = account
		r.Set(Key(13005, 110251), 50)
		return r
	}
	if _, err := a.LoadOrCreate(account, initial); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := s.Transaction(account, initial, func(r *storage.Role) error {
				_, err := e.TreasureDrawEquipment(r, "forge", 110251, 1, false, false)
				return err
			})
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("concurrent forge success=%d", success)
	}
	r, err := a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := e.TreasureSnapshot(r)
	if err != nil || len(snapshot) != 1 || Get(r, Key(13005, 110251)) != 0 || Get(r, 7143) != 1 {
		t.Fatal(snapshot, err)
	}
	before, _ := json.Marshal(r)
	sentinel := errors.New("injected precommit failure")
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(Key(13005, 110251), 50)
		if _, err := e.TreasureDrawEquipment(r, "forge", 110251, 1, false, false); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	reopened, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(reopened)
	if string(before) != string(after) {
		t.Fatal("failed transaction leaked into reopened durable state")
	}
	// Complete a real mutation after refusal to prove storage remains usable.
	_, err = c.Transaction(account, initial, func(r *storage.Role) error {
		_, err := e.TreasureDiscompose(r, []int64{snapshot[0].ID}, false)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
