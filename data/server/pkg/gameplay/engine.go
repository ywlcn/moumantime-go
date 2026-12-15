package gameplay

import (
	"errors"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"strconv"
	"time"
)

type Engine struct {
	ClosedActivities map[int64]bool
	// RotateActivities limits the live entrance to ten events per week.
	// Tests leave it unset so a fixture can still open any activity.
	RotateActivities bool
	// ChatClosed shuts player chat on the live server. Tests leave it unset.
	ChatClosed  bool
	Identity    serveridentity.Config
	Config      *gameconfig.Catalog
	Now         func() time.Time
	RedeemCodes map[string]RedeemCode
}
type Refusal string

func (e Refusal) Error() string { return string(e) }
func Deny(reason string) error  { return Refusal(reason) }
func IsRefusal(e error) bool    { var r Refusal; return errors.As(e, &r) }
func Get(r *storage.Role, id int64) int64 {
	// Keep conversion directly in the lookup so the compiler can borrow the
	// stack buffer for the temporary string (including signed 20-digit int64s).
	var key [20]byte
	v := r.Attributes[string(strconv.AppendInt(key[:0], id, 10))]
	if b, ok := v.(bool); ok {
		if b {
			return 1
		}
		return 0
	}
	return gameconfig.Number(v)
}
func Key(base, tid int64) int64 { return tid*100000 + base }
func (e *Engine) Sec() int64 {
	if e.Now != nil {
		return e.Now().Unix()
	}
	return time.Now().Unix()
}
func Args(con any) (int64, []any) {
	v, ok := con.([]any)
	if !ok || len(v) != 2 {
		return 0, nil
	}
	a, _ := v[1].([]any)
	return gameconfig.Number(v[0]), a
}
func (e *Engine) Value(r *storage.Role, con any) (int64, error) {
	kind, args := Args(con)
	if kind == 328 || kind == 333 || kind == 344 || kind == 346 || kind >= 356 && kind <= 359 {
		return e.astrologyTaskValue(r, kind, args)
	}
	if kind == 327 {
		return e.FireArmourEffectCount(r)
	}
	if kind == 326 {
		return e.FireArmourGiantCount(r)
	}
	if value, handled, err := e.TangMarketValue(r, kind, args); handled {
		return value, err
	}
	if kind == 318 {
		return e.ServerRound(r)
	}
	if kind == 1002 {
		return e.riftGuideReady(r), nil
	}
	if value, handled, err := e.SongValue(r, kind, args); handled {
		return value, err
	}
	if value, handled, err := e.EgyptValue(r, kind, args); handled {
		return value, err
	}
	if kind == 1003 {
		return e.JoyLifeGuideEntry(r)
	}
	if value, ok := directGuideValue(r, kind, args); ok {
		return value, nil
	}
	arg := func(i int) int64 {
		if i < len(args) {
			return gameconfig.Number(args[i])
		}
		return 0
	}
	b := func(v bool) int64 {
		if v {
			return 1
		}
		return 0
	}
	switch kind {
	case 1086:
		if Get(r, Key(2004, 8034)) != 0 && e.RocketMaking() {
			return 1, nil
		}
		return 0, nil
	case 1084, 1085:
		return e.RocketExploreCondition(r, kind)
	case 216, 217, 220:
		return e.MusterArmyCondition(r, kind)
	case 221:
		return e.TreasureHuntingCondition(r)
	case 1049:
		return e.ChaosJourneyGuide(r)
	case 1004:
		return e.JoyLifeEnergyUsed(r)
	case 1005:
		return e.JoyLifeDrawCount(r)
	case 1007:
		return e.JoyLifeHasEquipment(r)
	case 81:
		return Get(r, Key(3112, arg(1))), nil
	case 91:
		var stages int64
		for _, school := range e.Config.Tables["School"] {
			stages += Get(r, Key(2112, school.N("tid")))
		}
		return stages, nil
	case 106:
		return e.RuneBoxUnlockedCount(r, arg(1))
	case 225:
		var levels int64
		for _, row := range e.Config.Tables["Build"] {
			if row.N("type") == 13 {
				levels += Get(r, Key(2020, row.N("tid")))
			}
		}
		return levels, nil
	case 282:
		id := arg(1)
		if Get(r, Key(2004, id)) == 0 {
			return 0, nil
		}
		start := Get(r, Key(4004, id))
		if start == 0 {
			if id != 5901 {
				return 9999, nil
			}
			start = Get(r, 19164)
		}
		return max(0, (e.Sec()+28800)/86400-(start+28800)/86400), nil
	case 244:
		var count int64
		for _, book := range e.Config.Tables["Book"] {
			id := book.N("tid")
			if Get(r, Key(5163, id)) > 0 && Get(r, Key(6163, id)) >= arg(1) && e.Config.Get("Item", id).N("quality") == arg(2) {
				count++
			}
		}
		return count, nil
	case 40, 123:
		table, base := "Mate", int64(1023)
		if kind == 123 {
			table, base = "Achieve", 2035
		}
		var count int64
		for _, row := range e.Config.Tables[table] {
			if Get(r, Key(base, row.N("tid"))) != 0 {
				count++
			}
		}
		return count, nil
	case 140:
		if len(args) != 2 || arg(0) < 0 || arg(1) < arg(0) {
			return 0, Deny("invalid leader level range")
		}
		return b(Get(r, 5001) >= arg(0) && Get(r, 5001) <= arg(1)), nil
	case 1:
		return e.ServerOpenDay(r), nil
	case 277:
		if Get(r, Key(2004, 3101)) == 0 {
			return 0, nil
		}
		return max(0, (e.Sec()+28800)/86400+1-Get(r, 36112)), nil
	case 168:
		return b(Get(r, Key(3126, arg(0))) > 0), nil
	case 169:
		return (Get(r, Key(3126, arg(1))) + 1) % 1000, nil
	case 170:
		return b(Get(r, Key(1126, arg(0))) > 0), nil
	case 171:
		return e.tradeLevel(r), nil
	case 178:
		return Get(r, 23126), nil
	case 185:
		return Get(r, 23126) / 60, nil
	case 241:
		return max(0, Get(r, 22126)-1), nil
	case 71:
		return b(Get(r, 2107) == 0), nil
	case 72:
		return b(Get(r, Key(3107, arg(0))) > 0), nil
	case 85:
		return Get(r, 9107), nil
	case 112:
		return Get(r, Key(3107, arg(1))), nil
	case 321:
		var total int64
		for _, node := range e.Config.Tables["Craft"] {
			total += Get(r, Key(2311, node.N("tid")))
		}
		return total, nil
	case 322:
		return Get(r, Key(2311, arg(1))), nil
	case 78:
		var value int64
		for _, child := range e.Config.Tables["SchoolChild"] {
			if child.N("school") == arg(1) {
				value += Get(r, Key(3112, child.N("tid")))
			}
		}
		return value, nil
	case 77:
		var value int64
		for _, school := range e.Config.Tables["School"] {
			value += Get(r, Key(21112, school.N("tid")))
		}
		return value, nil
	case 83:
		var value int64
		for _, giant := range e.Config.Tables["Giant"] {
			if Get(r, Key(5112, giant.N("tid"))) == arg(1) && arg(1) > 0 {
				value++
			}
		}
		return value, nil
	case 137:
		var value int64
		for _, book := range e.Config.Tables["SchoolBook"] {
			if book.N("school") == arg(1) && Get(r, Key(26112, book.N("tid"))) > 0 {
				value++
			}
		}
		return value, nil
	case 105:
		return max(0, Get(r, 10113)-1), nil
	case 108:
		return b(Get(r, 1113) >= arg(0)), nil
	case 135:
		return max(0, Get(r, 10112)-1), nil
	case 242, 1032, 1036:
		base := int64(1163)
		if kind == 1032 {
			base = 12316
		}
		if kind == 1036 {
			base = 20316
		}
		var value int64
		for key := range r.Attributes {
			id, err := strconv.ParseInt(key, 10, 64)
			if err == nil && id >= base && id%100000 == base {
				value += Get(r, id)
			}
		}
		return value, nil
	case 1013:
		return b(Get(r, 8196)&1 != 0), nil
	case 1028:
		return b(Get(r, 5316) == arg(0)), nil
	case 1029:
		return b(Get(r, 5316) >= arg(0)), nil
	case 1039:
		for _, row := range e.Config.Tables["FeastOpen"] {
			items, counts := row.A("need_items"), row.A("need_items_counts")
			if len(items) != len(counts) {
				continue
			}
			can := true
			for i, item := range items {
				if Get(r, Key(13005, gameconfig.Number(item))) < gameconfig.Number(counts[i]) {
					can = false
					break
				}
			}
			if can {
				return 1, nil
			}
		}
		return 0, nil
	case 1070:
		return b(Get(r, 62063) == arg(0)), nil
	case 1073:
		// Client eachPloyMaxLevel (field 16/mod 122), excluding Item quality > 5.
		for key, value := range r.Attributes {
			id, err := strconv.ParseInt(key, 10, 64)
			if err != nil || id%100000 != 16122 || gameconfig.Number(value) < arg(0) {
				continue
			}
			tid := id / 100000
			if e.Config.Get("Ploy", tid) != nil && e.Config.Get("Item", tid).N("quality") <= 5 {
				return 1, nil
			}
		}
		return 0, nil
	case 149:
		id := arg(0)
		if Get(r, Key(5011, id)) == 4 {
			return 0, nil
		}
		// The client computes state 3 locally when all TimeTaskCon conditions
		// are met; the server verifies those objectives instead of trusting a flag.
		if err := e.timeTaskReady(r, id); err != nil {
			return 0, nil
		}
		return 1, nil
	case 150:
		age, needs, values := e.ageRequirements(r)
		lastLevel := int64(0)
		for _, level := range e.Config.Tables["Leader"] {
			lastLevel = max(lastLevel, level.N("tid"))
		}
		maximumAge := e.Config.Get("Leader", min(lastLevel, e.Config.Constants.N("MAX_LEADER_LV"))).N("leader_age")
		if age == nil || age.N("tid") >= maximumAge {
			return 0, nil
		}
		for i, need := range needs {
			if values[i] < need {
				return 0, nil
			}
		}
		return 1, nil
	case 52:
		return b(Get(r, Key(5011, arg(0))) == 4), nil
	case 176:
		return Get(r, 33074), nil
	case 37:
		return b(Get(r, Key(1023, arg(0))) > 0), nil
	case 1006:
		for _, giant := range e.Config.Tables["Giant"] {
			if Get(r, Key(28022, giant.N("tid"))) > 0 {
				return 1, nil
			}
		}
		return 0, nil
	case 9999:
		return 1, nil
	case 9998:
		return 0, nil
	case 2:
		return Get(r, Key(13005, 100000)), nil
	case 3:
		return Get(r, Key(2005, arg(1))), nil
	case 7:
		return Get(r, Key(6005, arg(1))), nil
	case 30:
		return Get(r, Key(8005, arg(1))), nil
	case 90:
		return Get(r, 5111), nil
	case 118:
		var count int64
		for _, pet := range e.Config.Tables["Pet"] {
			if Get(r, Key(1071, pet.N("tid"))) != 0 {
				count++
			}
		}
		return count, nil
	case 195:
		return Get(r, 4122), nil
	case 209:
		return Get(r, 3143), nil
	case 295:
		// Client getLuckRecordCount counts completed lucky claims, not stored luck.
		need := e.Config.Constants.N("PET_LUCK_NEED_NUM")
		if need <= 0 {
			return 0, Deny("invalid pet luck threshold")
		}
		used := Get(r, 12071) - Get(r, 31071)
		count := used / need
		if used < 0 && used%need != 0 {
			count-- // Match JavaScript Math.floor for inconsistent legacy counters.
		}
		return count, nil
	case 334:
		return Get(r, 4300), nil
	case 323:
		// Original MISSION_COUNT reads MissionDt.mission, not a chapter/count map.
		return Get(r, 1030), nil
	case 362:
		row := e.Config.Get("GiantEffect", arg(0))
		if row == nil {
			return 0, Deny("invalid giant effect condition")
		}
		return b(Get(r, Key(27022, row.N("giant"))) >= arg(0)), nil
	case 336:
		return b(Get(r, Key(16095, arg(0))) != 0), nil
	case 8:
		return Get(r, Key(2020, arg(1))), nil
	case 9:
		var count int64
		for _, g := range e.Config.Tables["Giant"] {
			if Get(r, Key(14022, g.N("tid"))) == arg(1) {
				count++
			}
		}
		return count, nil
	case 10:
		return Get(r, Key(1031, arg(1))), nil
	case 41:
		return Get(r, Key(4020, arg(1))), nil
	case 13:
		return Get(r, Key(1021, arg(1))), nil
	case 14:
		return Get(r, Key(2021, arg(1))) % 100, nil
	case 15:
		var level int64
		for _, g := range e.Config.Tables["Giant"] {
			level += Get(r, Key(2022, g.N("tid")))
		}
		return level, nil
	case 16:
		var count int64
		for _, slot := range e.Config.Tables["GiantTeam"] {
			if slot.N("type") == 0 && Get(r, Key(1024, slot.N("tid"))) > 0 {
				count++
			}
		}
		return count, nil
	case 17:
		return Get(r, 4066), nil
	case 21:
		return Get(r, 10036), nil
	case 23:
		return Get(r, 6064), nil
	case 25:
		return Get(r, 2073), nil
	case 227:
		return Get(r, 24001), nil
	case 290:
		return Get(r, 13193), nil
	case 291:
		return Get(r, 14193), nil
	case 316:
		return Get(r, 14302), nil
	case 317:
		return Get(r, 9302), nil
	case 1021:
		return 1, nil // Client condition means horse racing is NOT banned.
	case 337:
		return Get(r, 7323), nil
	case 338:
		return Get(r, 10323), nil
	case 339:
		return Get(r, Key(9323, arg(1))), nil
	case 360:
		return Get(r, Key(16323, arg(1))), nil
	case 66:
		var charm int64
		for _, m := range e.Config.Tables["Mate"] {
			charm += Get(r, Key(2023, m.N("tid")))
		}
		return charm, nil
	case 54:
		return Get(r, 1093), nil
	case 55:
		return e.levelByTotal(e.Config.Constants.N("ASSIST_SELECT_LV_EXP"), Get(r, 2093)), nil
	case 56:
		return Get(r, 9093), nil
	case 229:
		return Get(r, Key(4023, arg(1))), nil
	case 1047:
		return b(Get(r, Key(19073, arg(0))) > 0), nil
	case 26:
		return Get(r, 15074), nil
	case 27:
		return Get(r, 8074), nil
	case 29:
		return Get(r, Key(13005, arg(1))), nil
	case 57:
		return b(Get(r, 3098) > arg(0) || (Get(r, 3098) == arg(0) && Get(r, 4098) >= arg(1))), nil
	case 189:
		var level int64
		for _, build := range e.Config.Tables["Build"] {
			if build.N("type") == arg(1) {
				level += Get(r, Key(2020, build.N("tid")))
			}
		}
		return level, nil
	case 11:
		return Get(r, 5001), nil
	case 12:
		return max(0, Get(r, 1030)/100-1), nil
	case 42:
		return Get(r, 14001), nil
	case 43:
		return Get(r, 12001), nil
	case 44:
		var count int64
		for _, t := range e.Config.Tables["Tech"] {
			if Get(r, Key(1012, t.N("tid"))) > 0 {
				count++
			}
		}
		return count, nil
	case 192:
		return 1, nil // An authenticated role is logged in on the current server day.
	case 187:
		return state(r)["bowl:draws"] / 10, nil
	case 188:
		_, start, _ := e.bowlWeek()
		return (e.Sec()-start/1000)/86400 + 1, nil
	case 191:
		return Get(r, 2132), nil
	case 146:
		return Get(r, Key(2022, arg(1))), nil
	case 147:
		return Get(r, Key(8022, arg(1))), nil
	case 38:
		return b(Get(r, Key(1022, arg(0))) > 0), nil
	case 68:
		return Get(r, 14012), nil
	case 143, 144, 145:
		return b(Get(r, (kind-142)*1000+14) > 0), nil
	case 1053:
		return b(Get(r, Key(13007, arg(0))) > 0), nil
	case 18:
		return b(e.Config.Get("Leader", Get(r, 5001)).N("leader_age")/100 >= arg(0)), nil
	case 19:
		return b(e.Config.Get("Leader", Get(r, 5001)).N("leader_age") >= arg(0)), nil
	case 4:
		return b(Get(r, Key(1012, arg(0))) > 0 || Get(r, 3012) == arg(0)), nil
	case 5, 6, 31:
		return b(Get(r, Key(1012, arg(0))) > 0), nil
	case 20:
		return b(Get(r, Key(3020, arg(0))) > 0), nil
	case 32:
		return b(Get(r, Key(6010, arg(0))) == 4), nil
	case 148:
		return b(Get(r, Key(6010, arg(0))) == 2), nil
	case 151:
		return b(Get(r, Key(6010, arg(0))) == 3), nil
	case 163:
		return b(Get(r, Key(6010, arg(0))) == 1), nil
	case 33:
		v := Get(r, 1010) - 1
		if v < 0 {
			v = 0
		}
		return v, nil
	case 35:
		return Get(r, Key(13005, 100000)), nil
	case 39:
		var count int64
		for _, row := range e.Config.Tables["Giant"] {
			if Get(r, Key(1022, row.N("tid"))) != 0 {
				count++
			}
		}
		return count, nil
	case 48:
		return Get(r, 49099), nil
	case 49:
		var levels int64
		for _, row := range e.Config.Tables["Mate"] {
			levels += Get(r, Key(12023, row.N("tid")))
		}
		return levels, nil
	case 34:
		return Get(r, 1092), nil
	case 36:
		return Get(r, Key(13005, 100021)), nil
	case 53:
		return b(Get(r, Key(2004, arg(0))) > 0), nil
	case 62:
		// First-recharge pack purchase count (ATTR.RECHARGE_FIRST_RECHARGE_BUY_COUNT).
		return Get(r, 5015), nil
	case 199:
		return b(Get(r, Key(11010, arg(0))) > 0), nil
	case 400:
		return b(Get(r, 31010) >= arg(0)), nil
	case 401:
		return b(Get(r, Key(27010, arg(0))) == 3), nil
	case 1014:
		return b(Get(r, 20300) == arg(0)), nil
	default:
		return 0, Deny(fmt.Sprintf("condition %d is not implemented", kind))
	}
}
func (e *Engine) Check(r *storage.Role, con any, initial int64) (bool, error) {
	kind, args := Args(con)
	v, err := e.Value(r, con)
	if err != nil {
		return false, err
	}
	target := int64(999999999)
	if row := e.Config.Get("Con", kind); row != nil && row["ret"] == "bool" {
		target = 1
	} else if len(args) > 0 {
		target = gameconfig.Number(args[0])
	}
	if kind == 9999 {
		return true, nil
	}
	if kind == 9998 {
		return false, nil
	}
	return v >= target+initial, nil
}
func (e *Engine) Require(r *storage.Role, con any, initial int64) error {
	ok, err := e.Check(r, con, initial)
	if err != nil {
		return err
	}
	if !ok {
		return Deny("condition not satisfied")
	}
	return nil
}

