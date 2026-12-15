package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func egyptRequest(q proto.Request, names ...string) (map[string]any, error) {
	if q.Data == nil && len(names) == 0 {
		return map[string]any{}, nil
	}
	obj, err := message.Object(q.Data)
	if err != nil || len(obj) != len(names) {
		return nil, gameplay.Deny("invalid Egypt request")
	}
	for _, name := range names {
		if _, ok := obj[name]; !ok {
			return nil, gameplay.Deny("missing Egypt argument")
		}
	}
	return obj, nil
}

func egyptRequestList(v any) ([]int64, error) {
	list, ok := v.([]any)
	if !ok || len(list) < 1 || len(list) > 100 {
		return nil, gameplay.Deny("invalid Egypt list")
	}
	out := make([]int64, len(list))
	for i, v := range list {
		n, ok := message.Integer(v)
		if !ok || n <= 0 {
			return nil, gameplay.Deny("invalid Egypt list entry")
		}
		out[i] = n
	}
	return out, nil
}

func (m *Module) registerEgypt(reg *message.Registry) {
	for _, op := range []string{"collect", "setTaskFull", "finishTask", "stepUp", "summonOffline", "buildUnlock", "buildLevelUp", "childBuildLevelUp", "childBuildAllLevelUp", "techUnlock", "godUnlock", "godLevelUp", "addWorker", "gainStepAward", "summonSettle", "summonPeople", "pray", "stoneUnlock", "stoneLvUp", "stoneSettle", "soldierUnlock", "setMoveTargetTile", "teamArriveTile", "fightFinish", "getTotalTileAward", "switchMissionChapter", "getMissionAchieveAward", "autoFight", "tryUseAutoFight", "clearAutoRecord", "buildPyramid", "gainPyramidAward", "pyramidPrayLvUp", "autoBuildPyramidAllStone", "getAdAward", "watchAllAd", "refreshRiverGift", "getRiverGift", "autoUpgradeBuildingsOneKey", "autoSummon", "tryLimitPrivilege"} {
		reg.Register("egypt", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				e := m.Context.Engine
				if op == "autoFight" {
					open, ok := q.Data.(bool)
					if !ok {
						return nil, gameplay.Deny("invalid Egypt automatic battle toggle")
					}
					return map[string]any{}, e.SetEgyptAutoFight(r, open)
				}
				if op == "setMoveTargetTile" {
					obj, err := egyptRequest(q, "tile", "nearTile")
					if err != nil {
						return nil, err
					}
					tile, ok := message.Integer(obj["tile"])
					near, valid := message.Integer(obj["nearTile"])
					if !ok || !valid || tile <= 0 || near <= 0 {
						return nil, gameplay.Deny("invalid Egypt mission destination")
					}
					return map[string]any{}, e.MoveEgyptMission(r, tile, near)
				}
				if op == "summonPeople" {
					list, ok := q.Data.([]any)
					if !ok || len(list) < 1 || len(list) > 10 {
						return nil, gameplay.Deny("invalid Egypt summon batch")
					}
					entries := []gameplay.EgyptSummonEntry{}
					for _, raw := range list {
						obj, er := message.Object(raw)
						if er != nil || len(obj) != 2 {
							return nil, gameplay.Deny("invalid Egypt summon entry")
						}
						build, ok := message.Integer(obj["build"])
						count, valid := message.Integer(obj["count"])
						if !ok || !valid {
							return nil, gameplay.Deny("invalid Egypt summon numbers")
						}
						entries = append(entries, gameplay.EgyptSummonEntry{Build: build, Count: count})
					}
					return map[string]any{}, e.SummonEgypt(r, entries)
				}
				if op == "pray" {
					obj, err := egyptRequest(q, "count", "fromAssistant")
					if err != nil {
						return nil, err
					}
					count, ok := message.Integer(obj["count"])
					assistant, valid := obj["fromAssistant"].(bool)
					if !ok || !valid {
						return nil, gameplay.Deny("invalid Egypt prayer")
					}
					return e.PrayEgypt(r, count, assistant)
				}
				if op == "gainStepAward" || op == "summonSettle" || op == "gainPyramidAward" {
					obj, err := egyptRequest(q, "tidList")
					if err != nil {
						return nil, err
					}
					ids, err := egyptRequestList(obj["tidList"])
					if err != nil {
						return nil, err
					}
					if op == "gainStepAward" {
						return e.ClaimEgyptStep(r, ids)
					}
					if op == "gainPyramidAward" {
						return e.ClaimEgyptPyramidAward(r, ids)
					}
					return map[string]any{}, e.SettleEgyptSummons(r, ids, false)
				}
				fields := []string{}
				if op == "autoUpgradeBuildingsOneKey" {
					if _, err := egyptRequest(q); err != nil {
						return nil, err
					}
					return e.AutoUpgradeEgyptBuildings(r)
				}
				switch op {
				case "autoSummon", "buildUnlock", "buildLevelUp", "childBuildLevelUp", "childBuildAllLevelUp", "techUnlock", "godUnlock", "godLevelUp", "stoneUnlock", "stoneLvUp", "soldierUnlock", "switchMissionChapter", "getMissionAchieveAward":
					fields = []string{"tid"}
				case "addWorker":
					fields = []string{"tid", "count"}
				case "buildPyramid":
					fields = []string{"tid", "count"}
				}
				obj, err := egyptRequest(q, fields...)
				if err != nil {
					return nil, err
				}
				var id int64
				if len(fields) > 0 {
					var ok bool
					id, ok = message.Integer(obj["tid"])
					if !ok || id <= 0 {
						return nil, gameplay.Deny("invalid Egypt ID")
					}
				}
				switch op {
				case "autoSummon":
					err = e.ToggleEgyptAutoSummon(r, id)
				case "tryLimitPrivilege":
					err = e.TryEgyptPrivilege(r)
				case "pyramidPrayLvUp":
					err = e.LevelEgyptPyramidPray(r)
				case "autoBuildPyramidAllStone":
					return e.AutoBuildEgyptPyramid(r)
				case "buildPyramid":
					count, ok := message.Integer(obj["count"])
					if !ok || count <= 0 {
						return nil, gameplay.Deny("invalid Egypt pyramid count")
					}
					err = e.BuildEgyptPyramid(r, id, count)
				case "tryUseAutoFight":
					err = e.TryEgyptAutoFight(r)
				case "getAdAward", "watchAllAd":
					return e.ClaimEgyptDailyGift(r, op == "watchAllAd")
				case "refreshRiverGift":
					err = e.RefreshEgyptRiverGift(r)
				case "getRiverGift":
					return e.ClaimEgyptRiverGift(r)
				case "clearAutoRecord":
					err = e.ClearEgyptAutoRecord(r)
				case "teamArriveTile":
					err = e.ArriveEgyptMission(r)
				case "fightFinish":
					err = e.FinishEgyptMissionFight(r)
				case "getTotalTileAward":
					return e.ClaimEgyptMissionTiles(r)
				case "switchMissionChapter":
					err = e.SwitchEgyptMissionChapter(r, id)
				case "getMissionAchieveAward":
					return e.ClaimEgyptMissionAchievement(r, id)
				case "soldierUnlock":
					err = e.UnlockEgyptSoldier(r, id)
				case "stoneUnlock":
					err = e.UnlockEgyptStone(r, id)
				case "stoneLvUp":
					err = e.LevelEgyptStone(r, id)
				case "stoneSettle":
					return e.SettleEgyptStone(r)
				case "collect":
					err = e.CollectEgypt(r)
				case "setTaskFull":
					err = e.SetEgyptTaskFull(r)
				case "finishTask":
					return e.FinishEgyptTask(r)
				case "stepUp":
					err = e.StepEgypt(r)
				case "summonOffline":
					err = e.SettleEgyptSummons(r, nil, true)
				case "buildUnlock":
					err = e.UnlockEgyptBuild(r, id)
				case "buildLevelUp":
					err = e.LevelEgyptBuild(r, id)
				case "childBuildLevelUp", "childBuildAllLevelUp":
					err = e.LevelEgyptChild(r, id, op == "childBuildAllLevelUp")
				case "techUnlock":
					err = e.UnlockEgyptTech(r, id)
				case "godUnlock":
					err = e.UnlockEgyptGod(r, id)
				case "godLevelUp":
					err = e.LevelEgyptGod(r, id)
				case "addWorker":
					count, ok := message.Integer(obj["count"])
					if !ok {
						return nil, gameplay.Deny("invalid Egypt worker count")
					}
					err = e.AddEgyptWorker(r, id, count)
				}
				return map[string]any{}, err
			})
		})
	}
}
