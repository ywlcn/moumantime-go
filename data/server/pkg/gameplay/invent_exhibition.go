package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// A historical copy is recorded only by real research or actual acquisition.
// Decomposition or transfer does not erase that legitimately obtained best.
const InventBestKey = "invent:best"

func (e *Engine) inventSlotAvailable(r *storage.Role, typeID, slotID int64) error {
	if err := e.inventAvailable(r); err != nil {
		return err
	}
	kind, slot := e.Config.Get("InventType", typeID), e.Config.Get("InventSlot", slotID)
	if kind == nil || slot == nil || Get(r, Key(8333, slotID)) == 0 {
		return Deny("invention exhibition slot locked")
	}
	if err := e.Require(r, kind["unlock_con"], 0); err != nil {
		return err
	}
	return e.Require(r, slot["unlock_con"], 0)
}

func (e *Engine) InventExhibit(r *storage.Role, op string, id, typeID, slotID int64) error {
	if err := e.inventSlotAvailable(r, typeID, slotID); err != nil {
		return err
	}
	records, err := readPrivate[map[int64]InventPublic](r, InventRecordsKey)
	if err != nil {
		return err
	}
	key := Key(7333, typeID*100+slotID)
	oldID := Get(r, key)
	if op == "removeExhibit" {
		if oldID == 0 {
			return nil
		}
		old, ok := records[oldID]
		if !ok || old.State != 2 || old.TypeTid != typeID || old.SlotTid != slotID {
			return Deny("invalid exhibited invention")
		}
		if err = e.SettleProduction(r); err != nil {
			return err
		}
		old.State = 1
		old.TypeTid = 0
		old.SlotTid = 0
		records[oldID] = old
		r.Set(key, 0)
		return writePrivate(r, InventRecordsKey, records)
	}
	if op != "exhibit" && op != "replaceExhibit" {
		return Deny("invalid exhibition operation")
	}
	v, ok := records[id]
	def := e.Config.Get("Invent", v.Tid)
	if !ok || v.ID != id || def == nil || def.N("type") != typeID || def.N("slot_type") != slotID {
		return Deny("owned invention does not fit exhibition slot")
	}
	if oldID == id && v.State == 2 && v.TypeTid == typeID && v.SlotTid == slotID {
		return nil
	}
	if v.State != 1 || v.TypeTid != 0 || v.SlotTid != 0 {
		return Deny("invention is not in warehouse")
	}
	if op == "exhibit" && oldID != 0 {
		return Deny("exhibition slot occupied")
	}
	if err = e.SettleProduction(r); err != nil {
		return err
	}
	if oldID != 0 {
		old, exists := records[oldID]
		if !exists || old.State != 2 || old.TypeTid != typeID || old.SlotTid != slotID {
			return Deny("invalid replaced invention")
		}
		old.State = 1
		old.TypeTid = 0
		old.SlotTid = 0
		records[oldID] = old
	}
	v.State = 2
	v.TypeTid = typeID
	v.SlotTid = slotID
	records[id] = v
	r.Set(key, id)
	return writePrivate(r, InventRecordsKey, records)
}

func (e *Engine) InventActivateBook(r *storage.Role, id int64) error {
	if err := e.inventAvailable(r); err != nil {
		return err
	}
	if e.Config.Get("Invent", id) == nil {
		return Deny("unknown invention book")
	}
	if Get(r, Key(9333, id)) != 0 {
		return nil
	}
	if Get(r, Key(10333, id)) == 0 || Get(r, Key(11333, id)) <= 0 {
		return Deny("invention book has not been researched")
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(Key(9333, id), true)
	r.Set(Key(10333, id), false)
	return nil
}

func (e *Engine) inventBookCount(r *storage.Role, kind int64) int64 {
	var n int64
	for _, def := range e.Config.Tables["Invent"] {
		if def.N("type") == kind && Get(r, Key(9333, def.N("tid"))) != 0 {
			n++
		}
	}
	return n
}

func (e *Engine) InventClaimBookMilestone(r *storage.Role, id int64) error {
	if err := e.inventAvailable(r); err != nil {
		return err
	}
	row := e.Config.Get("InventBookMilestone", id)
	if row == nil {
		return Deny("unknown invention milestone")
	}
	if Get(r, Key(12333, id)) != 0 {
		return nil
	}
	if e.inventBookCount(r, row.N("type")) < row.N("need_count") {
		return Deny("invention milestone requirements not met")
	}
	for _, prior := range e.Config.Tables["InventBookMilestone"] {
		if prior.N("type") == row.N("type") && prior.N("need_count") < row.N("need_count") && Get(r, Key(12333, prior.N("tid"))) == 0 {
			return Deny("claim prior invention milestone first")
		}
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(Key(12333, id), true)
	return nil
}

func (e *Engine) InventRank(actor *storage.Role, roles []*storage.Role, tid int64) (any, error) {
	if err := e.inventAvailable(actor); err != nil {
		return nil, err
	}
	if e.Config.Get("Invent", tid) == nil {
		return nil, Deny("unknown invention ranking definition")
	}
	type entry struct {
		player int64
		invent InventPublic
	}
	rows := []entry{}
	for _, role := range roles {
		if Get(role, 1061) != Get(actor, 1061) || Get(role, Key(2004, 6400)) == 0 {
			continue
		}
		best, err := readPrivate[map[int64]InventPublic](role, InventBestKey)
		if err != nil {
			return nil, err
		}
		v, found := best[tid]
		records, err := readPrivate[map[int64]InventPublic](role, InventRecordsKey)
		if err != nil {
			return nil, err
		}
		// Existing legitimately owned records can appear without inventing missing
		// historical instances from a standalone score attribute.
		for _, r := range records {
			if r.Tid == tid && (!found || r.Score > v.Score) {
				v = r
				found = true
			}
		}
		if !found || v.ID <= 0 || v.ID > 9007199254740991 || v.Tid != tid || v.Score <= 0 || v.Score > Get(role, Key(11333, tid)) {
			continue
		}
		rows = append(rows, entry{role.ID, v})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].invent.Score != rows[j].invent.Score {
			return rows[i].invent.Score > rows[j].invent.Score
		}
		return rows[i].player < rows[j].player
	})
	list := []any{}
	var mine any
	for i, r := range rows {
		item := map[string]any{"rank": int64(i + 1), "playerId": r.player, "invent": r.invent}
		if len(list) < 100 {
			list = append(list, item)
		}
		if r.player == actor.ID {
			mine = item
		}
	}
	return map[string]any{"list": list, "myRank": mine}, nil
}
