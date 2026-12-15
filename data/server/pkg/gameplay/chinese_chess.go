package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const ChineseChessActivityID int64 = 840

// Original CNChessGamePage uses a 701x794 board and 100-unit grid spacing.
// Coordinates start at the bottom left: x=0..7, y=0..8.
const cnBoardWidth, cnBoardHeight int64 = 8, 9

type cnPiece struct {
	X  int64 `json:"x" msgpack:"x"`
	Y  int64 `json:"y" msgpack:"y"`
	No int64 `json:"chessNo" msgpack:"chessNo"`
	ID int64 `json:"chessId" msgpack:"chessId"`
}
type cnGame struct {
	No, Status, Step, Score, Revives, SelfRevives, Power, Spawned int64
	Self                                                          cnPiece
	Chess, Next                                                   []cnPiece
	Killer                                                        *cnPiece
	Settled                                                       any
}
type cnState struct {
	Period, Day, Used, Serial, Top int64
	Won                            bool
	Game, Practice                 *cnGame
	Skins                          map[int64]bool
}

func chineseChessDefinition() ActivityDefinition {
	return activityDefinitionByID(840)
}
func decorateChineseChess(detail map[string]any) {
	dc := detail["detailConfig"].(map[string]any)
	cc := dc["commonConfig"].(map[string]any)
	params := []any{}
	values := cnParameters()
	keys := []string{}
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		params = append(params, map[string]any{"param": k, "value": values[k]})
	}
	cc["paramConfig"] = params
	chess := []any{}
	for _, rule := range cnRules.Chess {
		chess = append(chess, map[string]any{"id": rule.ID, "score": rule.Score})
	}
	skins := []any{}
	for _, s := range cnRules.Skins {
		skins = append(skins, map[string]any{"id": s.ID, "type": s.Type, "chessId": s.ChessID, "value": s.Value, "showName": s.Name, "desc": s.Description, "costList": cnRewardText(s.Cost, "|")})
	}
	raw, _ := json.Marshal(map[string]any{"chess": chess, "skins": skins})
	dc["uniqueConfig"] = string(raw)
	for _, v := range cc["mallConfig"].([]any) {
		m := v.(map[string]any)["mallTempMsg"].(map[string]any)
		m["shopType"] = 263
		if m["id"].(int64) >= 3 {
			m["shopType"] = 264
		}
	}
}
func (e *Engine) cnState(r *storage.Role) (*cnState, error) {
	s, err := readPrivate[*cnState](r, "chinese-chess:v1")
	if err != nil {
		return nil, err
	}
	p, _, _ := e.activityPeriod()
	day := (e.Sec() + 28800) / 86400
	if s == nil {
		s = &cnState{Skins: map[int64]bool{}}
	}
	if s.Period != p {
		s.Period = p
		s.Top = 0
		s.Won = false
		s.Game = nil
		s.Practice = nil
	}
	if s.Day != day {
		s.Day = day
		s.Used = 0
	}
	for _, g := range []*cnGame{s.Game, s.Practice} {
		if err := cnFitBoard(g); err != nil {
			return nil, err
		}
	}
	return s, nil
}
func (e *Engine) ChineseChessProject(r *storage.Role) error {
	if Get(r, Key(2004, 5921)) == 0 {
		return nil
	}
	s, err := e.cnState(r)
	if err != nil {
		return err
	}
	return e.cnSave(r, s)
}
func (e *Engine) cnSave(r *storage.Role, s *cnState) error {
	r.Set(5170, max(0, cnRules.FreePlays-s.Used))
	r.Set(6170, s.Top)
	status := int64(2)
	if s.Game != nil {
		status = s.Game.Status
	}
	r.Set(8170, status)
	p, err := e.activityProgress(r, 840)
	if err != nil {
		return err
	}
	p.Score = s.Top
	if err = saveActivityProgress(r, 840, p); err != nil {
		return err
	}
	return writePrivate(r, "chinese-chess:v1", s)
}
func cnPieceAt(list []cnPiece, x, y int64) *cnPiece {
	for _, p := range list {
		if p.X == x && p.Y == y {
			return &p
		}
	}
	return nil
}
func cnAbs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
func cnSign(n int64) int64 {
	if n < 0 {
		return -1
	}
	if n > 0 {
		return 1
	}
	return 0
}

