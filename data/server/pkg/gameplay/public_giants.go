package gameplay

import "shiguang/pkg/storage"

func (e *Engine) PublicGiants(r *storage.Role) ([]any, error) {
	list := []any{}
	for _, row := range e.Config.Tables["Giant"] {
		id := row.N("tid")
		if Get(r, Key(1022, id)) == 0 {
			continue
		}
		g, err := e.combatGiant(r, id, 1)
		if err != nil {
			return nil, err
		}
		list = append(list, map[string]any{"tid": id, "skin": g.Skin, "star": Get(r, Key(8022, id)), "lv": max(1, Get(r, Key(2022, id))), "effectTid": e.giantEffect(r, id).N("tid"), "power": Get(r, Key(52099, id))})
	}
	return list, nil
}