type Award struct {
	IDs    []int64 `msgpack:"ids" json:"ids"`
	Counts []int64 `msgpack:"counts" json:"counts"`
}

func NewAward() *Award { return &Award{IDs: []int64{}, Counts: []int64{}} }
func (e *Engine) Grant(r *storage.Role, a *Award, id, n int64) error {
	row := e.Config.Get("Item", id)
	if row == nil || n < 0 {
		return Deny("invalid reward")
	}
	if n == 0 {
		return nil
	}
	if row.N("type") == 8 {
		return e.GrantSageTitle(r, a, id, n, 9999)
	}
	// Mate cards are once-only items. Owning the card is the mate, not bag stock.
	if row.N("type") == 27 && row.N("effect") == 0 && e.Config.Get("Mate", id) != nil {
		return e.grantMateReward(r, a, id, n)
	}
	// Astrology stars (type69) unlock Key(1320,id); bag stock is never kept.
	if row.N("type") == 69 && row.N("effect") == 0 && e.Config.Get("Astrology", id) != nil {
		return e.grantAstrologyStar(r, a, id, n)
	}
	// cfg556 SeaTradeReward grants 173901 in batches of 6/10/12;
	// Condition 805 grants 173902 x20 and LocalActivityMall 87 offers x100.
	// checkOnceItem only controls ownership display, not a one-unit cap.
	// Both astrology vouchers are permanent type4/effect0 inventory.
	astrologyVoucher := (id == 173901 || id == 173902) && row.N("type") == 4 && row.N("effect") == 0
	rocketInventory := (id >= 181002 && id <= 181017 || id >= 182001 && id <= 182003) && row.N("effect") == 0
	figure, figureItem := e.leaderFigureToken(id)
	if figure != nil && figureItem.N("duration_time") > 0 {
		return e.grantTimedFigure(r, a, figure, figureItem, n)
	}
	if (row.N("duration_time") != 0 && figure == nil) || (row.B("only_get_once") && !astrologyVoucher) {
		return Deny("special reward semantics not implemented")
	}
	switch row.N("type") {
	case 11:
		if id != 101035 || row.N("effect") != 0 {
			return Deny("unverified recharge inventory")
		}
	case 5:
		// Verified Wonderland energy (effect11) and box donation material (effect0)
		// are ordinary inventory. Keep other type5 semantics blocked.
		if !(rocketInventory || id == 170120 && row.N("effect") == 11 || id == 170123 && row.N("effect") == 0 || (id == 105001 || id == 105004 || id == 142102 || id == 156000 || id == 156001 || id == 128001 || id >= 157001 && id <= 157003) && row.N("effect") == 0 || songRankItem(id) >= 0 && row.N("effect") == 0 || id >= 171301 && id <= 171369 && row.N("effect") == 0) {
			return Deny("unverified energy inventory")
		}
	case 48:
		// SeaTreasure score is displayed by original itemDt inventory.
		if (id != 105005 && id != 142101 && id != 172403 && id != 156103 && id != 125011) || row.N("effect") != 0 {
			return Deny("unverified activity score reward")
		}
	case 34:
		known := e.Config.Get("FourSeaEnvoy", id) != nil
		for _, envoy := range e.Config.Tables["FourSeaEnvoy"] {
			known = known || envoy.N("item") == id
		}
		if !known || row.N("effect") != 0 {
			return Deny("unverified fourSea envoy inventory")
		}
	case 38, 43:
		// These cfg556 Egypt prayer awards are unopened rune stone bags.
		// Grant inventory only; their native effect 23 creates rune instances.
		bag := id >= 122121 && id <= 122124 || id >= 122131 && id <= 122134
		params := row.A("effect_param")
		if !bag || row.N("effect") != 23 || len(params) != 1 || gameconfig.Number(params[0]) < 1 || gameconfig.Number(params[0]) > 4 {
			return Deny("unverified special inventory reward")
		}
	case 68:
		if row.N("effect") != 0 || e.Config.Get("FeastCrop", id) == nil && e.Config.Get("FeastDish", id) == nil {
			return Deny("unverified feast ingredient")
		}
	case 18:
		if id != 167003 || row.N("effect") != 0 {
			return Deny("unverified Zhuolu currency")
		}
	case 64:
		if zhuoluWeapon(id).N("type") != 2 || row.N("effect") != 0 {
			return Deny("unverified Zhuolu beast material")
		}
	case 65:
		if id < 167004 || id > 167013 || row.N("effect") != 0 {
			return Deny("unverified Zhuolu elixir")
		}
	case 74, 75:
		return e.GrantInventItem(r, a, id, n)
	case 53:
		if e.Config.Get("SongGoodsBase", id) == nil {
			return Deny("unknown Song trade goods")
		}
	case 22:
		return e.GrantRuneStone(r, a, id, n)
	case 29:
		return e.GrantPloy(r, a, id, n)
	case 42:
		return e.GrantTreasure(r, a, id, n)
	case 47:
		// Recovered mate-skin fragments are exchange inventory, not skins.
		if row.N("effect") != 0 {
			return Deny("unverified mate skin fragment effect")
		}
	case 46:
		// MateSkin.need_item is spent by upgradeSkin; these are inventory
		// vouchers, not an implicit grant of a mate or a skin level.
		known := false
		for _, skin := range e.Config.Tables["MateSkin"] {
			if skin.N("need_item") == id {
				known = true
				break
			}
		}
		if !known {
			return Deny("unknown mate skin voucher")
		}
	case 30:
		// GiantSkin.need_item vouchers (e.g. 九幽·白起). Inventory only;
		// skinLevelUp spends them later. effect must stay 0.
		if row.N("effect") != 0 {
			return Deny("unverified giant skin voucher effect")
		}
		known := false
		for _, skin := range e.Config.Tables["GiantSkin"] {
			if skin.N("need_item") == id {
				known = true
				break
			}
		}
		if !known {
			return Deny("unknown giant skin voucher")
		}
	case 12:
		return e.grantPet(r, a, id, n)
	case 61:
		f := e.Config.Get("HouseItem", id)
		cost := e.Config.Get("HouseItemQuality", row.N("quality")).N("active_count")
		if f == nil || cost <= 0 || n > 9007199254740991/cost {
			return Deny("invalid furniture reward")
		}
		return e.Grant(r, a, f.N("piece"), n*cost)
	case 26:
		g := e.Config.Get("Giant", id)
		if g == nil {
			return Deny("unknown giant reward")
		}
		if Get(r, Key(1022, id)) == 0 {
			r.Set(Key(1022, id), 1)
			r.Set(Key(2022, id), 1)
			a.IDs = append(a.IDs, Key(1022, id))
			a.Counts = append(a.Counts, 1)
			n--
		}
		if n == 0 {
			return nil
		}
		if g.N("debris_count") <= 0 || n > 9007199254740991/g.N("debris_count") {
			return Deny("invalid giant duplicate reward")
		}
		return e.Grant(r, a, g.N("debris"), n*g.N("debris_count"))
	case 32:
		// Car vouchers. Claim unlocks the matching car; extras stay as improvement stock.
		return e.grantCarVoucher(r, a, id, n)
	case 44:
		// Selection boxes (知己自选箱 and the same effect-7 packs). Claim stores
		// the box; choosing a reward spends it later.
		if row.N("effect") != 7 || len(row.A("effect_param")) != 1 || e.Config.Get("AwardPack", gameconfig.Number(row.A("effect_param")[0])) == nil {
			return Deny("unverified selection box")
		}
	case 36, 37:
		// 异兽自选 / 国策自选 and their random packs. They stay in the bag until
		// useItem spends them; the chosen pet or strategy is granted then.
		if (row.N("effect") != 5 && row.N("effect") != 7) || len(row.A("effect_param")) != 1 || e.Config.Get("AwardPack", gameconfig.Number(row.A("effect_param")[0])) == nil {
			return Deny("unverified selection box")
		}
	case 13:
		// Permanent 主角形象 tokens stay in the bag so figureLevelUp can spend
		// them. Timed tokens are applied before this switch.
		if row.N("effect") != 0 || row.N("duration_time") != 0 {
			return Deny("unknown leader figure token")
		}
	case 51:
		// Whole books from 巨作自选. Pieces stay type 52 inventory; the book
		// item itself is what the selection box awards.
		if row.N("effect") != 0 || e.Config.Get("Book", id) == nil {
			return Deny("unknown book reward")
		}
	case 1, 2, 3, 4, 6, 7, 9, 15, 19, 39, 49, 52, 62: // Inventory, including unopened sea selection boxes, resource cards, and book pieces.
	default:
		return Deny("reward type not implemented")
	}
	current := Get(r, Key(13005, id))
	if n > 9007199254740991 || current > 9007199254740991-n || Get(r, Key(2005, id)) > 9007199254740991-n {
		return Deny("inventory overflow")
	}
	r.Set(Key(13005, id), current+n)
	r.Set(Key(2005, id), Get(r, Key(2005, id))+n)
	// 110005 is free land; 100021 is owned land used by leader requirements.
	// Spending free land on a building does not reduce the owned territory.
	if id == 110005 {
		owned := Get(r, Key(13005, 100021))
		if owned > 9007199254740991-n {
			return Deny("land overflow")
		}
		r.Set(Key(13005, 100021), owned+n)
	}
	// ItemGet passes award.ids directly to attribute-based UI slots, not item-ID slots.
	a.IDs = append(a.IDs, Key(13005, id))
	a.Counts = append(a.Counts, n)
	return nil
}
func (e *Engine) GrantPairs(r *storage.Role, a *Award, pairs []any) error {
	for _, v := range pairs {
		pair, ok := v.([]any)
		if !ok || len(pair) != 2 {
			return Deny("invalid award config")
		}
		if err := e.Grant(r, a, gameconfig.Number(pair[0]), gameconfig.Number(pair[1])); err != nil {
			return err
		}
	}
	return nil
}
func Spend(r *storage.Role, id, n int64) error {
	if n < 0 || Get(r, Key(13005, id)) < n {
		return Deny("insufficient resources")
	}
	if n == 0 {
		return nil
	}
	// Older local saves recorded every Spend only in 6005. Seed the absent
	// lifetime counter once; never overwrite an existing original 8005 value.
	totalKey := Key(8005, id)
	total := Get(r, totalKey)
	if _, exists := r.Attributes[strconv.FormatInt(totalKey, 10)]; !exists {
		total = max(0, Get(r, Key(6005, id)))
	}
	r.Set(Key(13005, id), Get(r, Key(13005, id))-n)
	r.Set(Key(6005, id), Get(r, Key(6005, id))+n)
	r.Set(totalKey, total+n)
	return nil
}

// reconcileItemTotalCost preserves verified historical local Spend counters.
// Missing history cannot be reconstructed; existing lifetime totals are authoritative.
func reconcileItemTotalCost(r *storage.Role) {
	for key, value := range r.Attributes {
		id, err := strconv.ParseInt(key, 10, 64)
		if err != nil || id%100000 != 6005 || gameconfig.Number(value) <= 0 {
			continue
		}
		totalKey := id - 6005 + 8005
		if _, exists := r.Attributes[strconv.FormatInt(totalKey, 10)]; !exists {
			r.Set(totalKey, gameconfig.Number(value))
		}
	}
}
