package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Earlier clients completed these guides even when their type-2 event update
// was refused. Restore only the pending choice, never its reward or selection.
func (e *Engine) RestoreChoiceEvents(r *storage.Role) {
	for _, pair := range [][2]int64{{24, 1008}, {30, 2004}, {31, 2034}, {32, 4001}} {
		id, guide := pair[0], pair[1]
		ready := Get(r, Key(11010, guide)) != 0
		if id == 32 {
			// Guide4001 points to this choice after Mod2024 unlocks. It does
			// not create the event, including on old saves with a finished guide.
			ready = Get(r, Key(2004, 2024)) != 0
		}
		if !ready || Get(r, Key(6010, id)) != 0 || Get(r, Key(23010, id)) != 0 {
			continue
		}
		row := e.Config.Get("MapEvent", id)
		if e.Config.Get("ChooseEvent", id) == nil || row == nil || len(row.A("posList")) == 0 {
			continue
		}
		r.Set(Key(6010, id), 1)
		if Get(r, Key(21010, id)) == 0 {
			r.Set(Key(21010, id), gameconfig.Number(row.A("posList")[0]))
		}
	}
}

// MapChoose commits the zero-based option index sent by MMapEvent.chooseCommit.
// Rewards and completion are saved by the caller in one role transaction.
func (e *Engine) MapChoose(r *storage.Role, id, index int64) (*Award, error) {
	choice, event := e.Config.Get("ChooseEvent", id), e.Config.Get("MapEvent", id)
	if choice == nil || event == nil || event.N("type") != 2 || index < 0 || index >= int64(len(choice.A("options"))) {
		return nil, Deny("invalid event choice")
	}
	option := e.Config.Get("ChooseEventOption", gameconfig.Number(choice.A("options")[index]))
	if option == nil || option.N("event") != id || option.N("map_event") != 0 {
		return nil, Deny("unsupported event option")
	}
	if Get(r, Key(6010, id)) == 0 {
		if err := e.InitializeGuideEvent(r, id); err != nil {
			return nil, err
		}
	}
	key := fmt.Sprintf("map:choice:%d", id)
	status := Get(r, Key(6010, id))
	if state(r)[key] != 0 || Get(r, Key(23010, id)) != 0 || status != 1 && status != 2 {
		return nil, Deny("event choice already completed")
	}
	items, counts := option.A("award_item"), option.A("award_count")
	if len(items) != len(counts) {
		return nil, Deny("invalid choice reward")
	}
	award := NewAward()
	for i, item := range items {
		if err := e.Grant(r, award, gameconfig.Number(item), gameconfig.Number(counts[i])); err != nil {
			return nil, err
		}
	}
	state(r)[key] = option.N("tid")
	r.Set(Key(23010, id), 1)
	r.Set(Key(6010, id), 4)
	return award, nil
}
