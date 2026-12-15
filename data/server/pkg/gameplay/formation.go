package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const FormationKey = "formation:presets"

type Formation struct {
	Index             int64              `json:"index" msgpack:"index"`
	Used              bool               `json:"used" msgpack:"used"`
	Unlock            bool               `json:"unlock" msgpack:"unlock"`
	Giants            []int64            `json:"giants" msgpack:"giants"`
	Pet               map[int64]int64    `json:"pet" msgpack:"pet"`
	Ploy              map[int64][2]int64 `json:"ploy" msgpack:"ploy"`
	CarTid            int64              `json:"carTid" msgpack:"carTid"`
	Power             int64              `json:"power" msgpack:"power"`
	FirePowerMaxLevel int64              `json:"firePowerMaxLevel" msgpack:"firePowerMaxLevel"`
	ArmourMaxLevel    int64              `json:"armourMaxLevel" msgpack:"armourMaxLevel"`
}
type FormationInfo struct {
	Formations []Formation `json:"formations" msgpack:"formations"`
}

func (e *Engine) formationUnlocked(r *storage.Role, index int64) bool {
	levels := e.Config.Constants.A("FORMATION_UNLOCK")
	return index >= 1 && index <= int64(len(levels)) && Get(r, 5001) >= gameconfig.Number(levels[index-1])
}

func (e *Engine) captureFormation(r *storage.Role, f *Formation) {
	f.Giants = make([]int64, 25)
	f.Power = 0
	for slot := int64(1); slot <= 25; slot++ {
		id := Get(r, Key(1024, slot))
		f.Giants[slot-1] = id
		if id > 0 {
			f.Power += Get(r, Key(52099, id))
		}
	}
	f.CarTid = Get(r, 2098)
	f.Pet = map[int64]int64{}
	f.Ploy = map[int64][2]int64{}
	for slot := int64(1); slot <= 3; slot++ {
		f.Pet[slot] = Get(r, Key(13071, slot))
		f.Ploy[slot] = [2]int64{Get(r, Key(3122, slot)), Get(r, Key(2122, slot))}
	}
}

// Sync retains inactive configurations and tracks ordinary equipment edits on
// the used preset. New slots start empty; no ownership or unlock is granted.
func (e *Engine) FormationSync(r *storage.Role) error {
	p, err := readPrivate[FormationInfo](r, FormationKey)
	if err != nil {
		return err
	}
	if len(p.Formations) == 0 {
		for i := int64(1); i <= 3; i++ {
			f := Formation{Index: i, Used: i == 1, Giants: make([]int64, 25), Pet: map[int64]int64{}, Ploy: map[int64][2]int64{1: {0, 0}, 2: {0, 0}, 3: {0, 0}}}
			p.Formations = append(p.Formations, f)
		}
	}
	if len(p.Formations) != 3 {
		return fmt.Errorf("invalid saved formation count")
	}
	used := 0
	for i := range p.Formations {
		f := &p.Formations[i]
		if f.Index != int64(i+1) {
			return fmt.Errorf("invalid saved formation index")
		}
		f.Unlock = e.formationUnlocked(r, f.Index)
		if f.Used {
			used++
			e.captureFormation(r, f)
		}
	}
	if used != 1 {
		return fmt.Errorf("invalid active formation count")
	}
	return writePrivate(r, FormationKey, p)
}

func (e *Engine) FormationData(r *storage.Role) (FormationInfo, error) {
	return readPrivate[FormationInfo](r, FormationKey)
}

func (e *Engine) applyFormation(r *storage.Role, f Formation) error {
	if len(f.Giants) != 25 {
		return Deny("invalid saved giant slots")
	}
	slots := make([]int64, 25)
	for i := range slots {
		slots[i] = int64(i + 1)
	}
	if err := e.SetCombatTeam(r, slots, f.Giants); err != nil {
		return err
	}
	if f.CarTid != 0 && (e.Config.Get("Car", f.CarTid) == nil || Get(r, Key(1098, f.CarTid)) == 0) {
		return Deny("car unavailable")
	}
	r.Set(2098, f.CarTid)
	pets, petSlots, ploys, levels := []int64{}, []int64{}, []int64{}, []int64{}
	for slot := int64(1); slot <= 3; slot++ {
		if id := f.Pet[slot]; id > 0 {
			pets = append(pets, id)
			petSlots = append(petSlots, slot)
		}
		if p := f.Ploy[slot]; p[0] > 0 {
			ploys = append(ploys, p[0])
			levels = append(levels, p[1])
		}
	}
	return e.SetFormationPetPloy(r, pets, petSlots, ploys, levels)
}

func (e *Engine) ToggleFormation(r *storage.Role, index int64) error {
	if !e.formationUnlocked(r, index) {
		return Deny("formation locked")
	}
	if err := e.FormationSync(r); err != nil {
		return err
	}
	p, err := e.FormationData(r)
	if err != nil {
		return err
	}
	if p.Formations[index-1].Used {
		return nil
	}
	if err = e.SettleProduction(r); err != nil {
		return err
	}
	if err = e.applyFormation(r, p.Formations[index-1]); err != nil {
		return err
	}
	for i := range p.Formations {
		p.Formations[i].Used = p.Formations[i].Index == index
	}
	return writePrivate(r, FormationKey, p)
}

