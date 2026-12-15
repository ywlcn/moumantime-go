package gameplay

import (
	"errors"
	"shiguang/pkg/storage"
)

const InventMarketKey = "invent:market"
const InventTradeRecordsKey = "invent:tradeRecords"
const InventFavoritesKey = "invent:favorites"

var ErrInventTradeParticipants = errors.New("invention listing participants changed")

type InventListing struct {
	InventID       int64        `json:"inventId" msgpack:"inventId"`
	Invent         InventPublic `json:"invent" msgpack:"invent"`
	SellerID       int64        `json:"sellerId" msgpack:"sellerId"`
	Price          int64        `json:"price" msgpack:"price"`
	DisplayEndTime int64        `json:"displayEndTime" msgpack:"displayEndTime"`
	SaleEndTime    int64        `json:"saleEndTime" msgpack:"saleEndTime"`
	Favorite       bool         `json:"favorite" msgpack:"favorite"`
	CollectNum     int64        `json:"collectNum" msgpack:"collectNum"`
	Anonymous      bool         `json:"anonymous" msgpack:"anonymous"`
}
type InventMarketListing struct {
	Listing       InventListing `json:"listing"`
	SellerAccount string        `json:"sellerAccount"`
	Server        int64         `json:"server"`
	Version       int64         `json:"version"`
}
type InventTradeReceipt struct {
	Buyer   string        `json:"buyer"`
	Listing InventListing `json:"listing"`
	Version int64         `json:"version"`
}
type InventMarket struct {
	Sequence int64                         `json:"sequence"`
	Listings map[int64]InventMarketListing `json:"listings"`
	Sold     map[int64]InventTradeReceipt  `json:"sold"`
}
type InventTradeRecord struct {
	Invent    InventPublic `json:"invent" msgpack:"invent"`
	Price     int64        `json:"price" msgpack:"price"`
	TradeTime int64        `json:"tradeTime" msgpack:"tradeTime"`
	PartnerID int64        `json:"partnerId" msgpack:"partnerId"`
	IsBuy     bool         `json:"isBuy" msgpack:"isBuy"`
}
type InventTradeRequest struct {
	InventID, Price, Duration, TypeID, SlotID, SellerID, Page, SortType int64
	Password                                                            string
	Anonymous, Favorite, SortAsc, IsBuy                                 bool
	Tids, Effects, PropEffects, FixProps, Qualities                     []int64
}

func inventMarket(r *storage.Role) (*InventMarket, error) {
	w, err := readPrivate[*InventMarket](r, InventMarketKey)
	if err != nil {
		return nil, err
	}
	if w == nil {
		w = &InventMarket{}
	}
	if w.Listings == nil {
		w.Listings = map[int64]InventMarketListing{}
	}
	if w.Sold == nil {
		w.Sold = map[int64]InventTradeReceipt{}
	}
	return w, nil
}
func InventTradeSeller(world *storage.Role, id int64) (string, error) {
	w, er := inventMarket(world)
	if er != nil {
		return "", er
	}
	return w.Listings[id].SellerAccount, nil
}
func (e *Engine) inventListingView(w *InventMarket, actor *storage.Role, id int64) (InventListing, error) {
	v, ok := w.Listings[id]
	if !ok || v.Server != Get(actor, 1061) {
		return InventListing{}, Deny("invention listing unavailable")
	}
	out := v.Listing
	if out.Anonymous && v.SellerAccount != actor.Account {
		out.SellerID = 0
	}
	fav, er := readPrivate[map[int64]bool](actor, InventFavoritesKey)
	if er != nil {
		return out, er
	}
	out.Favorite = fav[id]
	return out, nil
}
func (e *Engine) inventTradePrice(tid, price int64) error {
	quality := e.Config.Get("Invent", tid).N("quality")
	cfg := e.Config.Get("InventTradeQuality", quality)
	if cfg == nil || price < cfg.N("price_min") || price > cfg.N("price_max") {
		return Deny("invention trade price outside configured range")
	}
	return nil
}
func inventTradeRecord(r *storage.Role, v InventTradeRecord) error {
	list, er := readPrivate[[]InventTradeRecord](r, InventTradeRecordsKey)
	if er != nil {
		return er
	}
	list = append([]InventTradeRecord{v}, list...)
	if len(list) > 200 {
		list = list[:200]
	}
	return writePrivate(r, InventTradeRecordsKey, list)
}

