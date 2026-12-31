package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	MinZoom = 70
	MaxZoom = 200
)

type DisplayZoom struct {
	ZoomPercent   int     `json:"zoomPercent"`
	PointsPerInch float64 `json:"pointsPerInch,omitempty"`
	DPI           float64 `json:"dpi,omitempty"`
	LastUsed      int64   `json:"lastUsed"`
}

type ZoomHistory map[string]DisplayZoom

func zoomPath() (string, error) {
	p, err := configPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "zoom.json"), nil
}

func LoadZoom() (ZoomHistory, error) {
	history := make(ZoomHistory)
	path, err := zoomPath()
	if err != nil {
		return history, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return history, nil
	}
	if err != nil {
		return history, err
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(data, &entries); err != nil {
		return history, fmt.Errorf("%s: %w", path, err)
	}
	if entries == nil {
		return history, fmt.Errorf("%s: expected a JSON object", path)
	}
	for id, raw := range entries {
		var entry DisplayZoom
		if err := json.Unmarshal(raw, &entry); err != nil {
			var typeErr *json.UnmarshalTypeError
			if !errors.As(err, &typeErr) {
				continue
			}
		}
		if id == "" || entry.ZoomPercent < MinZoom || entry.ZoomPercent > MaxZoom {
			continue
		}
		entry.PointsPerInch = max(0, entry.PointsPerInch)
		entry.DPI = max(0, entry.DPI)
		entry.LastUsed = max(0, entry.LastUsed)
		history[id] = entry
	}
	return history, nil
}

func SaveZoom(history ZoomHistory) error {
	path, err := zoomPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(history, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}
