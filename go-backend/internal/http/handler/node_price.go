package handler

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"go-backend/internal/store/repo"
)

// Plan 378: 节点 edit dialog 「价格 / 币种 / 皇冠」 (public probe tags).

const (
	nodePriceCurrencyCNY = "CNY"
	nodePriceCurrencyUSD = "USD"
	// 1,000,000.00 in cents: far above any VPS price, keeps the value small.
	nodePriceMaxCents = 100_000_000
)

// nodePriceCents reads a price in cents: a whole number (JSON number or
// digit string), 0 … nodePriceMaxCents.
func nodePriceCents(v interface{}) (int64, error) {
	bad := errors.New("价格格式不正确（最多两位小数，0 – 1000000）")
	var cents int64
	switch t := v.(type) {
	case nil:
		return 0, nil
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) || t != math.Trunc(t) {
			return 0, bad
		}
		if t < 0 || t > nodePriceMaxCents {
			return 0, bad
		}
		cents = int64(t)
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return 0, nil
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, bad
		}
		cents = n
	default:
		return 0, bad
	}
	if cents < 0 || cents > nodePriceMaxCents {
		return 0, bad
	}
	return cents, nil
}

// normalizeNodePriceCurrency: CNY / USD; empty = CNY when a price is set.
func normalizeNodePriceCurrency(raw string, cents int64) (string, error) {
	if cents == 0 {
		return "", nil
	}
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", nodePriceCurrencyCNY:
		return nodePriceCurrencyCNY, nil
	case nodePriceCurrencyUSD:
		return nodePriceCurrencyUSD, nil
	}
	return "", errors.New("币种只能是 CNY 或 USD")
}

// nodePriceFromRequest: `priceCents`, `priceCurrency`, `crown`. Absent keys
// keep the stored value (an older open dialog never clears them); set is
// true when the result differs from cur.
func nodePriceFromRequest(req map[string]interface{}, cur repo.NodePrice) (repo.NodePrice, bool, error) {
	out := cur
	_, hasCents := req["priceCents"]
	rawCur, hasCur := req["priceCurrency"]
	if hasCents {
		cents, err := nodePriceCents(req["priceCents"])
		if err != nil {
			return cur, false, err
		}
		out.Cents = cents
	}
	if hasCents || hasCur {
		raw := out.Currency
		if hasCur {
			raw = asString(rawCur)
		}
		c, err := normalizeNodePriceCurrency(raw, out.Cents)
		if err != nil {
			return cur, false, err
		}
		out.Currency = c
	}
	if v, ok := req["crown"]; ok {
		out.Crown = asBool(v, false)
	}
	return out, out != cur, nil
}
