package search

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

type reference struct {
	Vector []float64 `json:"vector"`
	Label  string    `json:"label"`
}

func Load(path string) (*Index, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	source, err := gzip.NewReader(file)
	if err != nil {
		return nil, fmt.Errorf("open compressed references: %w", err)
	}
	defer source.Close()
	return decode(source)
}

func decode(source io.Reader) (*Index, error) {
	decoder := json.NewDecoder(source)
	start, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if start != json.Delim('[') {
		return nil, errors.New("references must be a JSON array")
	}
	index := &Index{}
	r := reference{Vector: make([]float64, 0, 14)}
	for decoder.More() {
		if len(index.rows) >= math.MaxUint32 {
			return nil, errors.New("too many references")
		}
		r.Vector, r.Label = r.Vector[:0], ""
		if err := decoder.Decode(&r); err != nil {
			return nil, fmt.Errorf("read reference %d: %w", len(index.rows), err)
		}
		if r.Label != "fraud" && r.Label != "legit" {
			return nil, fmt.Errorf("invalid label at reference %d", len(index.rows))
		}
		vector, err := pack(r.Vector)
		if err != nil {
			return nil, fmt.Errorf("reference %d: %w", len(index.rows), err)
		}
		index.rows = append(index.rows, record{vector: vector, fraud: r.Label == "fraud", id: uint32(len(index.rows))})
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("content after references array")
	}
	if index.Len() < Neighbors {
		return nil, fmt.Errorf("need at least %d references", Neighbors)
	}
	index.tree = make([]branch, 0, index.Len()/leafSize*4)
	index.build(0, index.Len())
	return index, nil
}
