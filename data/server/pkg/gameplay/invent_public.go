package gameplay

import "shiguang/pkg/storage"

// Instance records are authoritative server data. The original client stores
// only the equipped instance ID in attribute7333; definitions/cards are not
// interchangeable with an owned instance. Future invent mutations share this
// canonical records key rather than synthesizing records during a public read.
const InventRecordsKey = "invent:records"

type InventProp struct {
	Prop  int64 `json:"prop" msgpack:"prop"`
	Value int64 `json:"value" msgpack:"value"`
}
type InventPublic struct {
	ID                 int64        `json:"id" msgpack:"id"`
	Tid                int64        `json:"tid" msgpack:"tid"`
	State              int64        `json:"state" msgpack:"state"`
	TypeTid            int64        `json:"typeTid" msgpack:"typeTid"`
	SlotTid            int64        `json:"slotTid" msgpack:"slotTid"`
	EffectID           int64        `json:"effectId" msgpack:"effectId"`
	PropList           []InventProp `json:"propList" msgpack:"propList"`
	Power              int64        `json:"power" msgpack:"power"`
	Score              int64        `json:"score" msgpack:"score"`
	Locked             bool         `json:"locked" msgpack:"locked"`
	Tradeable          bool         `json:"tradeable" msgpack:"tradeable"`
	TradeCooldownEnd   int64        `json:"tradeCooldownEnd" msgpack:"tradeCooldownEnd"`
	ListingSaleEndTime int64        `json:"listingSaleEndTime,omitempty" msgpack:"listingSaleEndTime,omitempty"`
}

func (e *Engine) PublicInventInfo(target *storage.Role) (any, error) {
	if len(e.Config.Tables["InventType"]) == 0 || len(e.Config.Tables["InventSlot"]) == 0 {
		return nil, Deny("invention configuration unavailable")
	}
	records, err := readPrivate[map[int64]InventPublic](target, InventRecordsKey)
	if err != nil {
		return nil, err
	}
	slots := []any{}
	seen := map[int64]bool{}
	for _, kind := range e.Config.Tables["InventType"] {
		for _, slot := range e.Config.Tables["InventSlot"] {
			typeID, slotID := kind.N("tid"), slot.N("tid")
			key := typeID*100 + slotID
			unlocked := Get(target, Key(8333, slotID)) != 0
			eligible, checkErr := e.Check(target, kind["unlock_con"], 0)
			if checkErr != nil {
				return nil, checkErr
			}
			unlocked = unlocked && eligible
			item := map[string]any{"typeTid": typeID, "slotTid": slotID, "unlocked": unlocked}
			if id := Get(target, Key(7333, key)); id != 0 {
				v, exists := records[id]
				definition := e.Config.Get("Invent", v.Tid)
				if !exists || seen[id] || !unlocked || v.ID != id || id <= 0 || id > 9007199254740991 || definition == nil || definition.N("type") != typeID || definition.N("slot_type") != slotID || v.State != 2 || v.TypeTid != typeID || v.SlotTid != slotID || len(v.PropList) > 20 {
					return nil, Deny("invalid persisted invention exhibition")
				}
				seen[id] = true
				power := int64(0)
				if v.EffectID != 0 {
					effect := e.Config.Get("InventEffect", v.EffectID)
					if effect == nil {
						return nil, Deny("unknown exhibited invention effect")
					}
					power += effect.N("power")
				}
				for _, prop := range v.PropList {
					row := e.Config.Get("InventProp", prop.Prop)
					if row == nil || prop.Value < 0 || row.N("power_rate") < 0 || row.N("power_rate") > 0 && prop.Value > (9007199254740991-power)/row.N("power_rate") {
						return nil, Deny("invalid exhibited invention property")
					}
					power += prop.Value * row.N("power_rate")
				}
				v.Power = power
				if v.PropList == nil {
					v.PropList = []InventProp{}
				}
				item["invent"] = v
			}
			slots = append(slots, item)
		}
	}
	return map[string]any{"slotList": slots}, nil
}
