package gameplay

import "fmt"

// Old worlds have no trustworthy server encoded in their sequential union ID.
func (e *Engine) UnionServerID(g *UnionData) int64 {
	if g != nil && g.ServerID > 0 {
		return g.ServerID
	}
	return e.ServerID()
}

func (e *Engine) unionServerName(g *UnionData) string {
	id := e.UnionServerID(g)
	if id == e.ServerID() {
		return e.Identity.ServerName()
	}
	if id == 1 {
		return "本地一区"
	}
	return fmt.Sprintf("本地%d区", id)
}
