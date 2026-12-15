package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"shiguang/pkg/storage"
	"sort"
)

const SpecialOfferPackActivityID int64 = 869
const QixiRechargeActivityID int64 = 870

//go:embed catalogs/promotional_activities.json
var promotionalActivityJSON []byte

type promotionalPack struct {
	ID         int64
	Name, Icon string
}
type promotionalCatalog struct {
	Version     int
	Definitions []ActivityDefinition
	Packs       []promotionalPack
	Parameters  map[string]string
}

var promotionalActivities = func() promotionalCatalog {
	var c promotionalCatalog
	if err := json.Unmarshal(promotionalActivityJSON, &c); err != nil {
		panic(err)
	}
	if c.Version != 1 || len(c.Definitions) != 2 || len(c.Packs) == 0 {
		panic("invalid promotional catalog")
	}
	seen := map[int64]bool{}
	for _, d := range c.Definitions {
		if seen[d.ID] || !((d.ID == 869 && d.Type == 267 && d.Child == 0) || (d.ID == 870 && d.Type == 104 && d.Child == 5)) {
			panic("invalid promotional identity")
		}
		seen[d.ID] = true
	}
	return c
}()

func promotionalActivityDefinitions() []ActivityDefinition { return promotionalActivities.Definitions }

// Called only by creditRecharge after verified fulfilment, inside its role
// transaction and LimitedReceipt. Historical total VIP experience is not a
// campaign balance; failed/replayed payments never reach this hook twice.
func (e *Engine) creditPromotionalRecharge(r *storage.Role, amount int64) error {
	if amount <= 0 || !e.activityOpen() || Get(r, Key(2004, 1002)) == 0 || !e.rotationAllows(QixiRechargeActivityID) {
		return nil
	}
	p, err := e.activityProgress(r, QixiRechargeActivityID)
	if err != nil {
		return err
	}
	if amount > math.MaxInt64-p.Recharge || amount > 9007199254740991-p.Recharge {
		return Deny("promotional recharge overflow")
	}
	p.Recharge += amount
	for _, d := range promotionalActivities.Definitions {
		if d.ID == QixiRechargeActivityID {
			for _, c := range d.Conditions {
				p.Progress[c.ID] = p.Recharge
			}
		}
	}
	return saveActivityProgress(r, QixiRechargeActivityID, p)
}

func (e *Engine) decoratePromotionalActivity(d ActivityDefinition, detail map[string]any) {
	if d.ID != SpecialOfferPackActivityID && d.ID != QixiRechargeActivityID {
		return
	}
	dc := detail["detailConfig"].(map[string]any)
	common := dc["commonConfig"].(map[string]any)
	if d.ID == SpecialOfferPackActivityID {
		ext, association := []any{}, []any{}
		for _, p := range promotionalActivities.Packs {
			ext = append(ext, map[string]any{"id": p.ID, "icon": p.Icon, "unlock": "0"})
			association = append(association, map[string]any{"id": p.ID, "mallIdList": fmt.Sprint(p.ID)})
			for _, v := range common["mallConfig"].([]any) {
				m := v.(map[string]any)["mallTempMsg"].(map[string]any)
				id, _ := activityNumber(m["id"])
				if id == p.ID {
					m["name"] = p.Name
					m["shopType"] = int64(267)
				}
			}
		}
		raw, _ := json.Marshal(map[string]any{"mallExtParamList": ext, "itemAssociationList": association})
		dc["uniqueConfig"] = string(raw)
	} else {
		params := []any{}
		keys := []string{}
		for k := range promotionalActivities.Parameters {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			params = append(params, map[string]any{"param": k, "value": promotionalActivities.Parameters[k]})
		}
		common["paramConfig"] = params
		for _, v := range common["conditionConfig"].([]any) {
			row := v.(map[string]any)
			row["title"] = "累充积分达到 {0}"
			row["desc"] = "活动期间累充积分达到 {0}"
		}
		for _, v := range common["mallConfig"].([]any) {
			v.(map[string]any)["mallTempMsg"].(map[string]any)["name"] = "星河每日礼"
		}
	}
}
