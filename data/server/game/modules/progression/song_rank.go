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

func (m *Module) registerSongRank(reg *message.Registry) {
	var nonceMu sync.Mutex
	reg.Register("songDynastyRank", "tribute", func(s *message.Session, q proto.Request) (message.Result, error) {
		refuse := func(reason string) (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
		}
		obj, err := message.Object(q.Data)
		if err != nil || len(obj) != 2 {
			return refuse("invalid tribute fields")
		}
		tid, ok := message.Integer(obj["tid"])
		count, valid := message.Integer(obj["count"])
		if !ok || !valid || tid <= 0 || count < 1 || count > 1000 {
			return refuse("invalid tribute quantity")
		}
		if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
			return refuse("tribute actor unavailable")
		}
		nonceMu.Lock()
		if !gameplay.SongRankNonceLive(s.SongRankRequestNonce, m.Context.Engine.Sec()) {
			var b [16]byte
			_, err = rand.Read(b[:])
			if err == nil {
				s.SongRankRequestNonce = fmt.Sprintf("%016x", m.Context.Engine.Sec()) + hex.EncodeToString(b[:])
				s.SongRankSequenceFloor = s.SongRankSequenceMax
			}
		}
		nonce := s.SongRankRequestNonce
		stale := q.Sequence <= s.SongRankSequenceFloor
		if q.Sequence > s.SongRankSequenceMax {
			s.SongRankSequenceMax = q.Sequence
		}
		nonceMu.Unlock()
		if stale {
			return refuse("expired tribute request")
		}
		if err != nil {
			return message.Result{}, err
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if r.Account != s.Account || r.ID != s.RoleID {
				return nil, gameplay.Deny("tribute identity changed")
			}
			return m.Context.Engine.SongRankTributeRequest(r, nonce, q.Sequence, tid, count)
		})
	})
}
