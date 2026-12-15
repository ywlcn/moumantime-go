package gameconfig

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

type Row map[string]any

func (r Row) N(k string) int64 { return Number(r[k]) }
func Number(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int:
		return int64(x)
	case int64:
		return x
	case json.Number:
		n, _ := strconv.ParseInt(string(x), 10, 64)
		return n
	}
	return 0
}
func (r Row) A(k string) []any { v, _ := r[k].([]any); return v }
func (r Row) B(k string) bool  { v, _ := r[k].(bool); return v }

type Catalog struct {
	Tables            map[string][]Row
	Index             map[string]map[int64]Row
	Constants         Row
	buildLevels       map[[2]int64]Row
	carLevels         map[[2]int64]Row
	petPotentialRuns  []PetPotentialRun
	moduleUnlockPlans []ModuleUnlockPlan
	giantEffects      map[int64][]Row
	giantSkins        map[int64][]Row
	giantSkinEffects  map[int64][]Row
	giantNodes        map[int64][]Row
	giantComboMembers map[int64][]Row
	comboSkillLevels  map[int64][]Row
	effectStats       map[int64]effectStat
	propStats         map[int64]propStat
	propChildren      map[int64][]int64
}

// Load pins and checks the exact extracted config release before business code uses it.
func Load(dir string) (*Catalog, error) {
	b, e := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if e != nil {
		return nil, e
	}
	var m struct {
		ConfigVersion int `json:"configVersion"`
		Tables        []struct {
			Name, File, SHA256 string
			Keys               []int64
		}
	}
	if e = json.Unmarshal(b, &m); e != nil {
		return nil, e
	}
	if m.ConfigVersion != 556 {
		return nil, fmt.Errorf("unsupported configuration %d", m.ConfigVersion)
	}
	wanted := map[string]bool{}
	wanted["NameLib"] = true
	wanted["TransportRegion"] = true
	wanted["TransportSpecialty"] = true
	for _, name := range []string{"Snake", "SnakeChapter", "SnakeMap"} {
		wanted[name] = true
	}
	wanted["FirePowerArmourGiantLv"] = true
	wanted["FirePowerArmourEffectLv"] = true
	wanted["FirePowerArmourLv"] = true
	wanted["FirePowerArmour"] = true
	wanted["MallConfig"] = true
	wanted["RechargePrice"] = true
	wanted["LocalActivityMall"] = true
	wanted["FourSeaBoat"] = true
	wanted["EvergrandeTribute"] = true
	wanted["EvergrandeTributeUpgrade"] = true
	wanted["EvergrandeLandName"] = true
	for _, name := range []string{"HouseInfo", "EvergrandeEventNpc", "EvergrandeCustomerName"} {
		wanted[name] = true
	}
	for _, name := range []string{"FiveHill", "FiveHillMonster", "FiveHillTileType", "FiveHillPlayerState"} {
		wanted[name] = true
	}
	for _, name := range []string{"EvergrandeLand", "EvergrandeLandWeight", "EvergrandeEstate", "EvergrandeLev", "EvergrandeEvent", "EvergrandeBSEventOption", "EvergrandeWord", "FourSeaMap", "FourSeaPoint", "FourSeaRobber", "FourSeaCity", "FourSeaEnvoy", "FourSeaIntelligence", "TeamWestLandMission", "TeamWestLandMap", "TeamWestLandEvent", "TeamWestLandChest", "TeamWestLandHelper", "TeamWestLandBuff"} {
		wanted[name] = true
	}
	wanted["FightExtraEffect"] = true
	for _, name := range []string{"RelativeWordTemplate", "RelativeWords", "RelativeKizuna"} {
		wanted[name] = true
	}
	wanted["MajorPowersSeat"] = true
	wanted["MajorPowersDecree"] = true
	wanted["MajorPowersHelperRewards"] = true
	wanted["LeaderTitleType"] = true
	for _, name := range []string{"TangMarket", "TangMarketBuildLv", "TangMarketPublicizeLv", "TangMarketTrainLv", "TangMarketStar", "TangMarketAppoint", "TangMarketTaskType", "TangMarketPart", "TangMarketTask", "TangMarketTaskStage"} {
		wanted[name] = true
	}
	for _, name := range []string{"Horse", "HorseSkill", "HorseRaceArena", "HorseRaceLev"} {
		wanted[name] = true
	}
	wanted["AssistBuildGroup"] = true
	wanted["AssistGiantGroup"] = true
	wanted["WorldConflictNpc"] = true
	wanted["GreatNationTask"] = true
	wanted["GreatNationTheme"] = true
	wanted["MarketCustomer"] = true
	wanted["ItemMerge"] = true
	wanted["TimeTask"] = true
	wanted["TimeTaskCon"] = true
	wanted["Ploy"] = true
	wanted["InventBookMilestone"] = true
	wanted["InventTradeQuality"] = true
	for _, name := range []string{"LycheeBuff", "LycheeRoute", "LycheeRank", "LycheeFacade", "LycheeDonate", "LycheeCity", "LycheeCarSkin"} {
		wanted[name] = true
	}
	for _, name := range []string{"EgyptMissionAchieve", "EgyptMissionArea", "EgyptMissionChapter", "EgyptMissionMoraleShow", "EgyptMissionTeam", "EgyptMissionTile", "EgyptMissionTileType", "LimitTimePrivilege"} {
		wanted[name] = true
	}
	for _, name := range []string{"StoneConfig", "StoneLv", "EgyptPyramid", "EgyptPyramidAchieve", "EgyptPyramidPray"} {
		wanted[name] = true
	}
	for _, name := range []string{"TeamPveDifficulty", "TeamPve", "TeamPveBoss", "TeamPveBox", "TeamPveBuff", "TeamPveItem"} {
		wanted[name] = true
	}
	for _, name := range []string{"SongArea", "SongAreaLv", "SongTitleLv", "SongCarLv", "SongCarPart", "SongCarPartLv", "SongCity", "SongCityInvest", "SongFollowType", "SongFollowPos", "SongGoodsBase", "SongGoodsBuy", "SongGoodsSell", "SongCityDistance", "SongTask", "SongTaskType", "SongYear", "SongCityType", "SongAutoLine", "SongDynastyEvent", "SongAutoStop", "SongRecommendLine"} {
		wanted[name] = true
	}
	for _, name := range []string{"EgyptBuild", "EgyptBuildLv", "EgyptBuildSummon", "EgyptChildCount", "EgyptStep", "EgyptStepNeed", "EgyptTech", "EgyptTask", "EgyptTaskType", "EgyptSoldierType", "EgyptSoldier", "EgyptGod", "EgyptGodsPray"} {
		wanted[name] = true
	}
	wanted["PloySmallType"] = true
	wanted["PloyDeduce"] = true
	wanted["PloyIllustrate"] = true
	wanted["PloyResonance"] = true
	for _, name := range []string{"BestPloyGroup", "mythAndAuxiliary", "MythPloyFront", "MythPloySkill", "AuxiliaryPloyLevel", "MythSkillEffect", "EconomyMythSkillEffect", "EconomyPloyActiveSkill", "EconomyPloyMythSkill"} {
		wanted[name] = true
	}
	for _, name := range []string{"InventProject", "InventInvestLv", "InventBlueprint", "InventBlueprintQuality", "InventQuality", "InventDecompose", "InventWarehouseExpand", "InventProjectShow", "InventScore", "InventScoreGroup", "InventScoreEntry"} {
		wanted[name] = true
	}
	for _, name := range []string{"RuneBox", "RuneTotem", "RuneTiledUnlock", "RuneStone", "RuneStonePiece", "RuneStonePieceValue"} {
		wanted[name] = true
	}
	for _, name := range []string{"ChaosJourneyArea", "ChaosJourneyRewardEvent", "ChaosJourneyEventType", "ChaosJourneyPveEventNpc", "ChaosJourneyMallEventNpc", "ChaosJourneyPveEventNpcDialog", "ChaosJourneyZhaoBao"} {
		wanted[name] = true
	}
	wanted["UnionJob"] = true
	wanted["Rank"] = true
	wanted["Bless"] = true
	wanted["ChatChannel"] = true
	wanted["ChatEmote"] = true
	wanted["Facility"] = true
	wanted["BuildSeat"] = true
	wanted["BuildGame"] = true
	wanted["BuildGameType"] = true
	wanted["MoBeiSlot"] = true
	wanted["MoBeiSlotType"] = true
	wanted["MoBeiGroupType"] = true
	wanted["PowerGuideType"] = true
	wanted["MapType"] = true
	wanted["LeaderFigure"] = true
	wanted["Mail"] = true
	wanted["Shop"] = true
	wanted["ShopType"] = true
	wanted["ButlerShop"] = true
	wanted["AssistantFigure"] = true
	wanted["ButlerFun"] = true
	wanted["ButlerType"] = true
	wanted["Tool"] = true
	wanted["Achieve"] = true
	wanted["AchieveTask"] = true
	wanted["AchieveTaskType"] = true
	wanted["ElectricalTask"] = true
	wanted["ElectricalTaskReward"] = true
	wanted["PetSuit"] = true
	wanted["PetRandom"] = true
	wanted["PetSlot"] = true
	wanted["PetSkill"] = true
	wanted["PetPotential"] = true
	wanted["PetFightSkillLv"] = true
	wanted["RiverAttr"] = true
	wanted["GiantStarResonanceLevel"] = true
	wanted["Privilege"] = true
	for _, name := range []string{"LeaderHead", "LeaderBorder", "LeaderBubble", "LeaderBadge"} {
		wanted[name] = true
	}
	wanted["RunMa"] = true
	wanted["EmbassySeat"] = true
	wanted["EmbassyAppoint"] = true
	for _, name := range []string{"EventTriggerTime", "EventPack", "AppointEvent"} {
		wanted[name] = true
	}
	for _, name := range []string{"SeaTradeSlot", "SeaTradeShip", "SeaTradeShipReward", "SeaTradeReward", "SeaTradeRewardPool", "GiantTeamType"} {
		wanted[name] = true
	}
	wanted["ResRushType"] = true
	wanted["ResRushTask"] = true
	wanted["ResRushAchieve"] = true
	for _, name := range []string{"RocketConstellation", "RocketLaunchSite", "RocketMake", "RocketNpcGiant", "RocketPlanetAppear", "RocketPlanetName", "RocketPlanetQuality", "RocketPlanetSpec", "GalaxyEmpireFlag"} {
		wanted[name] = true
	}
	wanted["WonderPopularityLv"] = true
	wanted["Wonder"] = true
	wanted["ItemPower"] = true
	wanted["WonderAchievement"] = true
	wanted["Astrology"] = true
	for _, name := range []string{"AstrologySkill", "AstrologyStepLv", "AstrologyTask"} {
		wanted[name] = true
	}
	wanted["Book"] = true
	wanted["BookChapter"] = true
	for _, name := range []string{"BookLevelCost", "BookStarCost", "BookSuit", "BookProtect"} {
		wanted[name] = true
	}
	wanted["SchoolSeat"] = true
	wanted["School"] = true
	wanted["SchoolBook"] = true
	wanted["SchoolTrendStep"] = true
	wanted["HomeLessTask"] = true
	wanted["HolyPetStar"] = true
	for _, name := range []string{"UnionEvaluate", "Invent", "InventType", "InventSlot", "InventProp", "InventEffect"} {
		wanted[name] = true
	}
	for _, name := range []string{"HelperDrop", "OpinionLv", "OpinionBuild", "OpinionSoldierType", "OpinionRank"} {
		wanted[name] = true
	}
	for _, name := range []string{"Treasure", "TreasureBuild", "TreasureCombine", "TreasureCombineLv", "TreasureEffectItem", "TreasurePropItem", "TreasurePropPool", "TreasurePropQuality", "TreasurePropSlot", "TreasureQuality", "TreasureRate", "TreasureStarUp"} {
		wanted[name] = true
	}
	for _, name := range []string{"SchoolStep", "SchoolChild", "SchoolChildLv", "SchoolStar", "SchoolOfficer", "SchoolMission", "SchoolMissionTrend", "SchoolAchieve"} {
		wanted[name] = true
	}
	wanted["SchoolTask"] = true
	wanted["SchoolTaskType"] = true
	for _, name := range []string{"Ceremony", "CeremonyDraw", "LeaderTitle", "SageRecord", "LeaderTitleType", "HonoursAchieveType", "HonoursAchieveTask", "ActivityEnum"} {
		wanted[name] = true
	}
	for _, name := range []string{"TradeBuild", "TradeChapter", "TradeMission", "TradeProduct", "TradeAchieve"} {
		wanted[name] = true
	}
	for _, name := range []string{"Monster", "MonsterReward", "FightBoss", "FightBossDamage", "UnionBossStage", "UnionBossDmgAward"} {
		wanted[name] = true
	}
	wanted["ModPreview"] = true
	wanted["JoylifeState"] = true
	wanted["JoylifeEquipment"] = true
	wanted["JoylifeTripod"] = true
	wanted["JoylifeMission"] = true
	wanted["JoylifeMissionEvent"] = true
	wanted["JoylifeMissionNpc"] = true
	wanted["JoylifeUpgrade"] = true
	wanted["JoylifePeak"] = true
	wanted["JoylifePvpPlace"] = true
	wanted["JoyLifeJobType"] = true
	wanted["JoyLifeAttr"] = true
	wanted["JoylifeSaveWorldBuild"] = true
	wanted["WarNpcRate"] = true
	wanted["WarAward"] = true
	wanted["WarRobber"] = true
	wanted["WarProcess"] = true
	wanted["WarCityLevel"] = true
	wanted["GrabLv"] = true
	wanted["GrabSoldierEvent"] = true
	wanted["GrabLeaderEvent"] = true
	wanted["GrabCollectEvent"] = true
	wanted["WarTilePos"] = true
	wanted["GrabPersonalEvent"] = true
	wanted["GrabEventType"] = true
	wanted["YanFireChat"] = true
	for _, name := range []string{"YanFireCity", "YanFireCamp", "YanFireOffcierLv", "YanFireCityType"} {
		wanted[name] = true
	}
	for _, name := range []string{"SixCampType", "SixCampTile", "SixCampCity", "SixCampTileType", "SixCampNpc"} {
		wanted[name] = true
	}
	for _, name := range []string{"Trophy", "TrophyType", "TrophyRoad", "RedEnvelope", "WarCity", "WarMap", "WarOfficial", "WarTrainLv", "WarTrainStep", "WarSoldierNpc", "GrabMassEvent"} {
		wanted[name] = true
	}
	for _, name := range []string{"Union", "UnionFlag", "UnionBuild", "UnionBuildReward", "GreatWall", "Bargain", "Mastery", "MasteryLv", "MasteryAgeSkill", "Craft", "CraftEffect", "FixProp"} {
		wanted[name] = true
	}
	for _, name := range []string{"Pet", "PetEvolve", "PetEvolveStage", "SchoolChild", "FeastOpen", "FeastCrop", "FeastAreaSlot", "FeastArea", "FeastLv", "FeastDish", "FeastDishQuality", "FeastJoinBanquet", "FeastDishType"} {
		wanted[name] = true
	}
	for _, n := range []string{"ProdWorthPower", "PVPReward", "Mate", "MateTask", "MateSkin", "MateLove", "MateLoveLv", "MateQualityEffect", "MateArtSkill", "MateExchange", "AssistLearn", "AssistLevel", "AssistQuality", "AssistQualityType", "AssistName", "AssistSlot", "AssistSuit", "AssistPropLib", "AssistEffect"} {
		wanted[n] = true
	}
	for _, n := range []string{"RiftChapter", "RiftStage", "RiftOpenType", "TowerMission", "TowerScan", "TowerPack", "MarketLv", "ClimbRank", "ClimbReward", "ClimbStage"} {
		wanted[n] = true
	}
	for _, n := range []string{"HuntAnimal", "HuntFake", "HuntLib", "BoxReward", "BoxGears", "BoxAgeReward", "Tour", "Car", "CarStar", "CarStarLevel", "Market", "WareHouse"} {
		wanted[n] = true
	}
	for _, name := range []string{"WonderlandMap", "WonderlandIsland", "WonderlandBoat", "WonderlandMonster"} {
		wanted[name] = true
	}
	wanted["UnionCongratulate"] = true
	wanted["SystemRedPacket"] = true
	wanted["Season"] = true
	wanted["SeasonActivityScoreType"] = true
	for _, name := range []string{"SeasonActivityScore", "SeasonScoreType", "SeasonScoreMod", "SeasonTaskGroup"} {
		wanted[name] = true
	}
	wanted["FightSpeed"] = true
	wanted["HouseProtect"] = true
	for _, n := range []string{"GiveWineType", "GiveWineLevel", "GiantNode", "GiantStage", "GiantQualityUp", "GiantCombination", "GiantCombinationMember", "GiantCombinationSkill", "GiantCombinationSkillLv", "HouseEvent"} {
		wanted[n] = true
	}
	for _, n := range []string{"GiantEquip", "GiantGodhood", "GiantGodhoodLv", "GiantGodhoodStage", "GiantGodhoodEngraving", "GiantGodhoodDemon", "GiantSkinEffect"} {
		wanted[n] = true
	}
	for _, n := range []string{"Task", "TaskType", "Guide", "ComTask", "StoryChapter", "DailyTaskBox", "Con", "Item", "Build", "BuildLv", "Leader", "LeaderAge", "Age", "Skill", "Effect", "Prop", "Factory", "ProdShow", "Share", "HouseItem", "HouseItemQuality", "HouseLevelUp", "HouseLv", "HouseSuit", "HouseSuitType", "HouseScene", "HouseChapter", "FightSkill", "FightEffect", "FightBuff", "GiantTeam", "GiantSkin", "MissionFight", "MissionChapter", "MissionAchieve", "Soldier", "SoldierType", "Giant", "GiantBreakThrough", "GiantEffect", "GiantStar", "GiantStarAdd", "GiantVisit", "GiantVisitChapter", "GiantVisitGuarantee", "GiantVisitFakeRandom", "AwardPack", "AwardItem", "PeopleChart", "PeopleAge", "ComLv", "Tech", "Mod", "MapEvent", "EventTriggerNode", "MapEventPos", "ConstGame"} {
		wanted[n] = true
	}
	wanted["ChooseEvent"] = true
	wanted["WonderlandChoose"] = true
	wanted["WonderlandBox"] = true
	wanted["BuildLvBatch"] = true
	wanted["ChooseEventOption"] = true
	c := &Catalog{Tables: map[string][]Row{}, Index: map[string]map[int64]Row{}}
	for _, entry := range m.Tables {
		if !wanted[entry.Name] {
			continue
		}
		if !filepath.IsLocal(entry.File) || filepath.Base(entry.File) != entry.File {
			return nil, fmt.Errorf("unsafe config path")
		}
		b, e = os.ReadFile(filepath.Join(dir, entry.File))
		if e != nil {
			return nil, e
		}
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != entry.SHA256 {
			return nil, fmt.Errorf("config checksum mismatch: %s", entry.Name)
		}
		if entry.Name == "ConstGame" {
			if e = json.Unmarshal(b, &c.Constants); e != nil {
				return nil, e
			}
		} else {
			var rows []Row
			if e = json.Unmarshal(b, &rows); e != nil {
				return nil, e
			}
			c.Tables[entry.Name] = rows
			c.Index[entry.Name] = map[int64]Row{}
			for i, r := range rows {
				id := r.N("tid")
				if len(entry.Keys) == len(rows) {
					id = entry.Keys[i]
				}
				if _, ok := c.Index[entry.Name][id]; ok {
					return nil, fmt.Errorf("duplicate %s tid", entry.Name)
				}
				c.Index[entry.Name][id] = r
			}
		}
		delete(wanted, entry.Name)
	}
	if len(wanted) > 0 {
		return nil, fmt.Errorf("required config missing: %v", wanted)
	}
	c.indexBuildLevels()
	c.indexCarLevels()
	c.indexGiantEffects()
	c.indexGiantCombat()
	c.indexPropTree()
	c.petPotentialRuns = groupPetPotential(c.Tables["PetPotential"])
	c.moduleUnlockPlans = c.buildModuleUnlockPlans()
	return c, nil
}
func (c *Catalog) indexGiantEffects() {
	c.giantEffects = map[int64][]Row{}
	for _, row := range c.Tables["GiantEffect"] {
		id := row.N("giant")
		c.giantEffects[id] = append(c.giantEffects[id], row)
	}
}
func (c *Catalog) GiantEffects(id int64) ([]Row, bool) {
	if c == nil || c.giantEffects == nil {
		return nil, false
	}
	return c.giantEffects[id], true
}
func (c *Catalog) Get(table string, id int64) Row { return c.Index[table][id] }

// The pinned catalog is indexed once before publication, retaining the original
// row and first-match semantics of the former linear lookup.
func (c *Catalog) indexBuildLevels() {
	c.buildLevels = make(map[[2]int64]Row, len(c.Tables["BuildLv"]))
	for _, row := range c.Tables["BuildLv"] {
		key := [2]int64{row.N("$build"), row.N("lv")}
		if _, exists := c.buildLevels[key]; !exists {
			c.buildLevels[key] = row
		}
	}
}

func (c *Catalog) BuildLevel(id, level int64) Row {
	if c.buildLevels != nil {
		return c.buildLevels[[2]int64{id, level}]
	}
	// Small hand-built catalogs used by callers/tests need no mutable lazy cache.
	for _, row := range c.Tables["BuildLv"] {
		if row.N("$build") == id && row.N("lv") == level {
			return row
		}
	}
	return nil
}
