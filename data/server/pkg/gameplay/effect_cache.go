package gameplay

import "shiguang/pkg/storage"

func init() {
	storage.RetainEffectMemo = retainEffectMemo
}

// These bases are written while deriving combat, settling wallets, or moving an
// item recovery clock. Effect collectors do not read them, so the shared lists
// remain valid.
func retainEffectMemo(id int64) bool {
	switch id % 100000 {
	case 1030, 4005, 5020, 5021, 7024, 9021, 12020, 12021, 13005, 13030, 13099, 15021, 23002, 35099, 36099, 4099, 5099, 7099, 49099, 52099, 55099, 86099, 87099, 93099,
		2002, 3002, 18002, 8002, 12001, 14001, 24002, 44099, 45099, 16012, 17012, 14076, 1131, 77041,
		3096, 7020, 9005, 11099, 15099, 23020, 31020, 91099,
		// Mate gift counters and charm. Combat reads mate level (12023); charm
		// alone must not drop EffectMemo or every giveGift rebuilds giants.
		2023, 11023, 19023, 5023, 94099:
		return true
	default:
		return false
	}
}

// Effect lists are pure functions of the current attributes. Combat refreshes
// every owned giant, so the lists are reused until an attribute value changes.
type effectHit struct {
	Effect int64
	Arg    int64
	Value  int64
}

// detachRoleCache keeps a simulated role from reusing or overwriting the live role's derived caches.
func detachRoleCache(r *storage.Role) {
	if r == nil {
		return
	}
	r.Scratch = nil
	r.EffectMemo = nil
	r.SyncValid = false
}

func loadEffectHits(r *storage.Role, key string) ([]effectHit, bool) {
	if r == nil || r.EffectMemo == nil {
		return nil, false
	}
	hits, ok := r.EffectMemo[key].([]effectHit)
	return hits, ok
}

func storeEffectHits(r *storage.Role, key string, hits []effectHit) {
	if r == nil {
		return
	}
	if hits == nil {
		hits = []effectHit{}
	}
	if r.EffectMemo == nil {
		r.EffectMemo = map[string]any{}
	}
	r.EffectMemo[key] = hits
}

func replayEffectHits(hits []effectHit, apply func(int64, int64, int64) error) error {
	for _, hit := range hits {
		if err := apply(hit.Effect, hit.Arg, hit.Value); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) cachedEffects(r *storage.Role, key string, collect func(*storage.Role, func(int64, int64, int64) error) error, apply func(int64, int64, int64) error) error {
	if hits, ok := loadEffectHits(r, key); ok {
		return replayEffectHits(hits, apply)
	}
	var built []effectHit
	if err := collect(r, func(effect, arg, value int64) error {
		built = append(built, effectHit{Effect: effect, Arg: arg, Value: value})
		return nil
	}); err != nil {
		return err
	}
	storeEffectHits(r, key, built)
	return replayEffectHits(built, apply)
}
