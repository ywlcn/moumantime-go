package task

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

type Module struct{ Context *message.Context }

func (*Module) Name() string { return "task" }
func ids(v any) ([]int64, error) {
	a, ok := v.([]any)
	if !ok || len(a) == 0 || len(a) > 128 {
		return nil, gameplay.Deny("invalid task list")
	}
	out := []int64{}
	seen := map[int64]bool{}
	for _, v := range a {
		id, ok := message.Integer(v)
		if !ok || id <= 0 || seen[id] {
			return nil, gameplay.Deny("invalid or duplicate task ID")
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}
func (m *Module) RegisterHandlers(reg *message.Registry) {
	reg.Register("task", "finishTimeTask", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid timed task")
			}
			id, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid timed task ID")
			}
			return m.Context.Engine.FinishTimeTask(r, id)
		})
	})
	for _, op := range []string{"finishGuide", "full", "finish", "comFull", "comFinish", "comValid", "comDisValid", "getStoryChapterAward", "getDailyTaskBoxAward"} {
		op := op
		reg.Register("task", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				e := m.Context.Engine
				c := e.Config
				award := gameplay.NewAward()
				switch op {
				case "getDailyTaskBoxAward":
					return e.DailyBox(r)
				case "finishGuide":
					obj, err := message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid guide request")
					}
					list, err := ids(obj["guides"])
					if err != nil {
						return nil, err
					}
					for _, id := range list {
						if err = e.Guide(r, id); err != nil {
							return nil, err
						}
					}
					return map[string]any{}, nil
				case "full", "finish":
					id := gameplay.Get(r, 1010)
					t := c.Get("Task", id)
					if t == nil {
						return nil, gameplay.Deny("no active task")
					}
					if err := e.Require(r, t["need_con"], gameplay.Get(r, 2010)); err != nil {
						return nil, err
					}
					if op == "full" {
						r.Set(3010, true)
						return map[string]any{}, nil
					}
					if err := e.Grant(r, award, t.N("award_item"), t.N("award_value")); err != nil {
						return nil, err
					}
					next := int64(0)
					for _, row := range c.Tables["Task"] {
						if row.N("tid") > id && (next == 0 || row.N("tid") < next) {
							next = row.N("tid")
						}
					}
					r.Set(4010, id)
					r.Set(1010, next)
					r.Set(3010, false)
					r.Set(2010, 0)
					if n := c.Get("Task", next); n != nil {
						typ := c.Get("TaskType", n.N("type"))
						if typ != nil && typ.B("reset_count") {
							value, err := e.Value(r, n["need_con"])
							if err != nil {
								return nil, err
							}
							r.Set(2010, value)
						}
					}
					return map[string]any{"awardData": award, "finishCount": 1}, nil
				case "comFull", "comFinish", "comValid", "comDisValid":
					list, err := ids(q.Data)
					if err != nil {
						return nil, err
					}
					for _, id := range list {
						t := c.Get("ComTask", id)
						if t == nil || gameplay.Get(r, gameplay.Key(28010, t.N("lib"))) == 0 {
							return nil, gameplay.Deny("task library locked")
						}
						state := gameplay.Get(r, gameplay.Key(27010, id))
						if t.N("mod") > 0 && gameplay.Get(r, gameplay.Key(2004, t.N("mod"))) == 0 {
							return nil, gameplay.Deny("task module locked")
						}
						if op == "comFinish" && state == 3 {
							continue
						}
						switch op {
						case "comValid":
							if state != 4 {
								return nil, gameplay.Deny("task not waiting")
							}
							if err = e.Require(r, t["active_con"], 0); err != nil {
								return nil, err
							}
							r.Set(gameplay.Key(27010, id), 1)
						case "comDisValid":
							kind, _ := gameplay.Args(t["cancel_con"])
							if kind == 9999 || state == 0 || state == 3 {
								return nil, gameplay.Deny("task cannot expire")
							}
							if err = e.Require(r, t["cancel_con"], 0); err != nil {
								return nil, err
							}
							r.Set(gameplay.Key(27010, id), 5)
						default:
							if state != 1 && state != 2 {
								return nil, gameplay.Deny("task inactive")
							}
							if state == 1 {
								if err = e.Require(r, t["need_con"], gameplay.Get(r, gameplay.Key(26010, id))); err != nil {
									return nil, err
								}
							}
							if op == "comFull" {
								r.Set(gameplay.Key(27010, id), 2)
							} else {
								if t.N("lib") == 201 {
									err = e.Grant(r, award, 101000, (id-500)*20)
								} else {
									err = e.GrantPairs(r, award, t.A("award"))
								}
								if err != nil {
									return nil, err
								}
								r.Set(gameplay.Key(27010, id), 3)
							}
						}
					}
					if op == "comFinish" {
						return award, nil
					}
					return map[string]any{}, nil
				case "getStoryChapterAward":
					id, ok := message.Integer(q.Data)
					if !ok {
						return nil, gameplay.Deny("invalid chapter")
					}
					chapter := c.Get("StoryChapter", id)
					if chapter == nil {
						return nil, gameplay.Deny("unknown chapter")
					}
					if gameplay.Get(r, 31010) >= id {
						return award, nil
					}
					if gameplay.Get(r, 31010)+1 != id {
						return nil, gameplay.Deny("chapter locked")
					}
					count := 0
					for _, t := range c.Tables["ComTask"] {
						if t.N("lib") != chapter.N("task_lib") {
							continue
						}
						count++
						state := gameplay.Get(r, gameplay.Key(27010, t.N("tid")))
						if state != 2 && state != 3 {
							return nil, gameplay.Deny("chapter tasks unfinished")
						}
					}
					if count == 0 {
						return nil, gameplay.Deny("empty chapter")
					}
					if err := e.SettleStoryTaskRewards(r, id, award); err != nil {
						return nil, err
					}
					if err := e.GrantPairs(r, award, chapter.A("award")); err != nil {
						return nil, err
					}
					r.Set(31010, id)
					return award, nil
				}
				return nil, gameplay.Deny("unsupported task operation")
			})
		})
	}
}
