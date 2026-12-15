package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
)

const ZhuoluActivityID int64 = 856

func zhuoluWeapon(id int64) gameconfig.Row {
	for _, r := range zhuoluWeapons() {
		if r.N("id") == id {
			return r
		}
	}
	return nil
}
func zhuoluDefinition() ActivityDefinition {
	return activityDefinitionByID(856)
}
func decorateZhuolu(detail map[string]any) {
	dc := detail["detailConfig"].(map[string]any)
	cc := dc["commonConfig"].(map[string]any)
	params := []any{}
	for _, v := range [][2]string{
		{"EXCHANGE_SCORE_ITEM_ID", "167015"}, {"FELLING_TREES_GOLD_ITEM_ID", "167003"}, {"FELLING_TREES_ENERGY_ITEM_ID", "167002"}, {"FELLING_TREES_ENERGY_SCORE", "1"}, {"FELLING_TREES_INIT_ATTACK", "100"}, {"FELLING_TREES_DEFAULT_PANEL", "0,0,0,0,0|0,0,0,0,0|0,0,1,0,0|0,0,0,0,0|0,0,0,0,0"}, {"FELLING_TREES_WEAPON_LEVEL_PERIOD", "1"}, {"FELLING_TREES_WEAPON_FLOAT_WEIGHT", "0;100"}, {"FELLING_TREES_WEAPON_MIN_MAX_LEVEL", "1;50"}, {"FELLING_TREES_WEAPON_FIRST_BASE_QUALITY", "2"}, {"FELLING_TREES_WEAPON_LEVEL_TO_STAR", "1"}, {"FELLING_TREES_UNLOCK_EQUIP_GRID", "20;40;60;80;100"}, {"FELLING_TREES_UNLOCK_SPIRIT_BEAD_NUM", "1;0|2;1|5;2|10;3"}, {"FELLING_TREES_ENERGY_REWARD_PER", "1;2;1000"}, {"FELLING_TREES_UNLOCK_RABBIT", "3"}, {"FELLING_TREES_WEAPON_STRENGTHEN_MAX_LEVEL", "10"}, {"FELLING_TREES_WEAPON_STRENGTHEN_CONSUME_LIST", "1000;1500;2000"}, {"FELLING_TREES_UNLOCK_SPIRIT_BEAD", "3"}, {"FELLING_TREES_SPIRIT_BEAD_COMOPSE_MAX_LEVEL", "5"}, {"FELLING_TREES_SPIRIT_BEAD_COMOPSE_CONSUME_LIST", "1;2;3;4;5"}, {"FELLING_TREES_SPIRIT_BEAD_LEVEL_TO_STAR", "1"}, {"FELLING_TREES_SPIRIT_BEAD_COMOPSE_EFFECT", "100"}, {"FELLING_TREES_RESET_EQUIP_GRID_COST", "101000=5"}, {"FELLING_TREES_SKIP_ANIM_LEVEL", "3"}, {"FELLING_TREES_SKIP_BOSS_LEVEL", "3"}, {"FELLING_TREES_BAG_MAX_NUM", "100"}, {"FELLING_TREES_MAX_DAOQI_NUM", "1;0|3;1|10;2"}, {"FELLING_TREES_MAX_DAOQI_CLEAR_ITEM_ID", "167014"}, {"FELLING_TREES_PROPOSAL_STRENGTHEN_LIMIT", "10"}, {"FELLING_TREES_REWARD_SKIN_FIGURE", "1"}, {"GOD_STAR_CONFIG", "100;200;300"}, {"FELLING_TREES_KEY_POS", "12"}, {"FELLING_TREES_KEY_POS_ACK_ADD", "100"}, {"SKIN_EXTRACT_SPECIAL_PARAM", "0"}} {
		params = append(params, map[string]any{"param": v[0], "value": v[1]})
	}
	cc["paramConfig"] = params
	for _, v := range cc["conditionConfig"].([]any) {
		r := v.(map[string]any)
		r["extendParam"] = "0"
	}
	for _, v := range cc["mallConfig"].([]any) {
		r := v.(map[string]any)["mallTempMsg"].(map[string]any)
		r["param"] = "4"
		if id, ok := r["id"].(int64); ok && id <= 2 {
			r["param"] = "1"
		}
	}
	weapons, drop, boss, level, materials, elixir := []any{}, []any{}, []any{}, []any{}, []any{}, []any{}
	for _, r := range zhuoluWeapons() {
		r["dropLevel"] = fmt.Sprintf("%d;%d", gameconfig.Number(r.A("dropLevel")[0]), gameconfig.Number(r.A("dropLevel")[1]))
		weapons = append(weapons, r)
	}
	for lv := int64(1); lv <= 100; lv++ {
		drop = append(drop, map[string]any{"id": lv, "level": lv, "dropLevel": min(lv, int64(50)), "levelAmend": "0=100", "people": lv * 10, "gold": lv * 10, "weaponAtt": lv * 50, "strengthGold": lv * 10, "sellGold": lv * 5})
		boss = append(boss, map[string]any{"id": lv, "level": lv, "hp": lv * 100, "recruit": 1000 + (lv-1)*50, "award": "167003=10"})
		if lv <= 50 {
			level = append(level, map[string]any{"id": lv, "level": lv, "peopleRequire": lv * 100, "bossLevel": (lv - 1) / 5})
		}
	}
	for id := int64(167004); id <= 167008; id++ {
		materials = append(materials, map[string]any{"id": id, "dropLevel": "1:50=20"})
		power := []int64{200, 200, 250, 2000, 1000}[id-167004]
		elixir = append(elixir, map[string]any{"id": id + 5, "materials": fmt.Sprintf("%d=2", id), "param": fmt.Sprintf("%d|3", power), "times": 3, "type": id - 167003})
	}
	raw, _ := json.Marshal(map[string]any{"weaponsConfigs": weapons, "dropConfigs": drop, "bossConfigs": boss, "levelConfigs": level, "materialsConfigs": materials, "elixirConfigs": elixir})
	dc["uniqueConfig"] = string(raw)
}
