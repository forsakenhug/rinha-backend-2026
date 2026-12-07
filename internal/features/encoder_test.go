package features

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

const purchase = `{"id":"sample","transaction":{"amount":50,"installments":2,"requested_at":"2026-03-15T21:30:00-03:00"},"customer":{"avg_amount":100,"tx_count_24h":3,"known_merchants":["store-1"]},"merchant":{"id":"store-1","mcc":"5411","avg_amount":300},"terminal":{"is_online":true,"card_present":false,"km_from_home":20},"last_transaction":null}`

func example(t *testing.T) (Encoder, Transaction) {
	t.Helper()
	e, err := NewEncoder(Limits{Amount: 10000, Installments: 12, Ratio: 10, Minutes: 1440, Distance: 1000, Count: 20, MerchantAvg: 10000}, map[string]float64{"5411": 0.15})
	if err != nil {
		t.Fatal(err)
	}
	var tx Transaction
	if err = json.Unmarshal([]byte(purchase), &tx); err != nil {
		t.Fatal(err)
	}
	return e, tx
}

func TestEncodeAllDimensions(t *testing.T) {
	e, tx := example(t)
	got, err := e.Encode(tx)
	if err != nil {
		t.Fatal(err)
	}
	want := Vector{.005, 2.0 / 12, .05, 0, 0, -1, -1, .02, .15, 1, 0, 0, .15, .03}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-12 {
			t.Errorf("feature %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestHistoryAndClamping(t *testing.T) {
	e, tx := example(t)
	tx.Previous = &Previous{Time: tx.Purchase.Time.Add(-12 * time.Hour), KmFromCurrent: 1100}
	tx.Merchant.Category = "0000"
	tx.Merchant.ID = "store-2"
	tx.Customer.Average = 0
	tx.Terminal.KmFromHome = -5
	v, err := e.Encode(tx)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range map[int]float64{MinutesSincePrevious: .5, KmSincePrevious: 1, CategoryRisk: .5, UnknownMerchant: 1, AmountComparedToAverage: 1, KmFromHome: 0} {
		if v[i] != want {
			t.Errorf("feature %d: got %v, want %v", i, v[i], want)
		}
	}
}

func TestRejectIncompleteInput(t *testing.T) {
	e, _ := example(t)
	if _, err := e.Encode(Transaction{ID: "empty"}); err == nil {
		t.Fatal("accepted missing sections")
	}
	if _, err := NewEncoder(Limits{}, nil); err == nil {
		t.Fatal("accepted zero limits")
	}
}
