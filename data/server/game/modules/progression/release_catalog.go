package progression

import (
	"shiguang/game/message"
	"shiguang/proto"
	"sort"
)

// Local simulation: all entries in the pinned release are published for preview.
// These lists do not grant ownership, bypass module gates or enable purchases.
func (m *Module) registerReleaseCatalogs(reg *message.Registry) {
	for _, module := range []string{"decorate", "book"} {
		reg.Register(module, "releaseRecord", func(s *message.Session, q proto.Request) (message.Result, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return message.Result{Response: proto.Refuse(q.Sequence, "unexpected release query arguments")}, nil
				}
			}
			tables := map[string]string{"unlockBookIds": "Book"}
			if module == "decorate" {
				tables = map[string]string{"unlockHeadIds": "LeaderHead", "unlockBorderIds": "LeaderBorder", "unlockBubbleIds": "LeaderBubble", "unlockBadgeIds": "LeaderBadge"}
			}
			data := map[string]any{}
			for field, table := range tables {
				ids := []int64{}
				for id := range m.Context.Engine.Config.Index[table] {
					if id > 0 {
						ids = append(ids, id)
					}
				}
				sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
				data[field] = ids
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
		})
	}
}
