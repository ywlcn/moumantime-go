package gameplay

// Deployment identity never replaces gameplay-generated tournament brackets.
func (e *Engine) ServerID() int64     { return e.Identity.ServerID() }
func (e *Engine) GroupID() int64      { return e.Identity.GroupID() }
func (e *Engine) ServerList() []int64 { return e.Identity.ServerList() }
