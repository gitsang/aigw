package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type Settings struct {
	AutoModelMatch bool `json:"auto_model_match"`
}

func (s *Settings) UnmarshalJSON(data []byte) error {
	var doc struct {
		AutoModelMatch *bool `json:"auto_model_match"`
		LegacyRoute    *bool `json:"auto_route_match"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return err
	}
	s.AutoModelMatch = false
	if doc.AutoModelMatch != nil {
		s.AutoModelMatch = *doc.AutoModelMatch
	} else if doc.LegacyRoute != nil {
		s.AutoModelMatch = *doc.LegacyRoute
	}
	return nil
}

func DefaultSettings() Settings {
	return Settings{AutoModelMatch: false}
}

func (s *Store) GetSettings(ctx context.Context) (Settings, error) {
	out := DefaultSettings()
	var raw []byte
	var updatedAt time.Time
	err := s.pool.QueryRow(ctx, `
SELECT value, updated_at FROM settings WHERE key = 'gateway'`).Scan(&raw, &updatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, nil
		}
		return out, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			return DefaultSettings(), err
		}
	}
	return out, nil
}

func (s *Store) UpdateSettings(ctx context.Context, in Settings) (Settings, error) {
	raw, err := json.Marshal(in)
	if err != nil {
		return Settings{}, err
	}
	_, err = s.pool.Exec(ctx, `
INSERT INTO settings (key, value) VALUES ('gateway', $1)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, raw)
	if err != nil {
		return Settings{}, err
	}
	return s.GetSettings(ctx)
}

func (s *Store) AutoModelMatchEnabled(ctx context.Context) bool {
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return false
	}
	return settings.AutoModelMatch
}
