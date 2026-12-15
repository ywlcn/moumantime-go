package role

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strconv"
	"time"
)

type Module struct{ Context *message.Context }

// Some client dirty maps retain decimal string keys. Normalize only canonical
// safe integers here. Only explicitly allowed period-scoped display keys may
// exceed that range; each gameplay validator checks the exact current period.
func attributeID(v any) (int64, bool) {
	if raw, ok := v.(string); ok {
		if len(raw) == 0 || len(raw) > 19 {
			return 0, false
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		return n, err == nil && n >= 0 && (n <= 9007199254740991 || (n%100000 == 51147 || n%100000 == 12147 || n%100000 == 13147 || n%100000 == 6147 || n%100000 == 9180 || n%100000 == 21180)) && strconv.FormatInt(n, 10) == raw
	}
	return message.Integer(v)
}

func attributeKeyDiagnostic(v any) string {
	if raw, ok := v.(string); ok {
		if len(raw) > 0 && len(raw) <= 19 {
			if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n >= 0 && strconv.FormatInt(n, 10) == raw {
				return raw
			}
		}
		return "<noncanonical>"
	}
	if n, ok := message.Integer(v); ok {
		return strconv.FormatInt(n, 10)
	}
	return "<noninteger>"
}

func setting(v any) (int64, bool) {
	if b, ok := v.(bool); ok {
		if b {
			return 1, true
		}
		return 0, true
	}
	return message.Integer(v)
}

func (*Module) Name() string { return "role" }
func (m *Module) RegisterHandlers(r *message.Registry) {
	if m.Context.Engine != nil {
		r.Register("role", "rename", func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(p *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid rename request")
				}
				name, ok := obj["name"].(string)
				if !ok {
					return nil, gameplay.Deny("invalid role name")
				}
				return map[string]any{}, m.Context.Engine.Rename(p, name)
			})
		})
		r.Register("role", "startShowAd", func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(p *storage.Role) (any, error) {
				id, ok := message.Integer(q.Data)
				if !ok {
					return nil, gameplay.Deny("invalid ad placement")
				}
				return map[string]any{}, m.Context.Engine.StartAd(p, id)
			})
		})
		r.Register("role", "updatePower", func(s *message.Session, q proto.Request) (message.Result, error) {
			// Client polls this as a sync tick. Power is already maintained by
			// Sync/CombatDerived; opening a role transaction here only burned CPU.
			if q.Data != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, "power is calculated by the server")}, nil
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
		})
	}
	r.Register("role", "updateDt", func(s *message.Session, q proto.Request) (message.Result, error) {
		values, ok := q.Data.([]any)
		if !ok || len(values)%2 != 0 || len(values) > 2048 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid client settings")}, nil
		}
		allowed := map[int64]bool{56001: true, 5010: true, 11010: true, 12010: true, 13010: true, 22010: true, 29010: true}
		if m.Context.Engine != nil {
			allowed[56147] = true
			allowed[57147] = true
			allowed[58147] = true
			if _, ok := gameplay.SixCampVariant(s.SixCampViewActivity); ok {
				for _, key := range []int64{2147, 56147, 57147, 58147} {
					allowed[key] = true
				}
			}
			if s.SixCampPageActivity == 815 {
				allowed[12147] = true
				allowed[51147] = true
			}
			if s.SixCampViewActivity == 815 {
				allowed[2147] = true
				allowed[13147] = true
			}
			allowed[9041] = true
			allowed[76147] = true
			allowed[6147] = true
			for _, k := range []int64{2180, 3180, 9180, 21180, 19180, 7180, 20180, 16180, 18180, 22180, 23180, 28180, 33180} {
				allowed[k] = true
			}
			allowed[63147] = true
			allowed[4041] = true
			allowed[80041] = true
			allowed[2014] = true
			allowed[1014] = true
			allowed[4014] = true
			allowed[32003] = true
			allowed[3014] = true
			allowed[3318] = true
			allowed[20022] = true
			allowed[12093] = true
			allowed[2090] = true
			allowed[1090] = true // Exact scalar bag red dot; shape/value checked below.
			allowed[31051] = true
			allowed[13030] = true
			allowed[14067] = true
			allowed[2102] = true
			allowed[4148] = true
			allowed[11063] = true
			allowed[12063] = true
			allowed[3008] = true
			allowed[6010] = true
			allowed[32020] = true
			allowed[36020] = true
			allowed[11025] = true
			allowed[13007] = true
			allowed[9012] = true
			allowed[49022] = true
			allowed[21010] = true
			allowed[19300] = true
			allowed[17074] = true
			allowed[8077] = true
			allowed[33051] = true
			allowed[12107] = true
			allowed[1107] = true
			allowed[6107] = true
			allowed[7107] = true
			allowed[6311] = true
			allowed[49126] = true
			allowed[5109] = true
			allowed[6109] = true
			allowed[9320] = true
			allowed[11320] = true
			allowed[3116] = true
			allowed[4116] = true
			allowed[5161] = true
			allowed[4161] = true
			allowed[14161] = true
			allowed[5319] = true
			for _, k := range []int64{1305, 2305, 3305, 4305, 5305, 6305} {
				allowed[k] = true
			}
			for _, k := range []int64{6316, 15316, 21316, 22316, 23316, 24316, 25316, 26316} {
				allowed[k] = true
			}
			for _, k := range []int64{1141, 2141, 3141} {
				allowed[k] = true
			}
			allowed[5182] = true
			for _, k := range []int64{4335, 5335, 6335, 7335, 8335, 11335, 14335, 15335, 16335} {
				allowed[k] = true
			}
			for _, k := range []int64{10106, 15106, 18106} {
				allowed[k] = true
			}
			for _, k := range []int64{2183, 3183, 4183, 5183, 1155, 2155, 1337, 2337, 1149, 2149, 1170, 2170, 3170} {
				allowed[k] = true
			}
			for _, k := range []int64{5144, 6144, 8144, 9144} {
				allowed[k] = true
			}
			allowed[7329] = true
			for _, key := range []int64{3330, 4330, 5330, 6330, 7330, 8330, 14330} {
				allowed[key] = true
			}
			allowed[4317] = true // TransportUISetting validates exact scalar/value below.
			allowed[5317] = true
			allowed[6317] = true
			allowed[1331] = true
			for _, key := range []int64{1312, 2312, 3312, 6312, 7312, 8312, 9312, 10312, 11312, 13312, 14312} {
				allowed[key] = true
			}
			for _, key := range []int64{2328, 3328, 4328} {
				allowed[key] = true
			}
			for _, key := range []int64{4329, 5329, 8329, 9329, 10329} {
				allowed[key] = true
			}
			allowed[45051] = true
			allowed[47051] = true
			for _, id := range []int64{10030, 12030, 14030, 17030, 12300, 13300, 14300, 17300} {
				allowed[id] = true
			}
		}
		accepted := make([]any, 0, len(values))
		rejected := []int64{}
		for i := 0; i < len(values); i += 2 {
			id, valid := attributeID(values[i])
			if !valid {
				return message.Result{Response: proto.Refuse(q.Sequence, fmt.Sprintf("invalid attribute key type %T at pair %d key=%s valueType=%T", values[i], i/2, attributeKeyDiagnostic(values[i]), values[i+1]))}, nil
			}
			if !allowed[id%100000] && !(s.SixCampViewActivity == 815 && id == 11147) && !(m.Context.Engine != nil && (id == 5314 || (id == 18326 && s.ChaosExploreActivity == 818) || id == gameplay.Key(7326, 818) || id == gameplay.Key(35063, 805) || id == gameplay.Key(35063, 818) || id == gameplay.Key(9063, 6140))) {
				rejected = append(rejected, id)
				continue
			}
			if m.Context.Engine != nil && id == 2312 {
				if text, ok := values[i+1].(string); !ok || len(text) != 25 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid laurel flower positions")}, nil
				}
				accepted = append(accepted, values[i], values[i+1])
				continue
			}
			value, valid := setting(values[i+1])
			if !valid {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid settings value")}, nil
			}
			if id%100000 == 1090 && (id != 1090 || value < 0 || value > 1) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid bag red dot")}, nil
			}
			accepted = append(accepted, values[i], values[i+1])
		}
		if len(rejected) > 0 {
			if len(accepted) == 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "no client-writable attributes")}, nil
			}
		}
		values = accepted
		if m.Context.Engine != nil {
			chatIDs := []int64{}
			chatChanged := false
			for i := 0; i < len(values); i += 2 {
				id, _ := attributeID(values[i])
				if id%100000 == 4148 {
					chatChanged = true
					if value, ok := message.Integer(values[i+1]); ok && value > 0 {
						chatIDs = append(chatIDs, id/100000)
					}
				}
			}
			chatPeers := map[int64]*storage.Role{}
			if len(chatIDs) > 0 {
				var err error
				chatPeers, err = m.Context.Store.RolesByID(chatIDs)
				if err != nil {
					return message.Result{}, err
				}
			}
			var joyAuthoritative []any
			result, mutationErr := m.Context.Mutate(s, q, func(p *storage.Role) (any, error) {
				for i := 0; i < len(values); i += 2 {
					id, _ := attributeID(values[i])
					v, _ := setting(values[i+1])
					if id%100000 == 1312 || id%100000 == 2312 || id%100000 == 3312 || id%100000 == 6312 || id%100000 == 7312 || id%100000 == 8312 || id%100000 == 9312 || id%100000 == 10312 || id%100000 == 11312 || id%100000 == 13312 || id%100000 == 14312 {
						value := any(v)
						if id == 2312 {
							value = values[i+1]
						}
						if err := m.Context.Engine.LaurelUISetting(p, id, value); err != nil {
							return nil, err
						}
						continue
					}
					if id == 5314 {
						n, ok := message.Integer(values[i+1])
						if !ok {
							return nil, gameplay.Deny("invalid wonderland worship acknowledgement")
						}
						if err := m.Context.Engine.WonderlandWorshipAck(p, n); err != nil {
							return nil, err
						}
						joyAuthoritative = append(joyAuthoritative, int64(5314), gameplay.Get(p, 5314))
						continue
					}
					if s.SixCampPageActivity == 815 && id%100000 == 51147 {
						if err := m.Context.Engine.SixCampPeakPlacementAck(p, id, v); err != nil {
							return nil, err
						}
						dt, err := m.Context.Engine.SixCampPeakPlacementAttributes(p)
						if err != nil {
							return nil, err
						}
						joyAuthoritative = append(joyAuthoritative, dt...)
						continue
					}
					if s.SixCampPageActivity == 815 && id%100000 == 12147 {
						if err := m.Context.Engine.SixCampPeakIntroAck(p, id, v); err != nil {
							return nil, err
						}
						intro, err := m.Context.Engine.SixCampPeakIntroAttributes(p)
						if err != nil {
							return nil, err
						}
						joyAuthoritative = append(joyAuthoritative, intro...)
						continue
					}
					if id == 56147 || id == 57147 || id == 58147 {
						if err := m.Context.Engine.SixCampVariantDisplayAck(p, 859, id, v); err != nil {
							return nil, err
						}
						continue
					}
					if _, ok := gameplay.SixCampVariant(s.SixCampViewActivity); ok && id%1000 == 147 {
						if err := m.Context.Engine.SixCampVariantDisplayAck(p, s.SixCampViewActivity, id, v); err != nil {
							return nil, err
						}
						continue
					}
					if s.SixCampViewActivity == 815 && id%1000 == 147 {
						if _, ok := message.Integer(values[i+1]); !ok && id != 76147 && id != gameplay.Key(63147, 815) {
							return nil, gameplay.Deny("invalid peak display integer")
						}
						if err := m.Context.Engine.SixCampPeakDisplayAck(p, id, v); err != nil {
							return nil, err
						}
						dt, err := m.Context.Engine.SixCampPeakAttributes(p)
						if err != nil {
							return nil, err
						}
						for j := 0; j < len(dt); j += 2 {
							if fmt.Sprint(dt[j]) == strconv.FormatInt(id, 10) {
								joyAuthoritative = append(joyAuthoritative, dt[j:j+2]...)
							}
						}
						continue
					}
					switch id % 100000 {
					case 3330, 4330, 5330, 6330, 7330, 8330, 14330:
						if id%100000 == 8330 || id%100000 == 14330 {
							if _, ok := message.Integer(values[i+1]); !ok {
								return nil, gameplay.Deny("invalid west land UI integer")
							}
						}
						if err := gameplay.TeamWestLandUISetting(id, v); err != nil {
							return nil, err
						}
						p.Set(id, v)
					case 1331:
						if _, ok := message.Integer(values[i+1]); !ok {
							return nil, gameplay.Deny("invalid sword first result integer")
						}
						if err := m.Context.Engine.CastSwordUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 1305, 2305, 3305, 4305, 5305, 6305:
						if id != id%100000 {
							return nil, gameplay.Deny("invalid Zhuolu preference index")
						}
						if err := m.Context.Engine.ZhuoluUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 6316, 15316, 21316, 22316, 23316, 24316, 25316, 26316:
						if err := m.Context.Engine.FeastUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 1141, 2141, 3141:
						if id != 2141 {
							if _, ok := message.Integer(values[i+1]); !ok {
								return nil, gameplay.Deny("invalid card acknowledgement")
							}
						}
						if err := m.Context.Engine.LuckCardUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 1155, 2155:
						if err := m.Context.Engine.TreasureHuntingUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 10106, 15106, 18106:
						if err := m.Context.Engine.LionTreasureUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 4335, 5335, 6335, 7335, 8335, 11335, 14335, 15335, 16335:
						if err := m.Context.Engine.RocketMakeUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 4317:
						if _, ok := message.Integer(values[i+1]); !ok {
							return nil, gameplay.Deny("invalid transport display integer")
						}
						if err := m.Context.Engine.TransportUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 5317, 6317:
						// Native TransportDt _innerSet normalizes booleans to 0/1.
						if v < 0 || v > 1 {
							return nil, gameplay.Deny("invalid transport new tag boolean")
						}
						if err := m.Context.Engine.TransportUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 5182:
						if err := m.Context.Engine.LoveForeverUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 2183, 3183, 4183, 5183:
						if err := m.Context.Engine.KyotoUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 1337, 2337:
						if err := m.Context.Engine.FairyRabbitUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 1149, 2149:
						if err := m.Context.Engine.MusterArmyUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 1170, 2170, 3170:
						if _, ok := message.Integer(values[i+1]); !ok {
							return nil, gameplay.Deny("invalid chess UI integer")
						}
						if err := m.Context.Engine.ChineseChessUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 5144, 6144, 8144, 9144:
						if id%100000 == 8144 || id%100000 == 9144 {
							if _, ok := message.Integer(values[i+1]); !ok {
								return nil, gameplay.Deny("invalid with-you display number")
							}
						}
						if err := m.Context.Engine.WithYouUISetting(p, id, v); err != nil {
							return nil, err
						}
					case 2180, 3180, 9180, 21180, 19180, 7180, 20180, 16180, 18180, 22180, 23180, 28180, 33180:
						if id%100000 == 22180 || id%100000 == 23180 || id%100000 == 16180 || id%100000 == 3180 || id%100000 == 19180 || id%100000 == 7180 {
							if _, ok := message.Integer(values[i+1]); !ok {
								return nil, gameplay.Deny("invalid joy life filter type")
							}
						}
						if err := m.Context.Engine.JoyLifeUISetting(p, id, v); err != nil {
							return nil, err
						}
						if (id == 33180 || id == 28180 || id == 18180 || id == 20180 || id == 19180 || id == 7180) && gameplay.Get(p, id) != v {
							joyAuthoritative = append(joyAuthoritative, id, p.Attributes[strconv.FormatInt(id, 10)])
						}
					case 6147, 76147, 63147:
						if id%100000 == 6147 {
							if _, ok := message.Integer(values[i+1]); !ok {
								return nil, gameplay.Deny("invalid six camp progress acknowledgement type")
							}
						}
						if err := m.Context.Engine.SixCampDisplayAck(p, id, v); err != nil {
							return nil, err
						}
					case 9063:
						if _, ok := message.Integer(values[i+1]); !ok {
							return nil, gameplay.Deny("invalid lychee poster day type")
						}
						if err := m.Context.Engine.LycheePosterAck(p, id, v); err != nil {
							return nil, err
						}
						joyAuthoritative = append(joyAuthoritative, id, p.Attributes[strconv.FormatInt(id, 10)])
					case 18326:
						if err := m.Context.Engine.ChaosJourneyNextRegionAck(p, id, v); err != nil {
							return nil, err
						}
						joyAuthoritative = append(joyAuthoritative, id, p.Attributes[strconv.FormatInt(id, 10)])
					case 7326:
						if err := m.Context.Engine.ChaosJourneyEntryAck(p, id, v); err != nil {
							return nil, err
						}
						joyAuthoritative = append(joyAuthoritative, id, p.Attributes[strconv.FormatInt(id, 10)])
					case 35063:
						var err error
						if id == gameplay.Key(35063, 818) {
							err = m.Context.Engine.ChaosJourneyIntroAck(p, id, v)
						} else {
							err = m.Context.Engine.SkyBattleIntroAck(p, id, v)
						}
						if err != nil {
							return nil, err
						}
						joyAuthoritative = append(joyAuthoritative, id, p.Attributes[strconv.FormatInt(id, 10)])
					case 2328, 3328, 4328:
						if err := m.Context.Engine.SeaTreasureSetting(p, id, v); err != nil {
							return nil, err
						}
					case 7329:
						if err := m.Context.Engine.SkyBattleScoreDisplayAck(p, id, v); err != nil {
							return nil, err
						}
					case 8329:
						if err := m.Context.Engine.SkyBattleSuppressAck(p, id, v); err != nil {
							return nil, err
						}
					case 4329, 5329, 9329, 10329:
						if err := m.Context.Engine.SkyBattleDisplayAck(p, id, v); err != nil {
							return nil, err
						}
					case 9041:
						if _, integer := message.Integer(values[i+1]); !integer || id != 9041 || v <= 0 || v != gameplay.Get(p, 63041) {
							return nil, gameplay.Deny("invalid war group acknowledgement")
						}
						p.Set(id, v)
					case 4041, 80041:
						_, exists := p.Attributes[strconv.FormatInt(id, 10)]
						if id < 100000 || !exists || v != 0 {
							return nil, gameplay.Deny("invalid war display reset")
						}
						p.Set(id, v)
					case 2102:
						now := m.Context.Engine.Sec()
						if id != 2102 || v < now-300 || v > now+300 {
							return nil, gameplay.Deny("invalid platform page acknowledgement")
						}
						// The client sets this on opening the information page, not on following or claiming.
						p.Set(id, now)
					case 3008:
						if id != 3008 || v < 0 || v > 1 {
							return nil, gameplay.Deny("invalid wonder privacy preference")
						}
						p.Set(id, v)
					case 11063, 12063:
						if id != id%100000 {
							return nil, gameplay.Deny("invalid free gift scalar")
						}
						if err := m.Context.Engine.AcknowledgeFreeGift(p, id, v); err != nil {
							return nil, err
						}
					case 4148:
						order, ok := message.Integer(values[i+1])
						peer := id / 100000
						if !ok || order < 0 || order > 200 || peer <= 0 || peer == p.ID {
							return nil, gameplay.Deny("invalid private chat order")
						}
						if order > 0 {
							target := chatPeers[peer]
							if target == nil || gameplay.Get(target, 1061) != gameplay.Get(p, 1061) {
								return nil, gameplay.Deny("private chat list target unavailable")
							}
						}
						p.Set(id, order)
					case 14067:
						now := m.Context.Engine.Sec()
						if id != 14067 || gameplay.Get(p, gameplay.Key(2004, 961)) == 0 || v < now-300 || v > now+300 {
							return nil, gameplay.Deny("invalid blessing read acknowledgement")
						}
						// Reading records does not affect blessing duration or rewards.
						p.Set(id, now)
					case 13030:
						if id != 13030 || v != gameplay.MissionFinishedChapter(p) {
							return nil, gameplay.Deny("invalid derived mission chapter")
						}
						p.Set(id, v)
					case 2090:
						limit := int64(0)
						for _, raw := range m.Context.Engine.Config.Constants.A("ASSIST_AUTO_NEED_LV") {
							if level, ok := message.Integer(raw); ok && gameplay.Get(p, 1093) >= level {
								limit++
							}
						}
						// Startup initializes this read marker to one before any unlock.
						if id != 2090 || v < 0 || v > max(int64(1), limit) {
							return nil, gameplay.Deny("invalid assistant rate read marker")
						}
						p.Set(id, v)
					case 31051:
						if id != 31051 || v != 1 || gameplay.Get(p, gameplay.Key(2004, 116)) == 0 {
							return nil, gameplay.Deny("invalid union unlock acknowledgement")
						}
						p.Set(id, true)
					case 12093:
						learn := m.Context.Engine.Config.Get("AssistLearn", gameplay.Get(p, 1093))
						validQuality := false
						for _, quality := range learn.A("quality_group") {
							if n, ok := message.Integer(quality); ok && n == v {
								validQuality = true
								break
							}
						}
						if id != 12093 || !validQuality {
							return nil, gameplay.Deny("invalid assistant quality preference")
						}
						p.Set(id, v)
					case 20022:
						chapter := id / 100000
						if m.Context.Engine.Config.Get("MapType", chapter) == nil || v != m.Context.Engine.GiantChapterCounts(p)[chapter] {
							return nil, gameplay.Deny("invalid derived giant chapter count")
						}
						p.Set(id, v)
					case 3318:
						if v != 1 {
							return nil, gameplay.Deny("invalid building game acknowledgement")
						}
						if _, err := m.Context.Engine.CheckBuildGame(p, id/100000); err != nil {
							return nil, err
						}
						p.Set(id, true)
					case 1014:
						if id != 1014 || v != 1 {
							return nil, gameplay.Deny("invalid fire story acknowledgement")
						}
						// The client flushes this flag before finishTimeTask(1).
						if _, err := m.Context.Engine.FinishTimeTask(p, 1); err != nil {
							return nil, err
						}
					case 4014:
						if (id != 404014 && id != 504014) || v != 1 || gameplay.Get(p, gameplay.Key(1012, 201)) == 0 {
							return nil, gameplay.Deny("forest story not unlocked")
						}
						if id == 504014 && gameplay.Get(p, 404014) == 0 {
							return nil, gameplay.Deny("forest axe step incomplete")
						}
						p.Set(id, true)
					case 32003:
						if m.Context.Engine.Config.Get("LeaderHead", id/100000) == nil || (v != 1 && v != 2) {
							return nil, gameplay.Deny("invalid head notification")
						}
						// Notification only; never grants or equips the head.
						p.Set(id, v)
					case 3014:
						if id != 3014 || v != 1 {
							return nil, gameplay.Deny("invalid taste grass completion")
						}
						if err := m.Context.Engine.FinishTasteGrass(p); err != nil {
							return nil, err
						}
					case 2014:
						// Original RiverGame writes IgameDt.game2 after the success UI closes.
						// Only an already initialized flood event can report completion.
						if id != 2014 || v != 1 || (gameplay.Get(p, gameplay.Key(6010, 100)) == 0 && gameplay.Get(p, gameplay.Key(6010, 101)) == 0 && gameplay.Get(p, gameplay.Key(6010, 103)) == 0) {
							return nil, gameplay.Deny("river game not started")
						}
						p.Set(2014, true)
					case 5109, 6109:
						if id != id%100000 || v < 0 || v > 1 || gameplay.Get(p, gameplay.Key(2004, 168)) == 0 {
							return nil, gameplay.Deny("invalid ceremony preference")
						}
						mod := int64(2033)
						if id == 6109 {
							mod = 2034
						}
						if v != 0 {
							if err := m.Context.Engine.Require(p, m.Context.Engine.Config.Get("Mod", mod)["unlock_con"], 0); err != nil {
								return nil, err
							}
						}
						p.Set(id, v != 0)
					case 49126:
						if id != 49126 || v < 0 || v > 1 || gameplay.Get(p, gameplay.Key(2004, 998)) == 0 {
							return nil, gameplay.Deny("invalid instant trade preference")
						}
						p.Set(id, v != 0)
					case 1107:
						if id != 1107 || v != 0 && m.Context.Engine.Config.Get("Mastery", v) == nil {
							return nil, gameplay.Deny("invalid recommended mastery")
						}
						p.Set(id, v)
					case 6107:
						if id != 6107 || v < 0 || v > 1000000000 {
							return nil, gameplay.Deny("invalid mastery recommendation cost")
						}
						p.Set(id, v)
					case 7107:
						if id != 7107 || v != 0 && m.Context.Engine.Config.Get("Age", v) == nil {
							return nil, gameplay.Deny("invalid mastery display age")
						}
						p.Set(id, v)
					case 12107:
						if id != 12107 || m.Context.Engine.Config.Get("Mastery", v) == nil || gameplay.Get(p, 2107) != v && gameplay.Get(p, gameplay.Key(3107, v)) == 0 {
							return nil, gameplay.Deny("invalid selected mastery")
						}
						p.Set(id, v)
					case 6311:
						if id != 6311 || m.Context.Engine.Config.Get("Craft", v) == nil || gameplay.Get(p, gameplay.Key(2311, v)) == 0 {
							return nil, gameplay.Deny("invalid completed craft")
						}
						p.Set(id, v)
					case 33051:
						if id != 33051 || v < 0 || v > 1 || v == 1 && gameplay.Get(p, 34051) == 0 {
							return nil, gameplay.Deny("great wall batch not unlocked")
						}
						p.Set(id, v != 0)
					case 8077:
						if v != 0 || m.Context.Engine.Config.Get("Monster", id/100000) == nil {
							return nil, gameplay.Deny("invalid monster record acknowledgement")
						}
						p.Set(id, false)
					case 17074:
						if id != 17074 || v < 0 || v > 1 || (v == 1 && gameplay.Get(p, 13074) != -1) {
							return nil, gameplay.Deny("market one-key entitlement unavailable")
						}
						p.Set(id, v)
					case 10030, 12030, 14030, 17030, 12300, 13300, 14300, 17300:
						if err := m.Context.Engine.SaveGameplayPreference(p, id, v); err != nil {
							return nil, err
						}
					case 19300:
						if id != 19300 || m.Context.Engine.Config.Get("HouseScene", v) == nil || gameplay.Get(p, gameplay.Key(18300, v)) == 0 {
							return nil, gameplay.Deny("house scene not unlocked")
						}
						p.Set(id, v)
					case 21010:
						if err := m.Context.Engine.MapPosition(p, id/100000, v); err != nil {
							return nil, err
						}
					case 9012:
						if id != 9012 || (v != 0 && m.Context.Engine.Config.Get("Tech", v) == nil) {
							return nil, gameplay.Deny("invalid selected technology")
						}
						p.Set(id, v)
					case 32020, 36020:
						if id >= 100000 || (v == 0 && id != 36020) || v < 0 {
							return nil, gameplay.Deny("invalid building level batch preference")
						}
						if v != 0 {
							row := m.Context.Engine.Config.Get("BuildLvBatch", v)
							if row == nil {
								return nil, gameplay.Deny("unknown building level batch")
							}
							// Client initializes auto_lv=1 even before the feature opens.
							if v > 1 {
								if err := m.Context.Engine.Require(p, row["unlock_con"], 0); err != nil {
									return nil, err
								}
							}
						}
						p.Set(id, v)
					case 11025, 49022:
						if id >= 100000 || v < 0 || v > 1 {
							return nil, gameplay.Deny("invalid preference")
						}
						p.Set(id, v)
					case 13007:
						age := id / 100000
						// Main-page initialization acknowledges the current age's animation.
						// This preference does not grant arrival or ranking eligibility.
						if v != 1 || age <= 0 || m.Context.Engine.Config.Get("Age", age) == nil || (gameplay.Get(p, gameplay.Key(2007, age)) == 0 && gameplay.Get(p, 1007) < age) {
							return nil, gameplay.Deny("age not unlocked")
						}
						p.Set(id, v)
					case 9320, 11320:
						if _, integer := message.Integer(values[i+1]); !integer {
							return nil, gameplay.Deny("invalid astrology batch preference")
						}
						valid := id < 100000 && v == 1
						if id < 100000 {
							for _, option := range m.Context.Engine.Config.Constants.A("ASTROLOGY_DRAW_COUNT") {
								if gameconfig.Number(option) == v {
									valid = true
								}
							}
						}
						if !valid {
							return nil, gameplay.Deny("invalid astrology batch preference")
						}
						p.Set(id, v)
					case 3116:
						if _, integer := message.Integer(values[i+1]); !integer || id != 3116 || v < 0 || v != 0 && m.Context.Engine.Config.Get("RuneBox", v) == nil {
							return nil, gameplay.Deny("invalid rune box view preference")
						}
						p.Set(id, v)
					case 14161:
						// AssistantDt.setFunNewTag acknowledges a configured UI item only.
						if id < 100000 || m.Context.Engine.Config.Get("ButlerFun", id/100000) == nil || v < 0 || v > 1 {
							return nil, gameplay.Deny("invalid assistant feature acknowledgement")
						}
						p.Set(id, v)
					case 45051, 47051:
						// Original union entrance records milliseconds only to suppress
						// already viewed trophy/celebration popups, never to claim them.
						now := time.Now()
						if m.Context.Engine.Now != nil {
							now = m.Context.Engine.Now()
						}
						stamp := now.UnixMilli()
						shape := id == 45051 || id%100000 == 47051 && id/100000 > 0
						if _, integer := message.Integer(values[i+1]); !integer || !shape || v < stamp-300000 || v > stamp+300000 {
							return nil, gameplay.Deny("invalid union page acknowledgement")
						}
						p.Set(id, max(gameplay.Get(p, id), stamp))
					case 4161:
						now := m.Context.Engine.Sec()
						if _, integer := message.Integer(values[i+1]); !integer || id != 4161 || v < now-300 || v > now+300 {
							return nil, gameplay.Deny("invalid assistant page acknowledgement")
						}
						p.Set(id, now)
					case 4116, 5161, 5319:
						// Client red dots and assistant speech flags confer no entitlement.
						if id >= 100000 || v < 0 || v > 1 {
							return nil, gameplay.Deny("invalid login notification preference")
						}
						p.Set(id, v)
					case 11010:
						if v != 1 {
							return nil, gameplay.Deny("invalid guide completion")
						}
						if err := m.Context.Engine.Guide(p, id/100000); err != nil {
							return nil, err
						}
					case 6010:
						if err := m.Context.Engine.MapState(p, id/100000, v); err != nil {
							if gameplay.IsRefusal(err) {
								return nil, gameplay.Deny(fmt.Sprintf("map event %d -> %d: %s", id/100000, v, err))
							}
							return nil, err
						}
					default:
						p.Set(id, v)
					}
				}
				if chatChanged {
					if err := validateChatOrder(p); err != nil {
						return nil, err
					}
				}
				return map[string]any{}, nil
			})
			if mutationErr == nil && result.Response.Code == nil {
				result.Response.Changed = append(result.Response.Changed, joyAuthoritative...)
				if len(rejected) > 0 {
					result.Response.Data = map[string]any{"rejectedAttributes": rejected}
					result.Response.Code = proto.Refuse(q.Sequence, fmt.Sprintf("unsupported attributes rejected (count=%d ids=%v); valid settings saved", len(rejected), rejected[:min(8, len(rejected))])).Code
				}
			}
			return result, mutationErr
		}
		_, err := m.Context.Store.Transaction(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) }, func(p *storage.Role) error {
			for i := 0; i < len(values); i += 2 {
				id, _ := attributeID(values[i])
				p.Set(id, values[i+1])
			}
			return nil
		})
		if err != nil {
			return message.Result{}, fmt.Errorf("save settings: %w", err)
		}
		response := proto.Response{Sequence: q.Sequence, Data: map[string]any{}}
		if len(rejected) > 0 {
			response.Code = proto.Refuse(q.Sequence, "unsupported attributes rejected; valid settings saved").Code
			response.Data = map[string]any{"rejectedAttributes": rejected}
		}
		return message.Result{Response: response}, nil
	})
}
