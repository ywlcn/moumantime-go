package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strconv"
)

func (m *Module) registerInventExhibition(reg *message.Registry) {
	for _, op := range []string{"exhibit", "replaceExhibit", "removeExhibit", "activateBook", "claimBookMilestone", "getRankList"} {
		reg.Register("invent", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			var ranks []*storage.Role
			if op == "getRankList" {
				obj, _ := message.Object(q.Data)
				tid, ok := message.Integer(obj["tid"])
				if !ok || m.Context.Engine.Config.Get("Invent", tid) == nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "unknown invention ranking definition")}, nil
				}
				var er error
				ranks, er = m.Context.Store.DisplayRankingProjection(storage.RankingProjection{Attributes: []string{"1061", "640002004", strconv.FormatInt(gameplay.Key(11333, tid), 10)}, Data: []string{gameplay.InventBestKey, gameplay.InventRecordsKey}})
				if er != nil {
					return message.Result{}, er
				}
			}
			return m.inventMutation(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid invention exhibition request")
				}
				integer := func(key string) (int64, error) {
					v, ok := message.Integer(obj[key])
					if !ok || v <= 0 {
						return 0, gameplay.Deny("invalid invention exhibition id")
					}
					return v, nil
				}
				switch op {
				case "exhibit", "replaceExhibit", "removeExhibit":
					want := 3
					if op == "removeExhibit" {
						want = 2
					}
					if len(obj) != want {
						return nil, gameplay.Deny("invalid exhibition arguments")
					}
					kind, er := integer("typeTid")
					if er != nil {
						return nil, er
					}
					slot, er := integer("slotTid")
					if er != nil {
						return nil, er
					}
					var id int64
					if op != "removeExhibit" {
						id, er = integer("inventId")
						if er != nil {
							return nil, er
						}
					}
					return map[string]any{}, m.Context.Engine.InventExhibit(r, op, id, kind, slot)
				case "activateBook", "claimBookMilestone", "getRankList":
					if len(obj) != 1 {
						return nil, gameplay.Deny("invalid invention book arguments")
					}
					key := "inventTid"
					if op == "claimBookMilestone" {
						key = "milestoneTid"
					}
					if op == "getRankList" {
						key = "tid"
					}
					id, er := integer(key)
					if er != nil {
						return nil, er
					}
					if op == "getRankList" {
						return m.Context.Engine.InventRank(r, ranks, id)
					}
					if op == "activateBook" {
						return map[string]any{}, m.Context.Engine.InventActivateBook(r, id)
					}
					return map[string]any{}, m.Context.Engine.InventClaimBookMilestone(r, id)
				}
				return nil, gameplay.Deny("unknown invention exhibition operation")
			})
		})
	}
}
