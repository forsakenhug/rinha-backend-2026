package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync/atomic"

	"github.com/forsakenhug/rinha-backend-2026/internal/features"
	"github.com/forsakenhug/rinha-backend-2026/internal/search"
)

const maxRequestBytes = 32 << 10

type Index interface {
	Nearest(features.Vector) [search.Neighbors]search.Neighbor
}

type model struct {
	encoder features.Encoder
	index   Index
}

type Server struct {
	model atomic.Pointer[model]
}

type decision struct {
	Approved bool    `json:"approved"`
	Score    float64 `json:"fraud_score"`
}

func (s *Server) SetModel(encoder features.Encoder, index Index) {
	s.model.Store(&model{encoder: encoder, index: index})
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ready", s.ready)
	mux.HandleFunc("POST /fraud-score", s.score)
	return mux
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	if s.model.Load() == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) score(w http.ResponseWriter, r *http.Request) {
	m := s.model.Load()
	if m == nil {
		http.Error(w, "model not ready", http.StatusServiceUnavailable)
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	var transaction features.Transaction
	err := decoder.Decode(&transaction)
	if err == nil {
		var extra json.RawMessage
		err = decoder.Decode(&extra)
		if errors.Is(err, io.EOF) {
			err = nil
		} else if err == nil {
			err = errors.New("multiple JSON values")
		}
	}
	if err != nil {
		var max *http.MaxBytesError
		if errors.As(err, &max) {
			http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid transaction JSON", http.StatusBadRequest)
		return
	}
	vector, err := m.encoder.Encode(transaction)
	if err != nil {
		http.Error(w, "invalid transaction fields", http.StatusBadRequest)
		return
	}
	neighbors := m.index.Nearest(vector)
	fraud := 0
	for _, neighbor := range neighbors {
		if neighbor.Fraud {
			fraud++
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(decision{Approved: fraud < 3, Score: float64(fraud) / search.Neighbors})
}