// All supplied roles and the shared listing ledger must be locked by one
// TransactionMany. No asset or instance is sent before that commit succeeds.
func (e *Engine) InventTrade(world, actor *storage.Role, roles map[string]*storage.Role, op string, q InventTradeRequest) (any, error) {
	if err := e.inventAvailable(actor); err != nil {
		return nil, err
	}
	w, err := inventMarket(world)
	if err != nil {
		return nil, err
	}
	for id, listing := range w.Listings {
		if listing.Listing.SaleEndTime < e.Sec() {
			delete(w.Listings, id)
		}
	}
	own, err := readPrivate[map[int64]InventPublic](actor, InventRecordsKey)
	if err != nil {
		return nil, err
	}
	if own == nil {
		own = map[int64]InventPublic{}
	}
	switch op {
	case "getTradeList", "getMyTradeList":
		return e.inventTradeList(w, actor, op, q)
	case "getTradeRecord":
		rows, er := readPrivate[[]InventTradeRecord](actor, InventTradeRecordsKey)
		if er != nil {
			return nil, er
		}
		out := []InventTradeRecord{}
		for _, r := range rows {
			if r.IsBuy == q.IsBuy {
				out = append(out, r)
			}
		}
		return map[string]any{"list": out}, nil
	case "toggleFavorite":
		listing, ok := w.Listings[q.InventID]
		if !ok || listing.Server != Get(actor, 1061) || listing.Listing.SaleEndTime < e.Sec() {
			return nil, Deny("invention listing unavailable")
		}
		fav, er := readPrivate[map[int64]bool](actor, InventFavoritesKey)
		if er != nil {
			return nil, er
		}
		if fav == nil {
			fav = map[int64]bool{}
		}
		if fav[q.InventID] != q.Favorite {
			if q.Favorite {
				listing.Listing.CollectNum++
				fav[q.InventID] = true
			} else {
				listing.Listing.CollectNum = max(int64(0), listing.Listing.CollectNum-1)
				delete(fav, q.InventID)
			}
			w.Listings[q.InventID] = listing
		}
		if er = writePrivate(actor, InventFavoritesKey, fav); er != nil {
			return nil, er
		}
	case "putOnSale":
		if err = e.InventAuthorize(actor, q.Password); err != nil {
			return nil, err
		}
		v, ok := own[q.InventID]
		if prior, exists := w.Listings[q.InventID]; exists && prior.Listing.SaleEndTime >= e.Sec() {
			if prior.SellerAccount == actor.Account && v.State == 3 && prior.Listing.Price == q.Price && prior.Listing.Anonymous == q.Anonymous {
				return map[string]any{}, nil
			}
			return nil, Deny("invention already listed")
		}
		if !ok || v.State != 1 || v.Locked || !v.Tradeable || v.TradeCooldownEnd > e.Sec() {
			return nil, Deny("owned invention cannot be sold")
		}
		if err = e.inventTradePrice(v.Tid, q.Price); err != nil {
			return nil, err
		}
		if !inventContains(e.Config.Constants.A("INVENT_TRADE_DURATIONS"), q.Duration) || q.Duration <= 0 || Get(actor, 5333) >= e.Config.Constants.N("INVENT_WEEKLY_LIST_LIMIT") {
			return nil, Deny("invention listing duration or weekly limit")
		}
		if len(w.Listings) >= 10000 || w.Sequence >= 9007199254740991 {
			return nil, Deny("invention market capacity reached")
		}
		w.Sequence++
		v.State = 3
		v.ListingSaleEndTime = e.Sec() + q.Duration
		own[v.ID] = v
		display := e.Config.Get("InventTradeQuality", e.Config.Get("Invent", v.Tid).N("quality")).N("show_period_hour") * 3600
		w.Listings[v.ID] = InventMarketListing{Listing: InventListing{InventID: v.ID, Invent: v, SellerID: actor.ID, Price: q.Price, DisplayEndTime: e.Sec() + display, SaleEndTime: v.ListingSaleEndTime, Anonymous: q.Anonymous}, SellerAccount: actor.Account, Server: Get(actor, 1061), Version: w.Sequence}
		actor.Set(5333, Get(actor, 5333)+1)
		if err = writePrivate(actor, InventRecordsKey, own); err != nil {
			return nil, err
		}
	case "updateListingPrice", "delist":
		if err = e.InventAuthorize(actor, q.Password); err != nil {
			return nil, err
		}
		listing, ok := w.Listings[q.InventID]
		v, owned := own[q.InventID]
		if op == "delist" && !ok && owned && v.State == 1 {
			return map[string]any{}, nil
		}
		if !ok || !owned || listing.SellerAccount != actor.Account || listing.Listing.SellerID != actor.ID || v.State != 3 {
			return nil, Deny("owned invention listing unavailable")
		}
		if op == "delist" {
			v.State = 1
			v.ListingSaleEndTime = 0
			own[v.ID] = v
			delete(w.Listings, v.ID)
			if err = writePrivate(actor, InventRecordsKey, own); err != nil {
				return nil, err
			}
		} else {
			if listing.Listing.SaleEndTime < e.Sec() {
				return nil, Deny("invention listing expired")
			}
			if err = e.inventTradePrice(v.Tid, q.Price); err != nil {
				return nil, err
			}
			listing.Listing.Price = q.Price
			listing.Listing.Anonymous = q.Anonymous
			w.Listings[v.ID] = listing
		}
	case "buy":
		if err = e.InventAuthorize(actor, q.Password); err != nil {
			return nil, err
		}
		listing, ok := w.Listings[q.InventID]
		if !ok {
			if receipt, found := w.Sold[q.InventID]; found && receipt.Buyer == actor.Account {
				if v, exists := own[q.InventID]; exists && v.State != 3 {
					out := receipt.Listing
					out.Invent = v
					return out, nil
				}
			}
			return nil, Deny("invention listing already sold or removed")
		}
		seller := roles[listing.SellerAccount]
		if seller == nil {
			return nil, ErrInventTradeParticipants
		}
		if seller.ID != listing.Listing.SellerID || Get(seller, 1061) != listing.Server || listing.Server != Get(actor, 1061) || seller.ID == actor.ID || listing.Listing.SaleEndTime < e.Sec() || listing.Listing.DisplayEndTime > e.Sec() {
			return nil, Deny("invention listing cannot be purchased")
		}
		current, er := e.inventListingView(w, actor, q.InventID)
		if er != nil {
			return nil, er
		}
		if current.Price != q.Price {
			return current, nil
		}
		theirs, er := readPrivate[map[int64]InventPublic](seller, InventRecordsKey)
		if er != nil {
			return nil, er
		}
		v, exists := theirs[q.InventID]
		if !exists || v.State != 3 || v.ID != q.InventID || !v.Tradeable || v.ListingSaleEndTime != listing.Listing.SaleEndTime || len(own) >= int(Get(actor, 6333)) {
			return nil, Deny("invention transfer ownership or warehouse limit")
		}
		if _, collision := own[v.ID]; collision {
			return nil, Deny("invention transfer instance collision")
		}
		if err = e.inventTradePrice(v.Tid, current.Price); err != nil {
			return nil, err
		}
		rate := e.Config.Constants.N("INVENT_TRADE_FEE_RATE")
		currency := e.Config.Constants.N("INVENT_TRADE_ITEM")
		if rate < 0 || rate > 1000 || currency <= 0 {
			return nil, Deny("invalid invention trade fee")
		}
		net := current.Price - current.Price*rate/1000
		if Get(seller, Key(13005, currency)) < 0 || Get(seller, Key(13005, currency)) > 9007199254740991-net || Get(actor, Key(13005, currency)) > 9007199254740991 {
			return nil, Deny("seller trade balance overflow")
		}
		if err = Spend(actor, currency, current.Price); err != nil {
			return nil, err
		}
		if err = e.Grant(seller, NewAward(), currency, net); err != nil {
			return nil, err
		}
		delete(theirs, v.ID)
		v.State = 1
		v.TypeTid = 0
		v.SlotTid = 0
		v.Locked = false
		v.ListingSaleEndTime = 0
		v.TradeCooldownEnd = e.Sec() + e.Config.Constants.N("INVENT_TRADE_COOLDOWN_DAY")
		own[v.ID] = v
		if err = writePrivate(actor, InventRecordsKey, own); err != nil {
			return nil, err
		}
		if err = writePrivate(seller, InventRecordsKey, theirs); err != nil {
			return nil, err
		}
		current.Invent = v
		current.Favorite = false
		w.Sold[v.ID] = InventTradeReceipt{Buyer: actor.Account, Listing: current, Version: listing.Version}
		// Receipts are replay protection, not the role's retained trade history.
		// Bound the shared snapshot while preserving the most recent commits.
		if len(w.Sold) > 2000 {
			oldID := int64(0)
			oldVersion := int64(9007199254740991)
			for id, receipt := range w.Sold {
				if receipt.Version < oldVersion {
					oldID = id
					oldVersion = receipt.Version
				}
			}
			delete(w.Sold, oldID)
		}
		delete(w.Listings, v.ID)
		if err = inventTradeRecord(actor, InventTradeRecord{Invent: v, Price: current.Price, TradeTime: e.Sec(), PartnerID: current.SellerID, IsBuy: true}); err != nil {
			return nil, err
		}
		if err = inventTradeRecord(seller, InventTradeRecord{Invent: v, Price: net, TradeTime: e.Sec(), PartnerID: actor.ID, IsBuy: false}); err != nil {
			return nil, err
		}
		seller.Set(13333, e.Sec()*1000)
		if err = e.recordInventAchievement(actor, v); err != nil {
			return nil, err
		}
		if err = writePrivate(world, InventMarketKey, w); err != nil {
			return nil, err
		}
		return current, nil
	default:
		return nil, Deny("unknown invention trade operation")
	}
	if err = writePrivate(world, InventMarketKey, w); err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (e *Engine) recordInventAchievement(r *storage.Role, v InventPublic) error {
	best, err := readPrivate[map[int64]InventPublic](r, InventBestKey)
	if err != nil {
		return err
	}
	if best == nil {
		best = map[int64]InventPublic{}
	}
	if old, ok := best[v.Tid]; !ok || old.Score < v.Score {
		best[v.Tid] = v
	}
	r.Set(Key(11333, v.Tid), max(Get(r, Key(11333, v.Tid)), v.Score))
	if Get(r, Key(9333, v.Tid)) == 0 {
		r.Set(Key(10333, v.Tid), true)
	}
	return writePrivate(r, InventBestKey, best)
}
