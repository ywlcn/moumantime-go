package gameplay

import (
	"shiguang/pkg/storage"
)

type KyotoPush struct{ Account string }

func (p *KyotoPush) SharedAccount() string { return p.Account }
func (p *KyotoPush) Refresh(r *storage.Role) (int, any, error) {
	s, err := readPrivate[kyotoState](r, "kyoto:v1")
	if err != nil {
		return 0, nil, err
	}
	return 217000, map[string]any{"areaData": []KyotoArea{s.Area}, "killCnt": s.Kills, "score": s.Score}, nil
}
