package gameconfig

// effectStat is the part of an Effect row read on every giant combat pass.
type effectStat struct {
	prop, code int64
}

// indexGiantCombat groups rows the combat pass used to scan once per giant.
// Slices keep the original table order so first/last-match behavior stays.
func (c *Catalog) indexGiantCombat() {
	if c == nil {
		return
	}
	c.giantSkins = map[int64][]Row{}
	for _, row := range c.Tables["GiantSkin"] {
		c.giantSkins[row.N("giant")] = append(c.giantSkins[row.N("giant")], row)
	}
	c.giantSkinEffects = map[int64][]Row{}
	for _, row := range c.Tables["GiantSkinEffect"] {
		c.giantSkinEffects[row.N("giant")] = append(c.giantSkinEffects[row.N("giant")], row)
	}
	c.giantNodes = map[int64][]Row{}
	for _, row := range c.Tables["GiantNode"] {
		stage := c.Get("GiantStage", row.N("stage"))
		if stage == nil {
			continue
		}
		id := stage.N("giant")
		c.giantNodes[id] = append(c.giantNodes[id], row)
	}
	c.giantComboMembers = map[int64][]Row{}
	for _, row := range c.Tables["GiantCombinationMember"] {
		c.giantComboMembers[row.N("giant")] = append(c.giantComboMembers[row.N("giant")], row)
	}
	c.comboSkillLevels = map[int64][]Row{}
	for _, row := range c.Tables["GiantCombinationSkillLv"] {
		id := row.N("combination_tid")
		c.comboSkillLevels[id] = append(c.comboSkillLevels[id], row)
	}
	c.effectStats = make(map[int64]effectStat, len(c.Tables["Effect"]))
	for _, row := range c.Tables["Effect"] {
		c.effectStats[row.N("tid")] = effectStat{prop: row.N("prop"), code: row.N("code_range")}
	}
}

func (c *Catalog) GiantSkins(id int64) []Row {
	if c == nil {
		return nil
	}
	if c.giantSkins != nil {
		return c.giantSkins[id]
	}
	var rows []Row
	for _, row := range c.Tables["GiantSkin"] {
		if row.N("giant") == id {
			rows = append(rows, row)
		}
	}
	return rows
}

func (c *Catalog) GiantSkinEffects(id int64) []Row {
	if c == nil {
		return nil
	}
	if c.giantSkinEffects != nil {
		return c.giantSkinEffects[id]
	}
	var rows []Row
	for _, row := range c.Tables["GiantSkinEffect"] {
		if row.N("giant") == id {
			rows = append(rows, row)
		}
	}
	return rows
}

func (c *Catalog) GiantNodes(id int64) []Row {
	if c == nil {
		return nil
	}
	if c.giantNodes != nil {
		return c.giantNodes[id]
	}
	var rows []Row
	for _, row := range c.Tables["GiantNode"] {
		stage := c.Get("GiantStage", row.N("stage"))
		if stage != nil && stage.N("giant") == id {
			rows = append(rows, row)
		}
	}
	return rows
}

func (c *Catalog) GiantComboMembers(id int64) []Row {
	if c == nil {
		return nil
	}
	if c.giantComboMembers != nil {
		return c.giantComboMembers[id]
	}
	var rows []Row
	for _, row := range c.Tables["GiantCombinationMember"] {
		if row.N("giant") == id {
			rows = append(rows, row)
		}
	}
	return rows
}

func (c *Catalog) ComboSkillLevels(group int64) []Row {
	if c == nil {
		return nil
	}
	if c.comboSkillLevels != nil {
		return c.comboSkillLevels[group]
	}
	var rows []Row
	for _, row := range c.Tables["GiantCombinationSkillLv"] {
		if row.N("combination_tid") == group {
			rows = append(rows, row)
		}
	}
	return rows
}

type propStat struct {
	owner, trunc int64
	percent      bool
}

// indexPropTree records owner/trunc and belong-children in table order.
// Production totals used to scan every Prop row once per output.
func (c *Catalog) indexPropTree() {
	if c == nil {
		return
	}
	c.propStats = make(map[int64]propStat, len(c.Tables["Prop"]))
	c.propChildren = map[int64][]int64{}
	for _, row := range c.Tables["Prop"] {
		id := row.N("tid")
		c.propStats[id] = propStat{owner: row.N("owner"), trunc: row.N("trunc"), percent: row.B("percent")}
		if belong := row.N("belong"); belong != 0 {
			c.propChildren[belong] = append(c.propChildren[belong], id)
		}
	}
}

// PropStat reports owner and trunc without a string-key lookup.
func (c *Catalog) PropStat(id int64) (owner, trunc int64, percent, ok bool) {
	if c == nil || c.propStats == nil {
		return 0, 0, false, false
	}
	stat, ok := c.propStats[id]
	if !ok {
		return 0, 0, false, false
	}
	return stat.owner, stat.trunc, stat.percent, true
}

// PropChildren lists properties whose belong is id, in table order.
// A nil index means the caller should scan the Prop table (hand-built catalogs).
func (c *Catalog) PropChildren(id int64) ([]int64, bool) {
	if c == nil || c.propChildren == nil {
		return nil, false
	}
	return c.propChildren[id], true
}

// EffectStat reports a known effect's prop and code_range without a string-key lookup.
func (c *Catalog) EffectStat(id int64) (prop, code int64, ok bool) {
	if c == nil || c.effectStats == nil {
		return 0, 0, false
	}
	stat, ok := c.effectStats[id]
	if !ok {
		return 0, 0, false
	}
	return stat.prop, stat.code, true
}
