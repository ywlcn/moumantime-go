package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Exact cfg556 Con evaluators and DtModBase getters are recorded in
// artifacts/guide-direct-condition-map.json. Reading a condition does not
// grant its state or complete the underlying feature.
type directCondition struct {
	base    int64
	arg     int
	boolean bool
	inverse bool
}

var directGuideConditions = map[int64]directCondition{
	46:   {6095, -1, false, false},               // WonderDt.popularity
	47:   {8095, -1, false, false},               // WonderDt.max_visit_people_count
	24:   {11064, -1, false, false},              // PvpDt.total_win
	120:  {3098, -1, false, false},               // CarDt.base_car_star
	122:  {15095, -1, false, false},              // WonderDt.total_visit_count
	124:  {1034, -1, false, false},               // BoxDt.open_count
	126:  {28051, -1, false, false},              // MyUnionDt.total_build_count
	127:  {29051, -1, false, false},              // MyUnionDt.total_bargain_count
	128:  {30051, -1, false, false},              // MyUnionDt.total_wall_count
	129:  {6111, -1, false, false},               // UnionBossDt.total_count
	130:  {10073, -1, false, false},              // TowerDt.fight_count
	133:  {6062, -1, false, false},               // SageRecordDt.total_like_count
	79:   {23112, -1, false, false},              // SchoolDt.normal_summon_count
	80:   {25112, -1, false, false},              // SchoolDt.summon_total_count
	84:   {22112, -1, false, false},              // SchoolDt.use_summon_count
	89:   {6112, -1, false, false},               // SchoolDt.star
	73:   {13061, 0, true, false},                // ServerDt.getMapUnlock
	88:   {7109, -1, false, false},               // CeremonyDt.draw_count
	131:  {9109, -1, false, false},               // CeremonyDt.total_join_count
	132:  {8109, -1, false, false},               // CeremonyDt.total_open_count
	82:   {2112, 1, false, false},                // SchoolDt.getStep
	92:   {33113, -1, false, false},              // EgyptDt.summon_people_count
	97:   {20113, 1, false, false},               // EgyptDt.getBuildLv
	98:   {9113, 0, true, false},                 // EgyptDt.getTechUnlock
	100:  {14113, -1, false, false},              // EgyptDt.pray_count
	102:  {7113, 1, false, false},                // EgyptDt.getPyramidBuildCount
	136:  {34112, -1, false, false},              // SchoolDt.mission
	152:  {27112, 1, false, false},               // SchoolDt.getOfficerCount
	153:  {26112, 0, true, false},                // SchoolDt.getBookUnlock
	154:  {9010, -1, true, false},                // TaskDt.peopleFull
	155:  {12113, -1, true, false},               // EgyptDt.task_can_finish
	156:  {5121, -1, true, false},                // RuneDt.own_rune_stone
	157:  {31113, -1, true, false},               // EgyptDt.egypt_game_pass
	158:  {10106, -1, true, false},               // LionTreasureDt.first_open_flag
	159:  {1110, -1, true, false},                // VoyageDt.act_begin_guide
	160:  {14020, 0, true, false},                // BuildDt.getMapUnlock
	161:  {2120, 0, true, false},                 // EgyptMissionDt.getTileUnlock
	170:  {1126, 0, true, false},                 // TradeDt.getBuildUnlock
	177:  {22126, -1, false, false},              // TradeDt.total_trade
	193:  {20095, -1, true, false},               // WonderDt.visit_first_reward_can_get
	196:  {15051, -1, true, false},               // MyUnionDt.union_boss_guide
	201:  {13010, 0, true, false},                // TaskDt.getActivityGuideMark
	212:  {Key(13005, 128001), -1, false, false}, // MLuckCard.baoZhuNum: physical firecracker inventory.
	211:  {1141, -1, false, false},               // LuckCardDt.draw_count
	213:  {15106, -1, true, false},               // LionTreasureDt.first_open_flag2
	214:  {2110, -1, true, false},                // VoyageDt.act_new_begin_guide
	226:  {1157, 0, true, false},                 // EleChangeDt.getStageUpgradeOk
	245:  {21164, -1, false, false},              // SongDynastyDt.title_lv
	251:  {71164, -1, false, false},              // SongDynastyDt.total_money
	260:  {8164, 1, false, false},                // SongDynastyDt.getCityArriveCount
	267:  {46164, -1, false, false},              // SongDynastyDt.repair_car_count
	271:  {42071, -1, true, false},               // PetDt.potential_level_up_once
	272:  {6164, -1, true, true},                 // SongDynastyDt.move_end_city
	273:  {6163, 1, false, false},                // BookDt.getStar
	328:  {6320, -1, false, false},               // AstrologyDt.total_draw_num
	1002: {28073, -1, true, false},               // TowerDt.rift_guide
	1003: {18180, -1, true, false},               // JoyLifeDt.act_in_progress
	1015: {25301, -1, true, false},               // TeamPveDt.is_unlock
	1019: {11312, -1, true, false},               // LaurelDt.chargeUp
	1020: {13312, -1, true, false},               // LaurelDt.guide
	1025: {14312, -1, true, false},               // LaurelDt.anniversaryGuide
	1026: {28180, -1, true, false},               // JoyLifeDt.save_world_act_in_progress
	1031: {14316, -1, false, false},              // FeastDt.order_num
	1038: {23316, 0, true, false},                // FeastDt.getLvPopClose
	1044: {32180, -1, true, false},               // JoyLifeDt.Zhuo_lu_again_act_in_progress
	1050: {16326, -1, true, false},               // ChaosJourneyDt.guide_zhenbao_ready
	1051: {17326, -1, true, false},               // ChaosJourneyDt.guide_lockpiece_ready
	1052: {18326, -1, true, false},               // ChaosJourneyDt.guide_next_region_ready
	1061: {61063, -1, true, false},               // ActivityDt.wang_link_npc
	1062: {62041, -1, true, false},               // WarDt.mess_time
	1064: {33180, -1, true, false},               // JoyLifeDt.sky_repair_act_in_progress
	1066: {6331, -1, true, false},                // TileMergeDt.guide_can_active
	1067: {7331, -1, true, false},                // TileMergeDt.favor_on_board
	1068: {8331, -1, true, false},                // TileMergeDt.first_score_red
	1077: {2331, -1, true, false},                // TileMergeDt.mate
	1078: {9331, -1, true, false},                // TileMergeDt.doing
	1079: {6337, -1, true, false},                // FairyRabbitDt.last_eye
	1080: {5337, -1, true, false},                // FairyRabbitDt.first_eye
}

func directGuideValue(r *storage.Role, kind int64, args []any) (int64, bool) {
	rule, ok := directGuideConditions[kind]
	if !ok {
		return 0, false
	}
	key := rule.base
	if rule.arg >= 0 {
		if rule.arg >= len(args) {
			return 0, true
		}
		tid := gameconfig.Number(args[rule.arg])
		if tid < 0 || tid > (9007199254740991-key)/100000 {
			return 0, true
		}
		key = Key(key, tid)
	}
	value := Get(r, key)
	if rule.boolean {
		if (value != 0) != rule.inverse {
			return 1, true
		}
		return 0, true
	}
	return value, true
}
