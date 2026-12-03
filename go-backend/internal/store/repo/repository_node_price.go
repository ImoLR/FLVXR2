package repo

import (
	"errors"

	"go-backend/internal/store/model"
)

// Plan 378: the machine's price and 「皇冠」 (public probe tags). Values are
// validated by the handler; this only writes them.

// NodePrice is what the 节点 edit dialog saves.
type NodePrice struct {
	Cents    int64  // 0 = not set
	Currency string // "CNY" / "USD", "" when Cents is 0
	Crown    bool
}

// NodePriceOf reads the stored price / crown of a node.
func NodePriceOf(n *model.Node) NodePrice {
	if n == nil {
		return NodePrice{}
	}
	return NodePrice{Cents: n.PriceCents, Currency: n.PriceCurrency, Crown: n.Crown}
}

// SetNodePrice writes the price, currency and crown of one node.
func (r *Repository) SetNodePrice(nodeID int64, p NodePrice) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
		"price_cents":    p.Cents,
		"price_currency": p.Currency,
		"crown":          p.Crown,
	}).Error
}
