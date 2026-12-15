package gameconfig

// ModuleUnlockPlan contains only immutable configuration. Loaded catalogs and
// returned plans must not be mutated; role values are evaluated on each pass.
type ModuleUnlockPlan struct {
	ID, UnlockKey, StampKey, OpenDay int64
	Known, Early                     bool
	Kind, Argument, Target           int64
	Condition                        any
}

func (c *Catalog) buildModuleUnlockPlans() []ModuleUnlockPlan {
	plans := make([]ModuleUnlockPlan, 0, len(c.Tables["Mod"]))
	for _, source := range c.Tables["Mod"] {
		id := source.N("tid")
		p := ModuleUnlockPlan{ID: id, UnlockKey: id*100000 + 2004, StampKey: id*100000 + 4004, Condition: source["unlock_con"]}
		// Preserve the old scan's distinction: condition comes from each source
		// row, while the day gate uses Get (last duplicate ID wins).
		row := c.Get("Mod", id)
		p.Known = row != nil
		p.OpenDay = row.N("open_day")
		p.Early = id == 114 || id == 5030 || id == 902 || id == 149
		var args []any
		if con, ok := p.Condition.([]any); ok && len(con) == 2 {
			p.Kind = Number(con[0])
			args, _ = con[1].([]any)
		}
		p.Target = 999999999
		if len(args) > 0 {
			p.Argument = Number(args[0])
			p.Target = p.Argument
		}
		if c.Get("Con", p.Kind)["ret"] == "bool" {
			p.Target = 1
		}
		plans = append(plans, p)
	}
	return plans
}

func (c *Catalog) ModuleUnlockPlans() []ModuleUnlockPlan {
	if c.moduleUnlockPlans != nil {
		return c.moduleUnlockPlans
	}
	// Hand-built mutable test catalogs retain live configuration semantics.
	return c.buildModuleUnlockPlans()
}
