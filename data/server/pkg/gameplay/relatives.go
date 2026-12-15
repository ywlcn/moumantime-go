package gameplay

import (
	"crypto/rand"
	"encoding/hex"
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
)

const RelativesKey = "relatives:local:v1"
const RelativesCodesKey = "relatives:codes:v1"

type RelativeIdentity struct {
	Account    string
	ID, Server int64
}

func relativeIdentity(r *storage.Role) RelativeIdentity {
	return RelativeIdentity{r.Account, r.ID, Get(r, 1061)}
}

type Relative struct {
	ID           int64   `json:"id" msgpack:"id"`
	PlayerID     int64   `json:"playerId" msgpack:"playerId"`
	Name         string  `json:"nickname" msgpack:"nickname"`
	Avatar       int64   `json:"avatar" msgpack:"avatar"`
	Border       int64   `json:"border" msgpack:"border"`
	Figure       int64   `json:"figure" msgpack:"figure"`
	Words        []int64 `json:"words" msgpack:"words"`
	WechatAvatar string  `json:"wechatAvatar" msgpack:"wechatAvatar"`
	WechatName   string  `json:"wechatName" msgpack:"wechatName"`
}
type RelativesState struct {
	Owner     RelativeIdentity
	Code      string
	Sequence  int64
	Wait      []Relative
	Relatives []Relative
	Joined    map[string]RelativeIdentity
	Received  map[string]RelativeIdentity
	Bound     bool
	Kizuna    []int64
}
type RelativesCodes struct{ Codes map[string]RelativeIdentity }

func ReadRelativesCodes(r *storage.Role) (*RelativesCodes, error) {
	s, err := readPrivate[*RelativesCodes](r, RelativesCodesKey)
	if s == nil {
		s = &RelativesCodes{}
	}
	if s.Codes == nil {
		s.Codes = map[string]RelativeIdentity{}
	}
	return s, err
}
func ReadRelatives(r *storage.Role) (*RelativesState, error) {
	s, err := readPrivate[*RelativesState](r, RelativesKey)
	if err != nil {
		return nil, err
	}
	if s == nil {
		s = &RelativesState{Owner: relativeIdentity(r)}
	}
	if s.Owner != relativeIdentity(r) {
		return nil, Deny("relative identity changed")
	}
	if s.Wait == nil {
		s.Wait = []Relative{}
	}
	if s.Relatives == nil {
		s.Relatives = []Relative{}
	}
	if s.Joined == nil {
		s.Joined = map[string]RelativeIdentity{}
	}
	if s.Received == nil {
		s.Received = map[string]RelativeIdentity{}
	}
	if s.Kizuna == nil {
		s.Kizuna = []int64{}
	}
	return s, nil
}
func RelativesSnapshot(r *storage.Role) (map[string]any, error) {
	s, err := ReadRelatives(r)
	if err != nil {
		return nil, err
	}
	joined := map[string]int64{}
	for code, id := range s.Joined {
		joined[code] = id.ID
	}
	return map[string]any{"wait": s.Wait, "relatives": s.Relatives, "joined": joined, "bound": s.Bound, "kizuna": s.Kizuna}, nil
}

// Marker notifications are rebuilt at drain time; queued old snapshots cannot undo a claim.
type RelativesRefresh struct{}

