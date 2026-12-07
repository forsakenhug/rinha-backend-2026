package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/forsakenhug/rinha-backend-2026/internal/features"
	"github.com/forsakenhug/rinha-backend-2026/internal/search"
)

func LoadModel(dir string) (features.Encoder, *search.Index, error) {
	var limits features.Limits
	if err := readJSON(dir, "normalization.json", &limits); err != nil {
		return features.Encoder{}, nil, err
	}
	var risk map[string]float64
	if err := readJSON(dir, "mcc_risk.json", &risk); err != nil {
		return features.Encoder{}, nil, err
	}
	encoder, err := features.NewEncoder(limits, risk)
	if err != nil {
		return features.Encoder{}, nil, err
	}
	index, err := search.Load(filepath.Join(dir, "references.json.gz"))
	return encoder, index, err
}

func readJSON(dir, name string, dst any) error {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err == nil {
		err = json.Unmarshal(data, dst)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
