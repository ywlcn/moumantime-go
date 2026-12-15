package gameplay

import "shiguang/pkg/storage"

// OtherAssist and OtherAssistTip consume this projection. Candidate slots
// and locked property rolls are private and do not appear in the result.
func (e *Engine) PublicAssist(r *storage.Role) ([]any, error) {
	list := []any{}
	for _, slot := range e.Config.Tables["AssistSlot"] {
		id := slot.N("tid")
		if slot.N("type") != 0 || Get(r, Key(10093, id)) == 0 {
			continue
		}
		lv, name, quality := Get(r, Key(4093, id)), Get(r, Key(5093, id)), Get(r, Key(3093, id))
		props := []any{}
		if name != 0 {
			if e.Config.Get("AssistName", name).N("slot") != id || e.Config.Get("AssistLevel", lv) == nil || e.Config.Get("AssistQuality", quality) == nil {
				return nil, Deny("invalid persisted advisor")
			}
			for _, p := range e.Config.Tables["AssistPropLib"] {
				pid := p.N("tid")
				if p.N("slot") != id || Get(r, Key(25093, pid)) == 0 {
					continue
				}
				_, _, value, err := e.assistProperty(r, p)
				if err != nil {
					return nil, err
				}
				props = append(props, map[string]any{"prop": pid, "index": Get(r, Key(6093, pid)), "value": value})
			}
		}
		list = append(list, map[string]any{"tid": id, "name": name, "lv": lv, "quality": quality, "propList": props})
	}
	return list, nil
}
