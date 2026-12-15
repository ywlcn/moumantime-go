// Package admin exposes an opt-in, authenticated loopback API for the PHP console.
package admin

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"sort"
	"strings"
)

const journalKey = "admin-operations:v1"

var requestID = regexp.MustCompile(`^[a-zA-Z0-9_-]{16,80}$`)

type Handler struct {
	Store     *storage.Store
	Engine    *gameplay.Engine
	Token     string
	ServerID  int64
	Committed func(account, operation string)
}
type Command struct {
	RoleID    int64   `json:"roleId"`
	RequestID string  `json:"requestId"`
	Operator  string  `json:"operator"`
	Reason    string  `json:"reason"`
	Operation string  `json:"operation"`
	Amount    int64   `json:"amount"`
	MallID    int64   `json:"mallId"`
	Title     string  `json:"title"`
	Content   string  `json:"content"`
	Items     []int64 `json:"items"`
	Counts    []int64 `json:"counts"`
}
type Receipt struct {
	Command Command `json:"command"`
	Time    int64   `json:"time"`
	Result  any     `json:"result"`
}

func reply(w http.ResponseWriter, status int, data any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]any{"error": msg})
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return fmt.Errorf("trailing JSON")
	}
	return nil
}
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	want := sha256.Sum256([]byte(h.Token))
	got := sha256.Sum256([]byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")))
	if len(h.Token) < 32 || subtle.ConstantTimeCompare(want[:], got[:]) != 1 {
		fail(w, 401, "管理接口认证失败")
		return
	}
	if r.Method != "POST" {
		fail(w, 405, "仅支持 POST")
		return
	}
	if h.Engine == nil || h.Store == nil {
		fail(w, 503, "玩法服务未启用")
		return
	}
	switch r.URL.Path {
	case "/catalog":
		var input struct{}
		if decode(w, r, &input) != nil {
			fail(w, 400, "请求格式错误")
			return
		}
		products := []map[string]any{}
		for _, row := range h.Engine.Config.Tables["MallConfig"] {
			if row.N("shopType") == 901 && row.N("buyLimit") == -1 && row.N("buyLimitType") == 0 && !row.B("just_audit") {
				p := h.Engine.Config.Get("RechargePrice", row.N("rechargeId"))
				if p != nil {
					products = append(products, map[string]any{"id": row.N("tid"), "name": row["name"], "priceCent": p.N("price_cent"), "reward": row["reward"]})
				}
			}
		}
		sort.Slice(products, func(i, j int) bool { return products[i]["id"].(int64) < products[j]["id"].(int64) })
		reply(w, 200, map[string]any{"serverId": h.ServerID, "products": products, "voucherItem": 101035})
	case "/role":
		var q struct {
			Username string `json:"username"`
			RoleID   int64  `json:"roleId"`
		}
		if decode(w, r, &q) != nil || (q.Username == "") == (q.RoleID == 0) {
			fail(w, 400, "请填写账号或角色 ID 其中一项")
			return
		}
		var role *storage.Role
		var err error
		if q.Username != "" {
			a, e := h.Store.Account(strings.ToLower(strings.TrimSpace(q.Username)))
			err = e
			if err == nil {
				var roles map[string]*storage.Role
				roles, err = h.Store.RolesByAccount([]string{a.RoleAccount})
				role = roles[a.RoleAccount]
			}
		} else {
			role, err = h.role(q.RoleID)
		}
		if err != nil || role == nil || gameplay.Get(role, 1061) != h.ServerID {
			fail(w, 404, "未找到本服角色，请先进入游戏创建角色")
			return
		}
		records := map[string]Receipt{}
		if raw := role.Data[journalKey]; len(raw) > 0 {
			if json.Unmarshal(raw, &records) != nil {
				fail(w, 500, "操作流水读取失败")
				return
			}
		}
		history := []Receipt{}
		for _, v := range records {
			history = append(history, v)
		}
		sort.Slice(history, func(i, j int) bool { return history[i].Time > history[j].Time })
		if len(history) > 50 {
			history = history[:50]
		}
		reply(w, 200, map[string]any{"roleId": role.ID, "serverId": h.ServerID, "name": role.Attributes["7001"], "level": gameplay.Get(role, 5001), "voucher": gameplay.Get(role, gameplay.Key(13005, 101035)), "jade": gameplay.Get(role, gameplay.Key(13005, 101000)), "recharge": gameplay.Get(role, 1015), "history": history})
	case "/execute":
		var c Command
		if decode(w, r, &c) != nil {
			fail(w, 400, "请求格式错误")
			return
		}
		result, err := h.Execute(c)
		if err != nil {
			if gameplay.IsRefusal(err) {
				fail(w, 400, err.Error())
			} else {
				fail(w, 500, "提交结果未知或存储失败，请用原流水号重试核对")
			}
			return
		}
		reply(w, 200, result)
	default:
		fail(w, 404, "接口不存在")
	}
}
func (h *Handler) role(id int64) (*storage.Role, error) {
	if id <= 0 {
		return nil, gameplay.Deny("角色 ID 无效")
	}
	roles, err := h.Store.RolesByID([]int64{id})
	if err != nil {
		return nil, err
	}
	role := roles[id]
	if role == nil || gameplay.Get(role, 1061) != h.ServerID {
		return nil, gameplay.Deny("角色不存在或不属于本服")
	}
	return role, nil
}