// Exact original CNChessPosMgr geometry: no river/palace restriction; cannon
// attacks cross one screen, horse/elephant legs are blocked by surviving pieces.
func cnAttack(p cnPiece, x, y int64, list []cnPiece) bool {
	dx, dy := cnAbs(x-p.X), cnAbs(y-p.Y)
	if dx+dy == 0 {
		return false
	}
	switch p.ID {
	case 1001, 1007:
		return dx+dy == 1
	case 1002:
		return dx == 1 && dy == 1
	case 1003:
		return dx == 2 && dy == 2 && cnPieceAt(list, (x+p.X)/2, (y+p.Y)/2) == nil
	case 1005:
		if dx == 2 && dy == 1 {
			return cnPieceAt(list, p.X+cnSign(x-p.X), p.Y) == nil
		}
		return dx == 1 && dy == 2 && cnPieceAt(list, p.X, p.Y+cnSign(y-p.Y)) == nil
	case 1004, 1006:
		if dx != 0 && dy != 0 {
			return false
		}
		blocks := 0
		for a, b := p.X+cnSign(x-p.X), p.Y+cnSign(y-p.Y); a != x || b != y; a, b = a+cnSign(x-p.X), b+cnSign(y-p.Y) {
			if cnPieceAt(list, a, b) != nil {
				blocks++
			}
		}
		if p.ID == 1004 {
			return blocks == 1
		}
		return blocks == 0
	}
	return false
}
func cnRemove(list []cnPiece, no int64) []cnPiece {
	out := []cnPiece{}
	for _, p := range list {
		if p.No != no {
			out = append(out, p)
		}
	}
	return out
}
func cnScore(s *cnState, id int64) int64 {
	bonus := int64(0)
	for _, skin := range cnRules.Skins {
		if s.Skins[skin.ID] && (skin.Type == 1 || skin.ChessID == id) {
			bonus += skin.Value
		}
	}
	for _, rule := range cnRules.Chess {
		if rule.ID == id {
			return rule.Score * (1000 + bonus) / 1000
		}
	}
	return 0
}
func cnNew(no int64) *cnGame {
	return &cnGame{No: no, Self: cnPiece{4, 8, 0, 1006}, Chess: []cnPiece{{4, 7, 1, 1001}, {0, 0, 2, 1002}}, Next: []cnPiece{{7, 0, 3, 1003}}, Spawned: 3}
}
func cnQueue(g *cnGame) error {
	g.Next = []cnPiece{}
	if g.Spawned >= cnRules.SpawnLimit {
		return nil
	}
	empty := []cnPiece{}
	for x := int64(0); x < cnBoardWidth; x++ {
		for y := int64(0); y < cnBoardHeight; y++ {
			if (x != g.Self.X || y != g.Self.Y) && cnPieceAt(g.Chess, x, y) == nil {
				empty = append(empty, cnPiece{X: x, Y: y})
			}
		}
	}
	if len(empty) == 0 {
		return Deny("chess board full")
	}
	v, err := randomBelow(int64(len(empty)))
	if err != nil {
		return err
	}
	p := empty[v]
	g.Spawned++
	p.No = g.Spawned
	p.ID = 1001 + (g.Spawned-1)%7
	g.Next = append(g.Next, p)
	return nil
}
func cnBoard(g *cnGame, can bool) map[string]any {
	turn := cnRules.SpawnWave - g.Step%cnRules.SpawnWave
	if len(g.Next) == 0 {
		turn = 0
	}
	return map[string]any{"gameNo": g.No, "gameStatus": g.Status, "step": g.Step, "score": g.Score, "selfChess": g.Self, "chess": g.Chess, "nextChess": g.Next, "nextTurn": turn, "reviveTimes": g.Revives, "reviveSelfCount": g.SelfRevives, "canReviveSelf": can, "powerTimes": g.Power, "passTimes": int64(0)}
}
func (e *Engine) ChineseChessData(r *storage.Role) (any, error) {
	s, err := e.cnState(r)
	if err != nil {
		return nil, err
	}
	status := int64(2)
	if s.Game != nil {
		status = s.Game.Status
	}
	ids := []int64{}
	skins := []any{}
	for _, skin := range cnRules.Skins {
		id := skin.ID
		if s.Skins[id] {
			ids = append(ids, id)
			chess := int64(0)
			if skin.Type == 2 {
				chess = skin.ChessID
			}
			skins = append(skins, map[string]any{"chessId": chess, "skinId": id})
		}
	}
	return map[string]any{"hp": max(0, cnRules.FreePlays-s.Used), "gameStatus": status, "topScore": s.Top, "topRank": Get(r, 7170), "skinId": ids, "skinData": skins}, nil
}
func (e *Engine) ChineseChess(r *storage.Role, op string, a gameconfig.Row) (any, error) {
	if _, err := e.genericDefinition(r, 840); err != nil {
		return nil, err
	}
	s, err := e.cnState(r)
	if err != nil {
		return nil, err
	}
	if op == "syncUserData" {
		if err = e.cnSave(r, s); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	}
	if !e.activityOpen() {
		return nil, Deny("chess activity settled")
	}
	practice := op == "enterPractice" || op == "movePractice" || op == "operatePractice"
	g := s.Game
	if practice {
		g = s.Practice
	}
	progress, err := e.activityProgress(r, 840)
	if err != nil {
		return nil, err
	}
	can := !practice && progress.Tiers[1]
	var out any
	switch op {
	case "enter", "enterPractice":
		if g == nil || g.Status == 2 {
			if !practice {
				if s.Used < cnRules.FreePlays {
					s.Used++
				} else if err = Spend(r, cnRules.EntryCost.Item, cnRules.EntryCost.Count); err != nil {
					return nil, err
				}
			}
			s.Serial++
			g = cnNew(s.Serial)
			if practice {
				s.Practice = g
			} else {
				s.Game = g
			}
		}
		out = cnBoard(g, can)
	case "move", "movePractice":
		if g == nil || g.Status != 0 || g.Step >= cnRules.WinRound {
			return nil, Deny("no active chess game")
		}
		x, y := a.N("x"), a.N("y")
		power, ok := a["isPowerOn"].(bool)
		if !ok || x < 0 || x >= cnBoardWidth || y < 0 || y >= cnBoardHeight || (x == g.Self.X && y == g.Self.Y) || (x != g.Self.X && y != g.Self.Y) {
			return nil, Deny("invalid rook move")
		}
		if !power && !cnAttack(g.Self, x, y, g.Chess) {
			return nil, Deny("blocked rook path")
		}
		if power && !practice {
			if err = Spend(r, cnRules.ReinforceItem, 1); err != nil {
				return nil, err
			}
		}
		dead := map[int64]bool{}
		if p := cnPieceAt(g.Chess, x, y); p != nil {
			dead[p.No] = true
		}
		if power {
			for ax, ay := g.Self.X+cnSign(x-g.Self.X), g.Self.Y+cnSign(y-g.Self.Y); ; ax, ay = ax+cnSign(x-g.Self.X), ay+cnSign(y-g.Self.Y) {
				if p := cnPieceAt(g.Chess, ax, ay); p != nil {
					dead[p.No] = true
				}
				if ax == x && ay == y {
					break
				}
			}
		}
		if g.Power > 0 {
			for _, p := range g.Chess {
				if p.X == x || p.Y == y {
					dead[p.No] = true
				}
			}
			g.Power--
		}
		for _, p := range g.Chess {
			if dead[p.No] {
				g.Score += cnScore(s, p.ID)
				if p.ID == 1007 {
					g.Power = cnRules.SkillWaves
				}
			}
		}
		kept := []cnPiece{}
		for _, p := range g.Chess {
			if !dead[p.No] {
				kept = append(kept, p)
			}
		}
		g.Chess = kept
		g.Self.X = x
		g.Self.Y = y
		g.Step++
		g.Killer = nil
		auto := false
		for _, p := range g.Chess {
			if cnAttack(p, x, y, g.Chess) {
				killer := p
				killer.X = x
				killer.Y = y
				g.Killer = &killer
				g.Chess = cnRemove(g.Chess, p.No)
				if can && g.SelfRevives == 0 {
					g.SelfRevives++
					auto = true
					g.Score += cnScore(s, p.ID)
				} else {
					g.Status = 1
					g.Chess = append(g.Chess, killer)
				}
				break
			}
		}
		if g.Status == 0 && g.Step%cnRules.SpawnWave == 0 && len(g.Next) > 0 {
			for _, p := range g.Next {
				if p.X == x && p.Y == y || cnPieceAt(g.Chess, p.X, p.Y) != nil {
					continue
				}
				g.Chess = append(g.Chess, p)
			}
			if err = cnQueue(g); err != nil {
				return nil, err
			}
		}
		v := cnBoard(g, can)
		v["moveChess"] = g.Killer
		v["isRevive"] = auto
		out = v
	case "operate", "operatePractice":
		typ := a.N("type")
		if typ == 2 {
			if practice {
				return nil, Deny("practice skin unavailable")
			}
			id := a.N("skinId")
			skin := cnSkin(id)
			if skin == nil {
				return nil, Deny("unknown skin")
			}
			if s.Skins[id] {
				return nil, Deny("skin already unlocked")
			}
			for _, cost := range skin.Cost {
				if Get(r, Key(13005, cost.Item)) < cost.Count {
					return nil, Deny("skin cost insufficient")
				}
			}
			for _, cost := range skin.Cost {
				if err = Spend(r, cost.Item, cost.Count); err != nil {
					return nil, err
				}
			}
			s.Skins[id] = true
			r.Set(Key(10170, id), true)
			key := int64(0)
			if skin.Type == 2 {
				key = skin.ChessID
			}
			r.Set(Key(9170, key), id)
			out = map[string]any{}
			break
		}
		if g == nil || (a.N("gameNo") != g.No && !(typ == 0 && a.N("gameNo") == 0 && g.Settled != nil)) {
			return nil, Deny("chess game changed")
		}
		if typ == 0 {
			if g.Settled != nil {
				return g.Settled, nil
			}
			reward, first := NewAward(), NewAward()
			if !practice {
				if err = e.cnGrant(r, reward, cnEvaluation(g.Score).Rewards); err != nil {
					return nil, err
				}
				if len(g.Chess) == 0 && len(g.Next) == 0 && !s.Won {
					s.Won = true
					if err = e.cnGrant(r, first, cnRules.WinReward); err != nil {
						return nil, err
					}
				}
				s.Top = max(s.Top, g.Score)
			}
			g.Status = 2
			out = map[string]any{"score": g.Score, "topScore": s.Top, "topRank": 0, "lastRank": 0, "reward": reward, "firstReward": first}
			g.Settled = out
		} else if typ == 1 {
			if g.Status != 1 || g.Revives < 0 || g.Revives >= int64(len(cnRules.ReviveCosts)) || g.Killer == nil {
				return nil, Deny("revival unavailable")
			}
			if !practice {
				if err = Spend(r, cnRules.ReviveItem, cnRules.ReviveCosts[g.Revives]); err != nil {
					return nil, err
				}
			}
			g.Revives++
			g.Status = 0
			g.Score += cnScore(s, g.Killer.ID)
			g.Chess = cnRemove(g.Chess, g.Killer.No)
			out = cnBoard(g, can)
		} else {
			return nil, Deny("unknown chess operation")
		}
	default:
		return nil, Deny("unknown chess command")
	}
	if err = e.cnSave(r, s); err != nil {
		return nil, err
	}
	return out, nil
}
func (e *Engine) ChineseChessUISetting(r *storage.Role, id, value int64) error {
	if _, err := e.genericDefinition(r, 840); err != nil {
		return err
	}
	s, err := e.cnState(r)
	if err != nil {
		return err
	}
	base, index := id%100000, id/100000
	switch base {
	case 1170:
		if index < 1001 || index > 1007 || value < 0 || value > 3 {
			return Deny("invalid chess tooltip")
		}
	case 2170:
		if index != 0 || value != 840 || (s.Game == nil && s.Practice == nil) {
			return Deny("chess guide unavailable")
		}
	case 3170:
		if index != 0 || (value != 1 && value != 2) || (value == 1 && s.Game == nil) || (value == 2 && s.Practice == nil) {
			return Deny("chess guide game unavailable")
		}
	default:
		return Deny("chess display not writable")
	}
	r.Set(id, value)
	return nil
}

func (e *Engine) ChineseChessRankView(r *storage.Role, roles []*storage.Role, out any) error {
	players, states, err := e.genericParticipants(r, roles, 840)
	if err != nil {
		return err
	}
	rank := int64(0)
	for i, p := range players {
		if states[p.ID].Score > 0 && p.ID == r.ID {
			rank = int64(i + 1)
			break
		}
	}
	old := Get(r, 7170)
	r.Set(7170, rank)
	if result, ok := out.(map[string]any); ok {
		if _, settled := result["reward"]; settled {
			result["topRank"] = rank
			result["lastRank"] = old
		}
	}
	return nil
}