func (e *Engine) relativeReady(r *storage.Role) error {
	if r.ID <= 0 || r.Account == "" || Get(r, 1061) <= 0 || Get(r, Key(2004, 5777)) == 0 {
		return Deny("relatives locked")
	}
	return nil
}
func relativePick(rows []gameconfig.Row) (gameconfig.Row, error) {
	var total int64
	for _, r := range rows {
		w := r.N("weight")
		if w <= 0 || w > 1000000 || total > 1000000000-w {
			return nil, Deny("invalid relative weights")
		}
		total += w
	}
	if total <= 0 {
		return nil, Deny("empty relative weights")
	}
	n, err := rand.Int(rand.Reader, big.NewInt(total))
	if err != nil {
		return nil, err
	}
	v := n.Int64()
	for _, r := range rows {
		v -= r.N("weight")
		if v < 0 {
			return r, nil
		}
	}
	return nil, Deny("invalid relative draw")
}
func (e *Engine) relativeWords() ([]int64, error) {
	t, err := relativePick(e.Config.Tables["RelativeWordTemplate"])
	if err != nil {
		return nil, err
	}
	words := []int64{}
	for _, g := range t.A("groups") {
		rows := []gameconfig.Row{}
		for _, w := range e.Config.Tables["RelativeWords"] {
			if w.N("group") == gameconfig.Number(g) {
				rows = append(rows, w)
			}
		}
		w, er := relativePick(rows)
		if er != nil {
			return nil, er
		}
		if e.Config.Get("Skill", w.N("appoint_skills")) == nil {
			return nil, Deny("relative skill missing")
		}
		words = append(words, w.N("tid"))
	}
	if len(words) == 0 {
		return nil, Deny("relative template empty")
	}
	return words, nil
}
func (e *Engine) RelativesGenerate(world, r *storage.Role) (string, error) {
	if err := e.relativeReady(r); err != nil {
		return "", err
	}
	s, err := ReadRelatives(r)
	if err != nil {
		return "", err
	}
	codes, err := ReadRelativesCodes(world)
	if err != nil {
		return "", err
	}
	if s.Code != "" {
		if codes.Codes[s.Code] != s.Owner {
			return "", Deny("relative code identity mismatch")
		}
		return s.Code, nil
	}
	for i := 0; i < 8; i++ {
		// The original Cocos invitation EditBox accepts at most 20 characters.
		b := make([]byte, 10)
		if _, err = rand.Read(b); err != nil {
			return "", err
		}
		code := hex.EncodeToString(b)
		if _, ok := codes.Codes[code]; ok {
			continue
		}
		s.Code = code
		codes.Codes[code] = s.Owner
		if err = writePrivate(world, RelativesCodesKey, codes); err != nil {
			return "", err
		}
		return code, writePrivate(r, RelativesKey, s)
	}
	return "", Deny("relative code collision")
}
func (e *Engine) RelativesBind(world, actor, owner *storage.Role, code string) error {
	if err := e.relativeReady(actor); err != nil {
		return err
	}
	if err := e.relativeReady(owner); err != nil {
		return err
	}
	if actor.ID == owner.ID || actor.Account == owner.Account || Get(actor, 1061) != Get(owner, 1061) {
		return Deny("invalid relative peer")
	}
	codes, err := ReadRelativesCodes(world)
	if err != nil {
		return err
	}
	if codes.Codes[code] != relativeIdentity(owner) {
		return Deny("relative code unavailable")
	}
	a, err := ReadRelatives(actor)
	if err != nil {
		return err
	}
	b, err := ReadRelatives(owner)
	if err != nil {
		return err
	}
	if b.Code != code {
		return Deny("relative code mismatch")
	}
	for _, peer := range a.Joined {
		if peer.ID == owner.ID || peer.Account == owner.Account {
			return Deny("already joined relative")
		}
	}
	limit := e.Config.Constants.N("RELATIVE_JOIN_LIMIT")
	if limit <= 0 || int64(len(a.Joined)) >= limit {
		return Deny("relative join limit")
	}
	for _, peer := range b.Received {
		if peer.ID == actor.ID || peer.Account == actor.Account {
			return Deny("relative already received")
		}
	}
	if b.Sequence >= 19999 || len(b.Received) >= 50 {
		return Deny("relative id capacity reached")
	}
	words, err := e.relativeWords()
	if err != nil {
		return err
	}
	b.Sequence++
	name, _ := actor.Attributes["7001"].(string)
	b.Wait = append(b.Wait, Relative{ID: b.Sequence, PlayerID: actor.ID, Name: name, Avatar: Get(actor, 4003), Border: Get(actor, 5003), Figure: Get(actor, 3003), Words: words})
	a.Joined[code] = relativeIdentity(owner)
	b.Received[strconv.FormatInt(actor.ID, 10)] = relativeIdentity(actor)
	if err = writePrivate(actor, RelativesKey, a); err != nil {
		return err
	}
	return writePrivate(owner, RelativesKey, b)
}
func (e *Engine) RelativesCommand(r *storage.Role, op string, id, build int64) (any, error) {
	if err := e.relativeReady(r); err != nil {
		return nil, err
	}
	s, err := ReadRelatives(r)
	if err != nil {
		return nil, err
	}
	var award *Award
	switch op {
	case "apply":
		if len(s.Wait) == 0 {
			return nil, Deny("no waiting relatives")
		}
		s.Relatives = append(s.Relatives, s.Wait...)
		s.Wait = []Relative{}
	case "getReward":
		if s.Bound || len(s.Joined) == 0 {
			return nil, Deny("relative first reward unavailable")
		}
		award = NewAward()
		ids, counts := e.Config.Constants.A("RELATIVE_FIRST_BIND_ITEMS"), e.Config.Constants.A("RELATIVE_FIRST_BIND_ITEMS_NUM")
		if len(ids) == 0 || len(ids) != len(counts) {
			return nil, Deny("relative reward config")
		}
		for i, x := range ids {
			if err = e.Grant(r, award, gameconfig.Number(x), gameconfig.Number(counts[i])); err != nil {
				return nil, err
			}
		}
		s.Bound = true
	case "kizuna":
		row := e.Config.Get("RelativeKizuna", id)
		if row == nil {
			return nil, Deny("relative kizuna missing")
		}
		for _, v := range s.Kizuna {
			if v == id {
				return nil, Deny("relative kizuna claimed")
			}
		}
		book := map[int64]bool{}
		for _, rel := range s.Relatives {
			for _, w := range rel.Words {
				book[w] = true
			}
		}
		if len(row.A("kizuna")) == 0 {
			return nil, Deny("relative kizuna empty")
		}
		for _, v := range row.A("kizuna") {
			if !book[gameconfig.Number(v)] {
				return nil, Deny("relative kizuna incomplete")
			}
		}
		award = NewAward()
		ids, counts := row.A("award_item"), row.A("award_count")
		if len(ids) == 0 || len(ids) != len(counts) {
			return nil, Deny("relative reward config")
		}
		for i, x := range ids {
			if err = e.relativeKizunaGrant(r, award, gameconfig.Number(x), gameconfig.Number(counts[i])); err != nil {
				return nil, err
			}
		}
		s.Kizuna = append(s.Kizuna, id)
	case "appoint":
		if err = e.AppointRelative(r, id, build); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	default:
		return nil, Deny("unknown relative command")
	}
	if err = writePrivate(r, RelativesKey, s); err != nil {
		return nil, err
	}
	if award != nil {
		return map[string]any{"awardData": award}, nil
	}
	snap, err := RelativesSnapshot(r)
	return map[string]any{"relatives": snap}, err
}
func (e *Engine) relativeAppointLimit(s *RelativesState) (int64, error) {
	var limit int64
	for _, pair := range strings.Split(relativeLimitText(e.Config.Constants), ";") {
		parts := strings.Split(pair, "=")
		if len(parts) != 2 {
			return 0, Deny("relative appointment config")
		}
		n, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			return 0, err
		}
		count, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return 0, err
		}
		if int64(len(s.Relatives)) >= n {
			limit = max(limit, count)
		}
	}
	return limit, nil
}
func (e *Engine) AppointRelative(r *storage.Role, id, build int64) error {
	if err := e.relativeReady(r); err != nil {
		return err
	}
	s, err := ReadRelatives(r)
	if err != nil {
		return err
	}
	owned := false
	var count int64
	for _, rel := range s.Relatives {
		if rel.ID == id {
			owned = true
		} else if Get(r, Key(14022, rel.ID)) > 0 {
			count++
		}
	}
	if !owned || id <= 0 || id >= 20000 {
		return Deny("relative not owned")
	}
	if build != 0 {
		limit, err := e.relativeAppointLimit(s)
		if err != nil {
			return err
		}
		if count >= limit {
			return Deny("relative appointment limit")
		}
		b := e.Config.Get("Build", build)
		if b == nil || b.N("type") != 2 || Get(r, Key(3020, build)) == 0 {
			return Deny("relative building locked")
		}
		var seats, used int64
		for _, row := range e.Config.Tables["BuildSeat"] {
			if row.N("build") == build && Get(r, Key(11020, row.N("tid"))) > 0 {
				seats++
			}
		}
		for raw, v := range r.Attributes {
			k, er := strconv.ParseInt(raw, 10, 64)
			if er == nil && k%100000 == 14022 && k != Key(14022, id) && gameconfig.Number(v) == build {
				used++
			}
		}
		if used >= seats {
			return Deny("building appointment seats full")
		}
	}
	if err = e.SettleProduction(r); err != nil {
		return err
	}
	r.Set(Key(14022, id), build)
	return nil
}
func (e *Engine) relativeProduction(r *storage.Role, build int64, apply func(int64, int64, float64) error) error {
	s, err := ReadRelatives(r)
	if err != nil {
		return err
	}
	for _, rel := range s.Relatives {
		if Get(r, Key(14022, rel.ID)) != build {
			continue
		}
		for _, tid := range rel.Words {
			word := e.Config.Get("RelativeWords", tid)
			if word == nil {
				return Deny("relative word missing")
			}
			skill := e.Config.Get("Skill", word.N("appoint_skills"))
			if skill == nil {
				return Deny("relative skill missing")
			}
			effect, arg := skill.N("effect"), skill.N("effect_arg")
			if effect == 3002 {
				arg = build
			} else if effect != 3004 || arg != build {
				continue
			}
			v, err := e.SkillValue(skill.N("tid"), 1)
			if err != nil {
				return err
			}
			if err = apply(effect, arg, float64(v)); err != nil {
				return err
			}
		}
	}
	return nil
}
func (e *Engine) AutoAppointRelatives(r *storage.Role, remove bool, giants, envoys, relatives map[int64]int64) error {
	if len(giants)+len(envoys)+len(relatives) > 500 {
		return Deny("too many appointments")
	}
	if remove && len(relatives) > 0 {
		return Deny("remove cannot include relatives")
	}
	// Existing auto-layout clears all assignments after settling old production.
	// Running on a transaction copy guarantees later relative refusal rolls back everything.
	if err := e.AutoAppoint(r, remove, giants, envoys); err != nil {
		return err
	}
	ids := make([]int64, 0, len(relatives))
	for id := range relatives {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if relatives[id] <= 0 {
			return Deny("relative building missing")
		}
		if err := e.AppointRelative(r, id, relatives[id]); err != nil {
			return err
		}
	}
	return nil
}

func relativeLimitText(c gameconfig.Row) string {
	s, _ := c["RELATIVE_APPOINT_LIMIT"].(string)
	return s
}

// cfg556's five kizuna rewards unlock ChatEmote via ITEM_COUNT(requireItem).
// Keep the general Grant special-item refusal intact.
func (e *Engine) relativeKizunaGrant(r *storage.Role, award *Award, id, n int64) error {
	row := e.Config.Get("Item", id)
	if id < 134037 || id > 134041 || n != 1 || row == nil || row.N("type") != 41 || !row.B("only_get_once") || row.N("duration_time") != 0 || row.N("effect") != 0 {
		return Deny("unverified relative kizuna reward")
	}
	if Get(r, Key(13005, id)) != 0 || Get(r, Key(2005, id)) != 0 {
		return Deny("relative emote already owned")
	}
	r.Set(Key(13005, id), 1)
	r.Set(Key(2005, id), 1)
	award.IDs = append(award.IDs, Key(13005, id))
	award.Counts = append(award.Counts, 1)
	return nil
}
