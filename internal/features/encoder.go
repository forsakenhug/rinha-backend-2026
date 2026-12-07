package features

import (
	"errors"
	"math"
	"slices"
	"time"
)

const (
	Amount = iota
	Installments
	AmountComparedToAverage
	UTCHour
	UTCWeekday
	MinutesSincePrevious
	KmSincePrevious
	KmFromHome
	RecentCount
	Online
	CardPresent
	UnknownMerchant
	CategoryRisk
	MerchantAverage
	Dimensions
)

type Vector [Dimensions]float64

type Purchase struct {
	Amount       float64   `json:"amount"`
	Installments int       `json:"installments"`
	Time         time.Time `json:"requested_at"`
}

type Customer struct {
	Average        float64  `json:"avg_amount"`
	Count          int      `json:"tx_count_24h"`
	KnownMerchants []string `json:"known_merchants"`
}

type Merchant struct {
	ID       string  `json:"id"`
	Category string  `json:"mcc"`
	Average  float64 `json:"avg_amount"`
}

type Terminal struct {
	Online      bool    `json:"is_online"`
	CardPresent bool    `json:"card_present"`
	KmFromHome  float64 `json:"km_from_home"`
}

type Previous struct {
	Time          time.Time `json:"timestamp"`
	KmFromCurrent float64   `json:"km_from_current"`
}

type Transaction struct {
	ID       string    `json:"id"`
	Purchase *Purchase `json:"transaction"`
	Customer *Customer `json:"customer"`
	Merchant *Merchant `json:"merchant"`
	Terminal *Terminal `json:"terminal"`
	Previous *Previous `json:"last_transaction"`
}

type Limits struct {
	Amount       float64 `json:"max_amount"`
	Installments float64 `json:"max_installments"`
	Ratio        float64 `json:"amount_vs_avg_ratio"`
	Minutes      float64 `json:"max_minutes"`
	Distance     float64 `json:"max_km"`
	Count        float64 `json:"max_tx_count_24h"`
	MerchantAvg  float64 `json:"max_merchant_avg_amount"`
}

type Encoder struct {
	limits Limits
	risk   map[string]float64
}

func NewEncoder(limits Limits, categoryRisk map[string]float64) (Encoder, error) {
	for _, maximum := range []float64{limits.Amount, limits.Installments, limits.Ratio, limits.Minutes, limits.Distance, limits.Count, limits.MerchantAvg} {
		if maximum <= 0 || math.IsNaN(maximum) || math.IsInf(maximum, 0) {
			return Encoder{}, errors.New("normalization limits must be finite and positive")
		}
	}
	e := Encoder{limits: limits, risk: make(map[string]float64, len(categoryRisk))}
	for category, risk := range categoryRisk {
		if risk < 0 || risk > 1 || math.IsNaN(risk) {
			return Encoder{}, errors.New("category risk must be in [0, 1]")
		}
		e.risk[category] = risk
	}
	return e, nil
}

func (e Encoder) Encode(t Transaction) (Vector, error) {
	if t.ID == "" || t.Purchase == nil || t.Customer == nil || t.Merchant == nil || t.Terminal == nil {
		return Vector{}, errors.New("incomplete transaction")
	}
	if t.Purchase.Time.IsZero() || (t.Previous != nil && t.Previous.Time.IsZero()) {
		return Vector{}, errors.New("transaction timestamps are required")
	}

	p, c, m, terminal := t.Purchase, t.Customer, t.Merchant, t.Terminal
	at := p.Time.UTC()
	avgRatio := 0.0
	if c.Average > 0 {
		avgRatio = p.Amount / c.Average / e.limits.Ratio
	} else if p.Amount > 0 {
		avgRatio = 1
	}
	risk, ok := e.risk[m.Category]
	if !ok {
		risk = 0.5
	}

	v := Vector{
		Amount:                  clamp(p.Amount / e.limits.Amount),
		Installments:            clamp(float64(p.Installments) / e.limits.Installments),
		AmountComparedToAverage: clamp(avgRatio),
		UTCHour:                 float64(at.Hour()) / 23,
		UTCWeekday:              float64((int(at.Weekday())+6)%7) / 6,
		MinutesSincePrevious:    -1,
		KmSincePrevious:         -1,
		KmFromHome:              clamp(terminal.KmFromHome / e.limits.Distance),
		RecentCount:             clamp(float64(c.Count) / e.limits.Count),
		Online:                  indicator(terminal.Online),
		CardPresent:             indicator(terminal.CardPresent),
		UnknownMerchant:         indicator(!slices.Contains(c.KnownMerchants, m.ID)),
		CategoryRisk:            risk,
		MerchantAverage:         clamp(m.Average / e.limits.MerchantAvg),
	}
	if last := t.Previous; last != nil {
		v[MinutesSincePrevious] = clamp(at.Sub(last.Time).Minutes() / e.limits.Minutes)
		v[KmSincePrevious] = clamp(last.KmFromCurrent / e.limits.Distance)
	}
	return v, nil
}

func clamp(x float64) float64 { return min(1, max(0, x)) }

func indicator(active bool) float64 {
	if active {
		return 1
	}
	return 0
}
