package gameplay

import "shiguang/pkg/storage"

// The client considers both complete (2) and claimed (3) tasks sufficient for
// a chapter claim. Settle only durable complete tasks, never infer completion
// merely from the chapter number. Called within the role transaction.
func (e *Engine) SettleStoryTaskRewards(r *storage.Role, chapter int64, award *Award) error {
	row := e.Config.Get("StoryChapter", chapter)
	if row == nil {
		return Deny("unknown chapter")
	}
	for _, task := range e.Config.Tables["ComTask"] {
		id := task.N("tid")
		if task.N("lib") != row.N("task_lib") || Get(r, Key(27010, id)) != 2 {
			continue
		}
		if err := e.GrantPairs(r, award, task.A("award")); err != nil {
			return err
		}
		r.Set(Key(27010, id), 3)
	}
	return nil
}

func (e *Engine) reconcileStoryTaskRewards(r *storage.Role) error {
	for _, chapter := range e.Config.Tables["StoryChapter"] {
		if chapter.N("tid") > Get(r, 31010) {
			continue
		}
		if err := e.SettleStoryTaskRewards(r, chapter.N("tid"), NewAward()); err != nil {
			return err
		}
	}
	return nil
}
