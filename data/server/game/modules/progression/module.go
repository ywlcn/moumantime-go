package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
)

type Module struct {
	Context *message.Context
	horseMu sync.Mutex
	// Serializes heartbeat-triggered res-rush sampling so concurrent sockets
	// cannot pile TransactionMany calls onto MySQL and freeze every event loop.
	rushSampleMu sync.Mutex
}

func (*Module) Name() string { return "progression" }
func integers(v any) ([]int64, error) {
	a, ok := v.([]any)
	if !ok {
		return nil, gameplay.Deny("expected integer list")
	}
	out := make([]int64, len(a))
	for i, v := range a {
		n, ok := message.Integer(v)
		if !ok {
			return nil, gameplay.Deny("invalid integer")
		}
		out[i] = n
	}
	return out, nil
}
func (m *Module) RegisterHandlers(reg *message.Registry) {
	reg.ActivityClosed = m.Context.Engine.ActivityClosed
	m.registerRecharge(reg)
	m.registerResRush(reg, "")
	m.registerFormation(reg)
	m.registerPets(reg)
	m.registerBless(reg)
	m.registerRoleCache(reg)
	m.registerUnions(reg)
	m.registerUnionHonor(reg)
	m.registerUnionShareGift(reg, unionAccount)
	m.registerUnionDuelRewards(reg)
	m.registerFiveHillGifts(reg)
	m.registerFiveHillSocialQueries(reg)
	m.registerFiveHillAskHelp(reg)
	m.registerFiveHillFightRecords(reg)
	m.registerFiveHillEventRecords(reg)
	m.registerFiveHillLocal(reg)
	m.registerEvergrande(reg)
	m.registerFourSeaBoats(reg)
	m.registerFourSeaTeams(reg)
	m.registerTeamWestLandTeam(reg)
	m.registerTeamWestLandMark(reg)
	m.registerTeamWestLandMonsterQuery(reg)
	m.registerTeamWestLandLogs(reg)
	m.registerBudoGuessReward(reg)
	m.registerBudoReport(reg)
	m.registerBudoFightDetail(reg)
	m.registerBudoChampions(reg)
	m.registerBudoLocal(reg)
	m.registerWarTraining(reg)
	m.registerWarMass(reg, unionAccount)
	m.registerWarHistory(reg, unionAccount)
	m.registerWarRecord(reg, unionAccount)
	m.registerWarPersonal(reg, unionAccount)
	m.registerWarPersonalCallback(reg, unionAccount)
	m.registerWarPublicCollect(reg, unionAccount)
	m.registerMajorHelper(reg, unionAccount)
	m.registerWarCommand(reg, unionAccount)
	m.registerWarOfficial(reg, unionAccount)
	m.registerWarLeader(reg, unionAccount)
	m.registerWarSupply(reg)
	m.registerWarMovement(reg, unionAccount)
	m.registerWarIntel(reg, unionAccount)
	m.registerWarSurvey(reg, unionAccount)
	m.registerWarAttackSnapshot(reg, unionAccount)
	m.registerWarBoxes(reg, unionAccount)
	m.registerWarPreview(reg, unionAccount)
	m.registerWarHome(reg, unionAccount)
	m.registerWarCapital(reg, unionAccount)
	m.registerWarAbandon(reg, unionAccount)
	m.registerWarOrders(reg, unionAccount)
	m.registerWarAutoFinish(reg, unionAccount)
	m.registerWarRankClaims(reg, unionAccount)
	m.registerWarRankConfig(reg)
	m.registerWarRobber(reg, unionAccount)
	m.registerWarSituation(reg, unionAccount)
	m.registerWarAssault(reg, unionAccount)
	m.registerSixCampBase(reg, unionAccount)
	m.registerSixCampVariants(reg, unionAccount)
	m.registerSixCampPeakBootstrap(reg, unionAccount)
	m.registerSixCampPeakCheer(reg, unionAccount)
	m.registerSixCampPeakGuess(reg, unionAccount)
	m.registerSixCampMilitary(reg, unionAccount)
	m.registerSixCampUI(reg, unionAccount)
	m.registerSixCampMovement(reg, unionAccount)
	m.registerSixCampTiles(reg, unionAccount)
	m.registerSixCampBattle(reg, unionAccount)
	m.registerSixCampReports(reg, unionAccount)
	m.registerSixCampRoster(reg, unionAccount)
	m.registerSixCampCommand(reg, unionAccount)
	m.registerSixCampRecord(reg, unionAccount)
	m.registerSixCampHome(reg, unionAccount)
	m.registerSixCampAutoSummon(reg, unionAccount)
	m.registerSixCampAutoItems(reg, unionAccount)
	m.registerSixCampAutoSpeed(reg, unionAccount)
	m.registerSixCampVote(reg, unionAccount)
	m.registerSixCampHunt(reg, unionAccount)
	m.registerSixCampRanking(reg, unionAccount)
	m.registerSixCampPreTeam(reg, unionAccount)
	m.registerSixCampFloorAward(reg, unionAccount)
	m.registerSixCampWorship(reg, unionAccount)
	m.registerSkyBattleTeam(reg, unionAccount)
	m.registerSkyBattleRooms(reg, unionAccount)
	m.registerSkyBattlePresence(reg, unionAccount)
	m.registerSkyBattleTakeover(reg, unionAccount)
	m.registerSkyBattleMove(reg, unionAccount)
	m.registerSkyBattleFloor(reg, unionAccount)
	m.registerSkyBattleFight(reg, unionAccount)
	m.registerSkyBattleBalance(reg)
	m.registerSkyBattleSettle(reg, unionAccount)
	m.registerSkyBattleRoster(reg, unionAccount)
	m.registerSkyBattleGuess(reg, unionAccount)
	m.registerSkyBattleOrder(reg, unionAccount)
	m.registerYanFireBase(reg)
	m.registerYanFireBattle(reg)
	m.registerYanFireCombat(reg)
	m.registerYanFireEconomy(reg)
	m.registerYanFireGifts(reg)
	m.registerYanFireGovernance(reg)
	m.registerYanFireSettlement(reg)
	m.registerYanFireScoreboard(reg)
	m.registerYanFireLevel(reg)
	m.registerYanFireSupplies(reg)
	m.registerYanFireAutomatic(reg)
	m.registerYanFireAssist(reg)
	m.registerYanFireJungle(reg)
	m.registerJoyLifeSkyTreasure(reg)
	m.registerJoyLifePractice(reg, unionAccount)
	m.registerJoyLifePVPEnd(reg, unionAccount)
	m.registerJoyLifeWorship(reg, unionAccount)
	m.registerJoyLifeEnergy(reg)
	m.registerJoyLifeEquipment(reg)
	m.registerJoyLifePVE(reg)
	m.registerJoyLifeEvents(reg)
	m.registerJoyLifeBattle(reg)
	m.registerJoyLifeState(reg)
	m.registerJoyLifeCivilization(reg)
	m.registerChaosJourneyExplore(reg)
	m.registerChaosJourneyProgress(reg)
	m.registerChaosJourneyCityInfo(reg, unionAccount)
	m.registerChaosJourneyUnionRegionCount(reg, unionAccount)
	m.registerChaosJourneyExchange(reg, unionAccount)
	m.registerChaosJourneyCompose(reg)
	m.registerChaosJourneyCityGroups(reg, unionAccount)
	m.registerChaosJourneyCityBuild(reg, unionAccount)
	m.registerChaosJourneyCities(reg, unionAccount)
	m.registerChaosJourneyCityBattle(reg, unionAccount)
	m.registerChaosJourneyCityReports(reg, unionAccount)
	m.registerChaosJourneyCityRoster(reg, unionAccount)
	m.registerChaosJourneyCityLeave(reg)
	m.registerChaosJourneyCityTop(reg, unionAccount)
	m.registerChaosJourneyCityScore(reg, unionAccount)
	m.registerChaosJourneyCityStrategy(reg, unionAccount)
	m.registerChaosJourneyHelp(reg, unionAccount)
	m.registerChaosJourneyRumor(reg, unionAccount)
	m.registerChaosJourneyFinalRank(reg, unionAccount)
	m.registerUnionAreaWarFoundation(reg, unionAccount)
	m.registerUnionAreaWarDragon(reg, unionAccount)
	m.registerUnionAreaWarFinal(reg, unionAccount)
	m.registerUnionAreaWarTreasure(reg, unionAccount)
	m.registerUnionAreaWarReports(reg, unionAccount)
	m.registerUnionAreaWarCities(reg, unionAccount)
	m.registerUnionAreaWarBuild(reg, unionAccount)
	m.registerUnionAreaWarBootstrap(reg, unionAccount)
	m.registerUnionAreaWarScene(reg, unionAccount)
	m.registerWonderlandFoundation(reg, unionAccount)
	m.registerSeasonQuery(reg)
	m.registerActivityRedPacket(reg, unionAccount)
	m.registerSystemRedPacket(reg, unionAccount)
	m.registerUnionCongratulate(reg, unionAccount)
	m.registerWonderlandRelic(reg, unionAccount)
	m.registerWonderlandBatch(reg, unionAccount)
	m.registerWonderlandPvp(reg, unionAccount)
	m.registerWonderlandRecords(reg, unionAccount)
	m.registerJoyLifeProfile(reg)
	m.registerJoyLifeMount(reg, unionAccount)
	m.registerJoyLifeGovernance(reg, unionAccount)
	m.registerJoyLifePVPEntry(reg, unionAccount)
	m.registerJoyLifePVPReports(reg, unionAccount)
	m.registerMonster(reg)
	m.registerAdvancedResearch(reg)
	m.registerMainline(reg)
	m.registerTrade(reg)
	m.registerCeremony(reg)
	m.registerChat(reg)
	m.registerMobeiSignup(reg)
	m.registerMajorPowersEntry(reg)
	m.registerSeaTrade(reg)
	m.registerZhuolu(reg)
	m.registerFeast(reg)
	m.registerLuckCard(reg)
	m.registerLoveForever(reg)
	m.registerWithYou(reg)
	m.registerChineseChess(reg)
	m.registerSnake(reg)
	m.registerCastSword(reg)
	m.registerSeaTreasure(reg)
	m.registerJigsawPuzzle(reg)
	m.registerVoyageBuild(reg)
	m.registerLotteryWheel(reg)
	m.registerTransport(reg)
	m.registerMusterArmy(reg)
	m.registerFairyRabbit(reg)
	m.registerKyoto(reg)
	m.registerRocketMake(reg)
	m.registerLaurel(reg)
	m.registerRocketExplore(reg)
	m.registerLionTreasure(reg)
	m.registerTreasureHunting(reg)
	m.registerSonOfGods(reg)
	m.registerRunMa(reg)
	m.registerEmbassy(reg)
	m.registerRelatives(reg)
	m.registerAstrology(reg)
	m.registerMapFigure(reg)
	m.registerMail(reg)
	m.registerShop(reg)
	m.registerBuildSettings(reg)
	m.registerDecorate(reg)
	m.registerOtherCollections(reg)
	m.registerAchievements(reg)
	m.registerElectricalTasks(reg)
	m.registerBuildGames(reg)
	m.registerAssistantPreferences(reg)
	m.registerPowerGuide(reg)
	m.registerWonderAppearance(reg)
	m.registerSchoolSeats(reg)
	m.registerSchoolBooks(reg)
	m.registerSchoolGiants(reg)
	m.registerSchoolGrowth(reg)
	m.registerSchoolSource(reg)
	m.registerSchoolMilestones(reg)
	m.registerSchoolButler(reg)
	m.registerLycheeFoundation(reg)
	m.registerLycheeRoom(reg)
	m.registerLycheeRoster(reg)
	m.registerLycheeBoost(reg)
	m.registerLycheeCombat(reg)
	m.registerLycheeHistory(reg)
	m.registerLycheeRank(reg)
	m.registerSageDivine(reg)
	m.registerSongDevelopment(reg)
	m.registerTangMarketFoundation(reg)
	m.registerTangMarketTasks(reg)
	m.registerTangMarketExtensions(reg)
	m.registerTreasureEquipment(reg)
	m.registerFireArmourGiant(reg)
	m.registerFireArmourEffect(reg)
	m.registerFireArmourLevel(reg)
	m.registerBuildRemaining(reg)
	m.registerPetHoly(reg)
	m.registerPetFight(reg)
	m.registerHelperOpinion(reg)
	m.registerUnionMetadata(reg)
	m.registerRankSummary(reg)
	m.registerActivityRankList(reg)
	m.registerRedeemCodes(reg)
	m.registerAgeRanks(reg)
	m.registerGrades(reg)
	m.registerOtherInvent(reg)
	m.registerWeekCardRound(reg)
	m.registerInventFoundation(reg)
	m.registerInventProduction(reg)
	m.registerInventExhibition(reg)
	m.registerInventTrade(reg)
	m.registerEgypt(reg)
	m.registerTeamPveLobby(reg)
	m.registerTeamPveRewards(reg)
	m.registerPloyDevelopment(reg)
	m.registerPloyNormalProgression(reg)
	m.registerPloyMythProgression(reg)
	m.registerRunes(reg)
	m.registerFightReplay(reg)
	m.registerPrivilegeCards(reg)
	m.registerReleaseCatalogs(reg)
	m.registerGiantResonance(reg)
	m.registerBooks(reg)
	reg.Register("tech", "exchange", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return nil, gameplay.Deny("invalid technology exchange request")
				}
			}
			return m.Context.Engine.ExchangeTechIdle(r)
		})
	})
	reg.Register("build", "buildSeatUnlock", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid building seat request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid building seat id")
			}
			return map[string]any{}, m.Context.Engine.UnlockBuildSeat(r, id)
		})
	})
	reg.Register("build", "buildUnlockFacility", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid facility request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid facility id")
			}
			return map[string]any{}, m.Context.Engine.UnlockFacility(r, id)
		})
	})
	reg.Register("build", "usePeopleAdd", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return map[string]any{}, m.Context.Engine.UsePeopleAdd(r) })
	})
	for _, op := range []string{"autoSummon", "autoCardSummon", "useSummonCard"} {
		reg.Register("build", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 1 {
					return nil, gameplay.Deny("invalid recruitment request")
				}
				if op == "useSummonCard" {
					n, ok := message.Integer(obj["count"])
					if !ok {
						return nil, gameplay.Deny("invalid migration card count")
					}
					return map[string]any{}, m.Context.Engine.UseSummonCard(r, n)
				}
				enabled, ok := obj["check"].(bool)
				if !ok {
					return nil, gameplay.Deny("invalid automatic recruitment setting")
				}
				return map[string]any{}, m.Context.Engine.SetAutoPeople(r, op == "autoCardSummon", enabled)
			})
		})
	}
	for _, op := range []string{"gainOfflineAdAward", "gainOfflineCardAward"} {
		op := op
		reg.Register("build", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return m.Context.Engine.OfflineExtra(r, op == "gainOfflineCardAward")
			})
		})
	}
	reg.Register("build", "settleOfflineAward", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.OfflineAward(r) })
	})
	reg.Register("build", "settleOfflineAwardFinish", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { r.Set(15020, 0); return map[string]any{}, nil })
	})
	reg.Register("peopleChart", "unlock", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid people request")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid people ID")
			}
			if len(obj) != 1 {
				return nil, gameplay.Deny("unexpected people arguments")
			}
			return map[string]any{}, m.Context.Engine.UnlockPeople(r, id)
		})
	})
	for _, op := range []string{"getAgeReward", "getDayReward", "ageShareAward"} {
		op := op
		reg.Register("leader", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				e := m.Context.Engine
				switch op {
				case "ageUp":
					return map[string]any{}, e.AgeUp(r)
				case "getDayReward":
					return e.DayReward(r)
				default:
					obj, err := message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid age reward request")
					}
					id := int64(0)
					if v, ok := obj["tid"]; ok {
						var valid bool
						id, valid = message.Integer(v)
						if !valid {
							return nil, gameplay.Deny("invalid reward ID")
						}
					}
					if op == "ageShareAward" {
						return e.AgeShareAward(r, id)
					}
					return e.AgeReward(r, id)
				}
			})
		})
	}
	for _, op := range []string{"addWorker", "childLvUp"} {
		op := op
		reg.Register("build", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid building request")
				}
				key, countKey := "buildTid", "count"
				if op == "childLvUp" {
					key, countKey = "childTid", "addLv"
				}
				id, ok := message.Integer(obj[key])
				count, valid := message.Integer(obj[countKey])
				if !ok || !valid {
					return nil, gameplay.Deny("invalid building arguments")
				}
				if op == "addWorker" {
					err = m.Context.Engine.AddWorker(r, id, count)
				} else {
					err = m.Context.Engine.FactoryLevel(r, id, count)
				}
				return map[string]any{}, err
			})
		})
	}
	reg.Register("leader", "levelUp", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return map[string]any{}, m.Context.Engine.LeaderLevelUp(r) })
	})
	m.registerSageBless(reg)
	m.registerSageRecord(reg)
	reg.Register("build", "settleResInc", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.SettleResInc(s, q)
	})
	reg.Register("mapEvent", "commit", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) < 1 || len(obj) > 2 {
				return nil, gameplay.Deny("invalid event commit")
			}
			id, validID := message.Integer(obj["tid"])
			if validID && len(obj) == 1 && m.Context.Engine.Config.Get("AppointEvent", id) != nil {
				award, err := m.Context.Engine.CommitMapAppoint(r, id)
				return map[string]any{"award": award}, err
			}
			if validID && len(obj) == 1 {
				if row := m.Context.Engine.Config.Get("MapEvent", id); row != nil && row.N("type") == 4 {
					award, err := m.Context.Engine.CommitSoldierEvent(r, id)
					if err != nil {
						return nil, err
					}
					return map[string]any{"award": award}, nil
				}
			}
			index, validIndex := message.Integer(obj["arg"])
			if !validID || !validIndex {
				return nil, gameplay.Deny("invalid choice arguments")
			}
			award, err := m.Context.Engine.MapChoose(r, id, index)
			return map[string]any{"award": award}, err
		})
	})
	reg.Register("mapEvent", "batchFinish", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 1 {
				return nil, gameplay.Deny("invalid map event batch")
			}
			ids, err := integers(obj["tidList"])
			if err != nil {
				return nil, err
			}
			return m.Context.Engine.MapBatchFinish(r, ids)
		})
	})
	for _, op := range []string{"triggerTime", "start"} {
		reg.Register("mapEvent", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid timed event request")
				}
				id, ok := message.Integer(obj["tid"])
				if !ok {
					return nil, gameplay.Deny("invalid timed event id")
				}
				if op == "triggerTime" {
					if len(obj) != 1 {
						return nil, gameplay.Deny("invalid timed trigger")
					}
					return map[string]any{}, m.Context.Engine.TriggerTime(r, id)
				}
				if row := m.Context.Engine.Config.Get("MapEvent", id); row != nil && row.N("type") == 4 {
					if len(obj) != 1 {
						return nil, gameplay.Deny("invalid soldier event")
					}
					return m.Context.Engine.SoldierEventFight(r, id)
				}
				giants, err := integers(obj["arg"])
				if err != nil || len(obj) != 2 {
					return nil, gameplay.Deny("invalid appointment list")
				}
				return map[string]any{}, m.Context.Engine.StartMapAppoint(r, id, giants)
			})
		})
	}
	for _, route := range [][2]string{{"mapEvent", "triggerNode"}, {"mapEvent", "gainAward"}, {"tech", "research"}, {"tech", "finish"}, {"build", "collect"}, {"build", "buildUnlock"}, {"build", "buildLvUp"}, {"build", "summonPeople"}} {
		route := route
		reg.Register(route[0], route[1], func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				e := m.Context.Engine
				empty := map[string]any{}
				if route[1] == "finish" {
					return empty, e.FinishResearch(r)
				}
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("expected object")
				}
				switch route[1] {
				case "collect":
					ids, err := integers(obj["buildTidL"])
					if err != nil {
						return nil, err
					}
					counts, err := integers(obj["clickCountL"])
					if err != nil {
						return nil, err
					}
					return e.Collect(r, ids, counts)
				case "summonPeople":
					count, ok := message.Integer(obj["count"])
					if !ok {
						return nil, gameplay.Deny("invalid count")
					}
					return empty, e.Summon(r, count)
				}
				key := "tid"
				if route[0] == "build" {
					key = "buildTid"
				}
				id, ok := message.Integer(obj[key])
				if !ok || id <= 0 {
					return nil, gameplay.Deny("invalid ID")
				}
				switch route[1] {
				case "triggerNode":
					return empty, e.Trigger(r, id)
				case "gainAward":
					return e.MapAward(r, id)
				case "research":
					return empty, e.Research(r, id)
				case "buildUnlock":
					return empty, e.UnlockBuild(r, id)
				case "buildLvUp":
					return empty, e.LevelBuild(r, id)
				}
				return nil, gameplay.Deny("unsupported progression operation")
			})
		})
	}
}
