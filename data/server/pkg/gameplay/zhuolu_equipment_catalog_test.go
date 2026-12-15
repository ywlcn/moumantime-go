package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestZhuoluEquipmentCatalogProductionAndNativePower(t *testing.T) {
	e, w, r := zhuoluFixture(t)
	original := zhuoluEquipment
	defer func() { zhuoluEquipment = original }()
	if len(original.Weapons) != 43 {
		t.Fatal("incomplete equipment catalog")
	}
	cases := []any{}
	for _, row := range original.Weapons {
		id, kind := row.N("id"), row.N("type")
		if e.Config.Get("Item", id) == nil {
			t.Fatal("missing native item", id)
		}
		// Force each eligible catalog row through the actual recruit operation.
		zhuoluEquipment.Weapons = []gameconfig.Row{row}
		s, err := e.zhuoluState(r)
		if err != nil {
			t.Fatal(err)
		}
		s.Level, s.Top, s.Equips = 50, 100, map[int64]*zhuoluEquip{}
		for pos := range s.Pos {
			s.Pos[pos] = -1
		}
		s.Pos[12] = 0
		if err = writePrivate(r, "zhuolu:v1", s); err != nil {
			t.Fatal(err)
		}
		r.Set(Key(13005, 167002), 100)
		if _, err = e.Zhuolu(w, r, "recruit", nil); err != nil {
			t.Fatal(id, err)
		}
		s, err = e.zhuoluState(r)
		if err != nil || s.Equips[s.Serial] == nil || s.Equips[s.Serial].Item != id || Get(r, Key(13005, 167002)) != 98 {
			t.Fatal("recruit bypassed catalog", id, err)
		}
		if kind == 2 {
			before := Get(r, Key(13005, id))
			if _, err = e.Zhuolu(w, r, "recruit", nil); err != nil || Get(r, Key(13005, id)) != before+1 {
				t.Fatal("duplicate beast material", id, err)
			}
		}
		zhuoluEquipment = original
		equip := &zhuoluEquip{ID: 1, Item: id, Level: 25, Base: 20, Param: []gameconfig.Row{{"type": int64(1), "value": int64(37)}}}
		state := &zhuoluState{Equips: map[int64]*zhuoluEquip{1: equip}, Pos: map[int64]int64{12: 1}}
		if kind > 1 {
			state.Equips[2] = &zhuoluEquip{ID: 2, Item: 167100, Level: 20, Base: 20, Param: []gameconfig.Row{}}
			state.Pos[zhuoluTarget(12, row.N("effectDirection"))] = 2
		}
		cases = append(cases, map[string]any{"equipment": state.Equips, "positions": state.Pos, "power": zhuoluPower(state)})
	}
	for level := int64(1); level <= 50; level++ {
		rows, weights := zhuoluEquipmentCandidates(1, level)
		if len(rows) == 0 || len(rows) != len(weights) {
			t.Fatal("missing level drop", level)
		}
	}
	if rows, _ := zhuoluEquipmentCandidates(1, 1); len(rows) != 1 || rows[0].N("id") != 167100 {
		t.Fatal("initial equipment changed")
	}
	if file := os.Getenv("ZHUOLU_EQUIPMENT_FIXTURE"); file != "" {
		b, err := json.Marshal(map[string]any{"weapons": zhuoluWeapons(), "cases": cases})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