// The receipt and assets share the existing authoritative role transaction.
// A retry after an unknown outcome must use the same role and requestId.
func (h *Handler) Execute(c Command) (any, error) {
	if !requestID.MatchString(c.RequestID) || strings.TrimSpace(c.Operator) == "" || len(c.Operator) > 80 || strings.TrimSpace(c.Reason) == "" || len(c.Reason) > 600 {
		return nil, gameplay.Deny("流水号、操作人或原因无效")
	}
	role, err := h.role(c.RoleID)
	if err != nil {
		return nil, err
	}
	var result any
	// MySQL validates the initializer's account even when the row exists.
	// Keep ID zero: if the role disappears, the ownership check below rejects
	// and rolls back instead of recreating a stale administrative snapshot.
	_, err = h.Store.TransactionIfChanged(role.Account, func() *storage.Role { return &storage.Role{Account: role.Account} }, func(r *storage.Role) error {
		if r.ID != c.RoleID || gameplay.Get(r, 1061) != h.ServerID {
			return gameplay.Deny("角色归属发生变化")
		}
		journal := map[string]Receipt{}
		if raw := r.Data[journalKey]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &journal); err != nil {
				return err
			}
		}
		if old, ok := journal[c.RequestID]; ok {
			a, _ := json.Marshal(old.Command)
			b, _ := json.Marshal(c)
			if string(a) != string(b) {
				return gameplay.Deny("流水号已被其他内容使用")
			}
			result = old.Result
			return nil
		}
		// Never evict an applied ID: old requests must not become valid again.
		if len(journal) >= 5000 {
			return gameplay.Deny("操作流水已达上限，请先由维护人员归档设计迁移")
		}
		before := map[string]any{}
		for k, v := range r.Attributes {
			before[k] = v
		}
		var out any
		switch c.Operation {
		case "voucher":
			if c.Amount <= 0 || c.Amount > 1000000 || c.MallID != 0 || c.Title != "" || c.Content != "" || len(c.Items)+len(c.Counts) > 0 {
				return gameplay.Deny("代金数量范围为 1–1000000，不能混入其他操作参数")
			}
			award := gameplay.NewAward()
			if err := h.Engine.Grant(r, award, 101035, c.Amount); err != nil {
				return err
			}
			out = award
		case "recharge":
			row := h.Engine.Config.Get("MallConfig", c.MallID)
			if c.Amount != 0 || c.Title != "" || c.Content != "" || len(c.Items)+len(c.Counts) > 0 || row == nil || row.N("shopType") != 901 || row.B("just_audit") || row.N("buyLimit") != -1 || row.N("buyLimitType") != 0 {
				return gameplay.Deny("仅支持普通充值档位补单")
			}
			price := h.Engine.Config.Get("RechargePrice", row.N("rechargeId"))
			if price == nil || price.N("tong_bao") <= 0 {
				return gameplay.Deny("充值配置无效")
			}
			// Administrative compensation supplies precisely the price, then uses the
			// native purchase path (first-double, counters, activity observation).
			if err := h.Engine.Grant(r, gameplay.NewAward(), 101035, price.N("tong_bao")); err != nil {
				return err
			}
			hash := sha256.Sum256([]byte(c.RequestID))
			nonce := fmt.Sprintf("%016x", h.Engine.Sec()) + hex.EncodeToString(hash[:16])
			var err error
			out, err = h.Engine.TongBaoRecharge(r, 0, c.MallID, nonce, 1)
			if err != nil {
				return err
			}
		case "mail":
			if c.Amount != 0 || c.MallID != 0 || strings.TrimSpace(c.Title) == "" || len(c.Title) > 180 || strings.TrimSpace(c.Content) == "" || len(c.Content) > 9000 || len(c.Items) > 20 || len(c.Items) != len(c.Counts) {
				return gameplay.Deny("邮件标题、正文或附件无效（最多 20 项）")
			}
			var award *gameplay.Award
			if len(c.Items) > 0 {
				award = gameplay.NewAward()
				seen := map[int64]bool{}
				for i, id := range c.Items {
					if seen[id] || c.Counts[i] <= 0 || c.Counts[i] > 1000000000 {
						return gameplay.Deny("附件重复或数量超限")
					}
					seen[id] = true
					award.IDs = append(award.IDs, id)
					award.Counts = append(award.Counts, c.Counts[i])
				}
			}
			// Client Mail._updateMail uses language/title/content/sender JSON for 998.
			content, _ := json.Marshal([]map[string]string{{"language": "zh_cn", "title": c.Title, "content": c.Content, "sender": "运营团队"}})
			uid, err := h.Engine.DeliverMail(r, "admin:"+c.RequestID, 998, string(content), award)
			if err != nil {
				return err
			}
			out = map[string]any{"mailUid": uid}
		default:
			return gameplay.Deny("不支持的管理操作")
		}
		if err := h.Engine.ObserveActivities(r, before); err != nil {
			return err
		}
		statusMessage := "已持久化；在线角色将在下一次心跳刷新"
		if c.Operation == "mail" {
			statusMessage = "已持久化；在线角色约1秒内收到新邮件提醒，邮件附件需领取"
		}
		result = map[string]any{"requestId": c.RequestID, "roleId": r.ID, "operation": c.Operation, "result": out, "message": statusMessage}
		journal[c.RequestID] = Receipt{c, h.Engine.Sec(), result}
		raw, err := json.Marshal(journal)
		if err != nil {
			return err
		}
		if r.Data == nil {
			r.Data = map[string]json.RawMessage{}
		}
		r.Data[journalKey] = raw
		return nil
	})
	if err == nil && h.Committed != nil {
		h.Committed(role.Account, c.Operation)
	}
	return result, err
}
