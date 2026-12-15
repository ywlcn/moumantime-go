package gameplay

import (
	"reflect"
	"testing"
)

// Legacy projectors and public wrappers must consume the same catalog as details.
func TestLegacyActivityConstructorsUseCatalog(t *testing.T) {
	constructors := []func() ActivityDefinition{
		anniversaryFundDefinition,
		BudoLocalDefinition,
		castSwordDefinition,
		chineseChessDefinition,
		EvergrandeLocalDefinition,
		fairyRabbitDefinition,
		feastDefinition,
		FiveHillLocalDefinition,
		FourSeaLocalDefinition,
		jigsawPuzzleDefinition,
		kyotoDefinition,
		LaurelDefinition,
		lionTreasureDefinition,
		lotteryWheelDefinition,
		loveForeverDefinition,
		luckCardDefinition,
		musterArmyDefinition,
		rocketDefinition,
		seasonQueryDefinition,
		seaTreasureDefinition,
		snakeDefinition,
		SongRankDefinition,
		sonOfGodsDefinition,
		teamWestLandDefinition,
		transportDefinition,
		treasureHuntingDefinition,
		UnionSameNameActivityDefinition,
		voyageBuildDefinition,
		WeekCardActivityDefinition,
		withYouDefinition,
		wonderlandFundDefinition,
		YanFireFundDefinition,
		zhuoluDefinition,
	}
	for _, construct := range constructors {
		initial := construct()
		t.Run(initial.Name, func(t *testing.T) {
			for i := range activityBase {
				if activityBase[i].ID != initial.ID {
					continue
				}
				original := activityBase[i].Name
				activityBase[i].Name = original + " catalog revision"
				defer func() { activityBase[i].Name = original }()
				current := construct()
				if current.Name != activityBase[i].Name {
					t.Fatal("constructor bypassed catalog")
				}
				expected := activityDefinitionByID(initial.ID)
				if !reflect.DeepEqual(current, expected) {
					t.Fatal("constructor differs from catalog")
				}
				for j := range current.Conditions {
					c := &current.Conditions[j]
					for k := range c.Normal {
						for n := range c.Normal[k] {
							c.Normal[k][n].Count = -1
						}
					}
					for k := range c.Paid {
						for n := range c.Paid[k] {
							for q := range c.Paid[k][n] {
								c.Paid[k][n][q].Count = -1
							}
						}
					}
				}
				for j := range current.Mall {
					for k := range current.Mall[j].Rewards {
						for n := range current.Mall[j].Rewards[k] {
							current.Mall[j].Rewards[k][n].Count = -1
						}
					}
				}
				if !reflect.DeepEqual(construct(), expected) {
					t.Fatal("constructor leaked nested reward mutation into catalog")
				}
				return
			}
			t.Fatal("constructor ID absent from catalog")
		})
	}
}