// Parallel arrays replace the complete pet/strategy recommendation, including
// empty arrays when the client has no eligible unlocked items.
func (e *Engine) SetFormationPetPloy(r *storage.Role, pets, slots, ploys, levels []int64) error {
	if len(pets) != len(slots) || len(ploys) != len(levels) || len(pets) > 3 || len(ploys) > 3 {
		return Deny("invalid recommendation arrays")
	}
	seenPets, seenSlots, seenPloys := map[int64]bool{}, map[int64]bool{}, map[int64]bool{}
	for i, id := range pets {
		slot := slots[i]
		row := e.Config.Get("PetSlot", slot)
		pet := e.Config.Get("Pet", id)
		if row == nil || pet == nil || id <= 0 || seenPets[id] || seenSlots[slot] || Get(r, Key(1071, id)) == 0 {
			return Deny("pet unavailable")
		}
		if Get(r, Key(2004, 970)) == 0 || row.N("mod") != 0 && Get(r, Key(2004, row.N("mod"))) == 0 {
			return Deny("pet slot locked")
		}
		if e.petEvolve(id, Get(r, Key(33071, id))) == nil {
			return Deny("invalid pet evolution")
		}
		seenPets[id], seenSlots[slot] = true, true
	}
	for i, id := range ploys {
		row := e.Config.Get("Ploy", id)
		slot := row.N("childType")
		if row == nil || slot < 1 || slot > 3 || seenPloys[slot] || levels[i] < 1 || levels[i] > Get(r, Key(16122, id)) || Get(r, Key(2004, 5005)) == 0 {
			return Deny("strategy unavailable")
		}
		if len(r.Data[PloyKey]) > 0 {
			inventory, err := ployRead(r)
			if err != nil {
				return err
			}
			if inventory[id][levels[i]] < 1 {
				return Deny("formation strategy no longer owned at requested level")
			}
		}
		seenPloys[slot] = true
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	for _, p := range e.Config.Tables["Pet"] {
		r.Set(Key(7071, p.N("tid")), 0)
	}
	for slot := int64(1); slot <= 3; slot++ {
		r.Set(Key(13071, slot), 0)
		r.Set(Key(3122, slot), 0)
		r.Set(Key(2122, slot), 0)
	}
	for i, id := range pets {
		r.Set(Key(13071, slots[i]), id)
		r.Set(Key(7071, id), slots[i])
	}
	for i, id := range pets {
		if err := e.ValidatePetHolyFormation(r, id, slots[i]); err != nil {
			return err
		}
	}
	for i, id := range ploys {
		slot := e.Config.Get("Ploy", id).N("childType")
		r.Set(Key(3122, slot), id)
		r.Set(Key(2122, slot), levels[i])
		r.Set(Key(10122, slot), e.Sec())
	}
	return nil
}

func (e *Engine) FormationBattleTeam(r *storage.Role, index int64) (battle.Team, error) {
	team := battle.Team{}
	if !e.formationUnlocked(r, index) {
		return team, Deny("formation locked")
	}
	if err := e.FormationSync(r); err != nil {
		return team, err
	}
	p, err := e.FormationData(r)
	if err != nil {
		return team, err
	}
	// Build on an isolated role so synchronizing an inactive preset cannot alter
	// equipment, production timestamps, or the currently used formation.
	b, err := json.Marshal(r)
	if err != nil {
		return team, err
	}
	var snapshot storage.Role
	if err = json.Unmarshal(b, &snapshot); err != nil {
		return team, err
	}
	if err = e.applyFormation(&snapshot, p.Formations[index-1]); err != nil {
		return team, err
	}
	team.Bonuses = e.godhoodBattleBonuses(&snapshot)
	team.Skills = e.combinationCombatSkills(&snapshot)
	for slot := int64(1); slot <= 25; slot++ {
		if id := Get(&snapshot, Key(1024, slot)); id > 0 {
			g, er := e.combatGiant(&snapshot, id, slot)
			if er != nil {
				return team, er
			}
			team.Giants = append(team.Giants, g)
			team.Attack += g.Attack
			team.HP += g.HP
		}
	}
	if len(team.Giants) == 0 {
		return team, Deny("empty formation")
	}
	if err = e.companionTeam(&snapshot, &team); err != nil {
		return team, err
	}
	for slot := int64(1); slot <= 3; slot++ {
		if id := Get(&snapshot, Key(3122, slot)); id > 0 {
			for _, raw := range e.Config.Get("Ploy", id).A("fight_skill") {
				team.Skills = append(team.Skills, battle.ExtraSkill{Tid: gameconfig.Number(raw), Level: Get(&snapshot, Key(2122, slot)), Passive: true})
			}
		}
	}
	return team, nil
}
