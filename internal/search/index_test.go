package search

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/forsakenhug/rinha-backend-2026/internal/features"
)

func TestIndexMatchesExhaustiveSearch(t *testing.T) {
	rng := rand.New(rand.NewPCG(15, 21))
	original := make([]reference, 2048)
	for i := range original {
		v := make([]float64, features.Dimensions)
		for d := range v {
			v[d] = float64(rng.IntN(101)) / 100
		}
		if i%3 == 0 {
			v[features.MinutesSincePrevious], v[features.KmSincePrevious] = -1, -1
		}
		if i < 40 {
			clear(v)
		}
		original[i] = reference{Vector: v, Label: "legit"}
		if i%2 == 0 {
			original[i].Label = "fraud"
		}
	}
	payload, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	index, err := decode(bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}

	queries := []features.Vector{{}, {features.Amount: 0.01234567}}
	for i := 0; i < 100; i++ {
		var q features.Vector
		for d := range q {
			q[d] = rng.Float64()
		}
		if i%3 == 0 {
			q[features.MinutesSincePrevious], q[features.KmSincePrevious] = -1, -1
		}
		queries = append(queries, q)
	}
	for i, q := range queries {
		want := make([]Neighbor, len(original))
		for j, r := range original {
			var total float64
			for k, a := range r.Vector {
				delta := q[k] - a
				total += delta * delta
			}
			want[j] = Neighbor{Row: uint32(j), Fraud: r.Label == "fraud", SquaredDistance: total}
		}
		slices.SortStableFunc(want, func(a, b Neighbor) int {
			if a.SquaredDistance < b.SquaredDistance {
				return -1
			}
			if a.SquaredDistance > b.SquaredDistance {
				return 1
			}
			return 0
		})
		got := index.Nearest(q)
		for j, n := range got {
			if n.Row != want[j].Row || n.Fraud != want[j].Fraud || math.Abs(n.SquaredDistance-want[j].SquaredDistance) > 1e-12 {
				t.Fatalf("query %d, neighbor %d: got %+v, wanted %+v", i, j, n, want[j])
			}
		}
	}
}

func TestDecodeRejectsInvalidReferences(t *testing.T) {
	valid := `{"vector":[0,0,0,0,0,-1,-1,0,0,0,0,0,0,0],"label":"legit"}`
	for _, input := range []string{
		"{}", "[]", "[", "[" + valid + "]",
		"[" + strings.Replace(valid, "legit", "safe", 1) + "]",
		"[" + strings.Replace(valid, "0,0,", "", 1) + "]",
		"[" + strings.Replace(valid, "0,0,", "0.00001,0,", 1) + "]",
		"[" + strings.Replace(valid, "0,0,", "2,0,", 1) + "]",
		"[" + valid + "] {}",
	} {
		if _, err := decode(strings.NewReader(input)); err == nil {
			t.Errorf("unexpectedly accepted %q", input)
		}
	}
}

func TestOfficialReferenceIndex(t *testing.T) {
	path := os.Getenv("RINHA_REFERENCE_FIXTURE")
	if path == "" {
		t.Skip("set RINHA_REFERENCE_FIXTURE to the official references.json.gz")
	}
	index, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("official reference rows: %d", index.Len())
	for i := 0; i < 12; i++ {
		t.Run(fmt.Sprintf("probe-%d", i), func(t *testing.T) {
			row := index.rows[i*(index.Len()/12)]
			var q features.Vector
			for j, value := range row.vector {
				q[j] = float64(value) / scale
			}
			q[features.Amount] = min(1, q[features.Amount]+0.000037)
			got := index.Nearest(q)

			previous := Neighbor{SquaredDistance: -1}
			for k, winner := range got {
				want := Neighbor{Row: math.MaxUint32, SquaredDistance: math.Inf(1)}
				for _, point := range index.rows {
					var distance float64
					for j, v := range point.vector {
						delta := q[j] - float64(v)/scale
						distance += delta * delta
					}
					if distance < previous.SquaredDistance || (distance == previous.SquaredDistance && point.id <= previous.Row) {
						continue
					}
					if distance < want.SquaredDistance || (distance == want.SquaredDistance && point.id < want.Row) {
						want = Neighbor{Row: point.id, Fraud: point.fraud, SquaredDistance: distance}
					}
				}
				if winner != want {
					t.Fatalf("neighbor %d: got %+v, wanted %+v", k, winner, want)
				}
				previous = want
			}
		})
	}
}
