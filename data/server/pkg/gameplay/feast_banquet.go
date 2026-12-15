package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) feastBanquetView(s *feastWorld, b *feastBanquet, viewer int64) map[string]any {
	count := 0
	for _, id := range b.Guests {
		if id == viewer {
			count++
		}
	}
	owner := s.Members[b.Owner]
	return map[string]any{"playerId": b.Owner, "banquetIndex": b.ID, "openTid": b.Open, "startTime": b.Start, "endTime": b.End, "playerIdList": b.Guests, "eatCount": count, "full": int64(len(b.Guests)) >= e.Config.Get("FeastOpen", b.Open).N("join_count"), "unionId": owner.Union, "joinCount": len(b.Guests), "score": int64(len(b.Guests)) * e.Config.Get("FeastOpen", b.Open).N("join_score"), "awardData": NewAward()}
}
func (e *Engine) feastEnded(s *feastWorld, m *feastMember) []any {
	out := []any{}
	for _, id := range feastIDs(s.Banquets) {
		b := s.Banquets[id]
		if b.Owner == m.ID && !b.Reported && (b.End <= e.Sec()*1000 || int64(len(b.Guests)) >= e.Config.Get("FeastOpen", b.Open).N("join_count")) {
			out = append(out, e.feastBanquetView(s, b, m.ID))
		}
	}
	return out
}
func (e *Engine) feastDinner(s *feastWorld, m *feastMember, r *storage.Role, peers map[string]*storage.Role, op string, args gameconfig.Row, award *Award) (any, error) {
	now := e.Sec() * 1000
	day := (e.Sec() + 28800) / 86400
	start := (day*86400 - 28800 + 18*3600) * 1000
	end := (day*86400 - 28800 + 86400) * 1000
	_, close, _ := e.activityPeriod()
	if end > close*1000 {
		end = close * 1000
	}
	inWindow := now >= start && now < end && e.activityOpen()
	switch op {
	case "banquetList":
		list := []any{}
		for _, id := range feastIDs(s.Banquets) {
			b := s.Banquets[id]
			if b.End > now {
				list = append(list, e.feastBanquetView(s, b, m.ID))
			}
		}
		return map[string]any{"banquetInfoList": list}, nil
	case "visitBanquet":
		target := s.Members[args.N("targetPlayerId")]
		if target == nil {
			return nil, Deny("host unavailable")
		}
		list := []any{}
		ate := 0
		for _, id := range feastIDs(s.Banquets) {
			b := s.Banquets[id]
			if b.Owner == target.ID && b.End > now {
				list = append(list, e.feastBanquetView(s, b, m.ID))
				for _, guest := range b.Guests {
					if guest == m.ID {
						ate++
					}
				}
			}
		}
		return map[string]any{"banquetDetailInfoList": list, "eatCount": ate}, nil
	case "hostBanquet", "prepareBanquet", "quickBanquet":
		id, count := args.N("openTid"), args.N("count")
		row := e.Config.Get("FeastOpen", id)
		if row == nil || count < 1 || count > 10 || len(s.Banquets)+int(count) > 5000 {
			return nil, Deny("invalid banquet batch")
		}
		if op == "hostBanquet" && !inWindow || op == "prepareBanquet" && (inWindow || start >= end) {
			return nil, Deny("banquet period unavailable")
		}
		if op == "quickBanquet" {
			previous := int64(0)
			for tid, n := range m.Hosted {
				if e.Config.Get("FeastOpen", tid).N("quality") >= row.N("quality") {
					previous += n
				}
			}
			if previous < 1 {
				return nil, Deny("quick banquet locked")
			}
		}
		expBefore, scoreBefore := m.Exp, m.Score
		for i, v := range row.A("need_items") {
			dish := gameconfig.Number(v)
			need := gameconfig.Number(row.A("need_items_counts")[i]) * count
			missing := need - Get(r, Key(13005, dish))
			if missing > 0 {
				if err := e.feastCook(r, m, award, dish, missing); err != nil {
					return nil, err
				}
			}
			if err := Spend(r, dish, need); err != nil {
				return nil, err
			}
		}
		// Cooking is a real intermediate producer; its consumed dish awards are
		// omitted from the displayed final reward, but remain in the item ledger.
		ids := []int64{}
		for i := int64(0); i < count; i++ {
			s.Serial++
			begin := now
			if op == "prepareBanquet" {
				begin = start
			}
			finish := begin + row.N("duration")*1000
			if finish > end {
				finish = end
			}
			if op == "quickBanquet" {
				finish = now
			}
			s.Banquets[s.Serial] = &feastBanquet{ID: s.Serial, Owner: m.ID, Open: id, Start: begin, End: finish, Guests: []int64{}}
			ids = append(ids, s.Serial)
		}
		if err := e.feastGain(r, m, award, row.N("exp")*count, row.N("score")*count); err != nil {
			return nil, err
		}
		m.Hosted[id] += count
		return map[string]any{"banquetIndexList": ids, "exp": m.Exp - expBefore, "score": m.Score - scoreBefore, "awardData": NewAward()}, nil
	case "joinBanquet", "oneKeyJoinBanquet":
		if !inWindow || m.Joins >= 10 {
			return nil, Deny("banquet attendance unavailable")
		}
		list := []*feastBanquet{}
		if op == "joinBanquet" {
			b := s.Banquets[args.N("banquetIndex")]
			if b == nil || b.Owner != args.N("targetPlayerId") {
				return nil, Deny("banquet unavailable")
			}
			list = append(list, b)
		} else {
			for _, id := range feastIDs(s.Banquets) {
				list = append(list, s.Banquets[id])
			}
		}
		success := int64(0)
		details := []any{}
		for _, b := range list {
			if m.Joins >= 10 {
				break
			}
			already := false
			for _, id := range b.Guests {
				if id == m.ID {
					already = true
				}
			}
			row := e.Config.Get("FeastOpen", b.Open)
			if b.Owner == m.ID || already || b.Start > now || b.End <= now || int64(len(b.Guests)) >= row.N("join_count") {
				continue
			}
			owner := s.Members[b.Owner]
			host := peers[owner.Account]
			if host == nil {
				return nil, Deny("host changed; retry attendance")
			}
			prize := e.Config.Tables["FeastJoinBanquet"]
			weights := []int64{}
			for _, p := range prize {
				weights = append(weights, p.N("weight"))
			}
			pick, err := bookRoll(weights)
			if err != nil {
				return nil, err
			}
			if err := e.Grant(r, award, prize[pick].N("item"), prize[pick].N("count")); err != nil {
				return nil, err
			}
			if err := e.feastGain(r, m, NewAward(), 0, 50); err != nil {
				return nil, err
			}
			if err := e.feastGain(host, owner, NewAward(), 0, row.N("join_score")); err != nil {
				return nil, err
			}
			b.Guests = append(b.Guests, m.ID)
			m.Joins++
			success++
			details = append(details, map[string]any{"playerId": b.Owner, "banquetIndex": b.ID, "score": 50})
		}
		if success == 0 {
			return nil, Deny("no available banquet seat")
		}
		return map[string]any{"score": success * 50, "awardData": award, "count": success, "joinCount": success, "banquetInfoList": details}, nil
	case "reportBanquet":
		ids := args.A("banquetIndexList")
		if len(ids) > 5000 {
			return nil, Deny("invalid settlement acknowledgement")
		}
		for _, v := range ids {
			b := s.Banquets[gameconfig.Number(v)]
			if b == nil || b.Owner != m.ID || (b.End > now && int64(len(b.Guests)) < e.Config.Get("FeastOpen", b.Open).N("join_count")) {
				return nil, Deny("banquet not finished")
			}
			b.Reported = true
		}
		return map[string]any{}, nil
	case "getTypeTitle":
		typ := args.N("type")
		row := e.Config.Get("FeastDishType", typ)
		if row == nil || m.Title != 0 || m.Hosted[row.N("title_need")] < 100 || e.ServerOpenDay(r) < 13 {
			return nil, Deny("banquet title locked")
		}
		if err := e.Grant(r, award, row.N("title_award"), 1); err != nil {
			return nil, err
		}
		m.Title = typ
		return award, nil
	}
	return nil, Deny("unknown feast operation")
}
