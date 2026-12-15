package progression

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
)

func (m *Module) registerSeaTreasure(reg *message.Registry) {
	var nonceMu sync.Mutex
	for _, op := range []string{"enter", "explore", "oneKeyExplore", "selectBigReward"} {
		reg.Register("seaTreasure", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid sea treasure request")}, nil
			}
			want := 1
			if op == "selectBigReward" {
				want = 2
			}
			id, ok := message.Integer(obj["activityId"])
			if !ok || len(obj) != want || id != gameplay.SeaTreasureActivityID {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid sea treasure activity")}, nil
			}
			var choices []gameplay.SeaTreasureSelect
			if op == "selectBigReward" {
				list, ok := obj["bigRewardSelects"].([]any)
				if !ok || len(list) < 1 || len(list) > 4 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid sea treasure choices")}, nil
				}
				for _, v := range list {
					x, er := message.Object(v)
					if er != nil || len(x) != 3 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid sea treasure choice")}, nil
					}
					a, aa := message.Integer(x["roundCfgId"])
					b, bb := message.Integer(x["slotIndex"])
					c, cc := message.Integer(x["itemIndex"])
					if !aa || !bb || !cc {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid sea treasure choice numbers")}, nil
					}
					choices = append(choices, gameplay.SeaTreasureSelect{RoundCfgID: a, SlotIndex: b, ItemIndex: c})
				}
			}
			nonceMu.Lock()
			if !gameplay.SeaTreasureNonceLive(s.SeaTreasureRequestNonce, m.Context.Engine.Sec()) {
				var b [16]byte
				_, err = rand.Read(b[:])
				if err == nil {
					s.SeaTreasureRequestNonce = fmt.Sprintf("%016x", m.Context.Engine.Sec()) + hex.EncodeToString(b[:])
					s.SeaTreasureSequenceFloor = s.SeaTreasureSequenceMax
				}
			}
			nonce := s.SeaTreasureRequestNonce
			stale := op != "enter" && q.Sequence <= s.SeaTreasureSequenceFloor
			if q.Sequence > s.SeaTreasureSequenceMax {
				s.SeaTreasureSequenceMax = q.Sequence
			}
			nonceMu.Unlock()
			if stale {
				return message.Result{Response: proto.Refuse(q.Sequence, "expired sea treasure request")}, nil
			}
			if err != nil {
				return message.Result{}, err
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				return m.Context.Engine.SeaTreasure(r, id, op, nonce, q.Sequence, choices)
			})
		})
	}
}
