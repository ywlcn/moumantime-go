package gameplay

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

//go:embed catalogs/special_activity_rewards.json
var specialActivityCatalogJSON []byte

type specialRewardTier struct {
	ID        int64
	Threshold int64
	Rewards   ActivitySlots
}
type specialAdActivity struct {
	ID         int64
	Name       string
	Type       int64
	Unlock     int64
	DailyLimit int64
	Tiers      []specialRewardTier
}
type specialShopOffer struct {
	Name  string
	Offer ActivityOffer
}
type specialTreasurePrize struct {
	ID     int64
	Item   int64
	Count  int64
	Weight int64
	Rare   bool
}
type specialBowlPrize struct{ ID, Item, Count, Weight, Gear int64 }
type specialChaosCompose struct {
	Period       int64
	Normal, Rare []ActivityPrize
}
type specialActivityCatalog struct {
	SixCampBuffs       []sixCampBuffDefinition
	SixCampBuffWindows [][3]int64
	GreatNation        []specialRewardTier
	FreeAds            []specialAdActivity
	JoyShops           map[int64][]specialShopOffer
	SkyAchievements    []joySkyAchievement
	SkyTreasure        []specialTreasurePrize
	Bowl               []specialBowlPrize
	ChaosCompose       specialChaosCompose
	ChaosCaves         map[int64]ActivityPrize
	MeritThresholds    []int64
	MeritRewards       []int64
	RankTiers          map[string][][3]int64
	Parameters         map[string]map[string]string
	FixedRewards       map[string]int64
	PetQuality         []map[string]any
	HorseEventRewards  []int64
}

var specialActivities = loadSpecialActivityCatalog()
var specialCatalogVersion = fmt.Sprintf("%x", sha256.Sum256(specialActivityCatalogJSON))[:16]

func loadSpecialActivityCatalog() specialActivityCatalog {
	var out specialActivityCatalog
	if err := json.Unmarshal(specialActivityCatalogJSON, &out); err != nil {
		panic(fmt.Errorf("special activity catalog: %w", err))
	}
	return out
}
func specialFreeAd(id int64) specialAdActivity {
	for _, activity := range specialActivities.FreeAds {
		if activity.ID == id {
			return activity
		}
	}
	return specialAdActivity{}
}
func specialShopOffers(id int64) []ActivityOffer {
	out := []ActivityOffer{}
	for _, row := range specialActivities.JoyShops[id] {
		out = append(out, row.Offer)
	}
	return out
}
func specialShopName(id, mall int64) string {
	for _, row := range specialActivities.JoyShops[id] {
		if row.Offer.ID == mall {
			return row.Name
		}
	}
	return "兑换"
}

func specialRankAmount(key string, rank int64) int64 {
	for _, tier := range specialActivities.RankTiers[key] {
		if rank >= tier[0] && rank <= tier[1] {
			return tier[2]
		}
	}
	return 0
}

// Callers may overlay protocol-specific fields without mutating shared config.
func specialParameters(key string) map[string]string {
	out := map[string]string{}
	for k, v := range specialActivities.Parameters[key] {
		out[k] = v
	}
	return out
}

func specialPetValues(key string) []int64 {
	out := []int64{}
	for _, raw := range strings.Split(specialActivities.Parameters["PetFight"][key], "|") {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			panic("invalid PetFight parameter: " + key)
		}
		out = append(out, n)
	}
	return out
}
func specialPetScore(round int64) int64 {
	v := specialPetValues("rank_score")
	return v[min(max(round-1, 0), int64(len(v)-1))]
}

func specialFixedReward(key string) int64 { return specialActivities.FixedRewards[key] }
func specialFixedRewardString(key string) string {
	return fmt.Sprintf("101000=%d", specialFixedReward(key))
}
