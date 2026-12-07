package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/forsakenhug/rinha-backend-2026/internal/features"
	"github.com/forsakenhug/rinha-backend-2026/internal/search"
)

const sample = `{"id":"fixture","transaction":{"amount":80,"installments":1,"requested_at":"2026-04-01T10:00:00Z"},"customer":{"avg_amount":100,"tx_count_24h":4,"known_merchants":["A"]},"merchant":{"id":"A","mcc":"5411","avg_amount":120},"terminal":{"is_online":false,"card_present":true,"km_from_home":2},"last_transaction":null}`

type votes int

func (n votes) Nearest(_ features.Vector) (out [search.Neighbors]search.Neighbor) {
	for i := 0; i < int(n); i++ {
		out[i].Fraud = true
	}
	return out
}

func TestReadinessAndFraudThreshold(t *testing.T) {
	encoder, err := features.NewEncoder(features.Limits{Amount: 10000, Installments: 12, Ratio: 10, Minutes: 1440, Distance: 1000, Count: 20, MerchantAvg: 10000}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var s Server
	web := httptest.NewServer(s.Handler())
	defer web.Close()
	checkStatus(t, web, "GET", "/ready", "", 503)
	checkStatus(t, web, "POST", "/fraud-score", sample, 503)
	for n := 0; n <= search.Neighbors; n++ {
		s.SetModel(encoder, votes(n))
		checkStatus(t, web, "GET", "/ready", "", 200)
		got := getDecision(t, web, strings.NewReader(sample))
		if got != (decision{Approved: n < 3, Score: float64(n) / 5}) {
			t.Fatalf("votes=%d, got %+v", n, got)
		}
	}
	checkStatus(t, web, "POST", "/ready", "", 405)
	checkStatus(t, web, "GET", "/fraud-score", "", 405)
	checkStatus(t, web, "GET", "/ready/elsewhere", "", 404)
	checkStatus(t, web, "POST", "/fraud-score", "null", 400)
	checkStatus(t, web, "POST", "/fraud-score", "{", 400)
	checkStatus(t, web, "POST", "/fraud-score", sample+" {}", 400)
	checkStatus(t, web, "POST", "/fraud-score", sample+strings.Repeat(" ", maxRequestBytes), 413)
}

func TestHTTPWithOfficialExamples(t *testing.T) {
	dir := os.Getenv("RINHA_DATA_FIXTURE")
	if dir == "" {
		t.Skip("set RINHA_DATA_FIXTURE to the official resource directory")
	}
	encoder, index, err := LoadModel(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "example-payloads.json"))
	if err != nil {
		t.Fatal(err)
	}
	var requests []json.RawMessage
	if err := json.Unmarshal(data, &requests); err != nil {
		t.Fatal(err)
	}
	var s Server
	s.SetModel(encoder, index)
	web := httptest.NewServer(s.Handler())
	defer web.Close()
	checkStatus(t, web, "GET", "/ready", "", 200)
	approvals := 0
	for _, body := range requests {
		result := getDecision(t, web, bytes.NewReader(body))
		buckets := map[float64]bool{0: true, 0.2: true, 0.4: true, 0.6: true, 0.8: true, 1: true}
		if !buckets[result.Score] || result.Approved != (result.Score < 0.6) {
			t.Fatalf("unexpected classification: %+v", result)
		}
		if result.Approved {
			approvals++
		}
	}
	if approvals == 0 || approvals == len(requests) {
		t.Fatalf("expected approvals and declines, got %d approvals out of %d", approvals, len(requests))
	}
	t.Logf("%d official requests: %d approved, %d declined", len(requests), approvals, len(requests)-approvals)
}

func getDecision(t *testing.T, web *httptest.Server, body io.Reader) decision {
	t.Helper()
	res, err := web.Client().Post(web.URL+"/fraud-score", "application/json", body)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("unexpected response: %s %s", res.Status, res.Header.Get("Content-Type"))
	}
	var value decision
	if err := json.NewDecoder(res.Body).Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func checkStatus(t *testing.T, web *httptest.Server, method, path, body string, want int) {
	t.Helper()
	req, err := http.NewRequest(method, web.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res, err := web.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != want {
		t.Fatalf("%s %s: got %d, want %d", method, path, res.StatusCode, want)
	}
}
