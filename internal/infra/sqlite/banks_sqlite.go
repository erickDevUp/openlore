package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"openlore/internal/features/banks"
)

var _ banks.Repository = (*Store)(nil)

func (s *Store) EnsureBank(ctx context.Context, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("%w: name must be non-empty", banks.ErrInvalidName)
	}
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM banks WHERE name = ? ORDER BY created_at, id LIMIT 1`, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("sqlite: find bank by name: %w", err)
	}

	id = newID()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO banks (id, name, config_json, created_at) VALUES (?, ?, ?, ?)`,
		id, name, banks.DefaultConfigJSON(), formatTime(time.Now()),
	); err != nil {
		return "", fmt.Errorf("sqlite: insert bank: %w", err)
	}
	return id, nil
}

func (s *Store) GetBank(ctx context.Context, id string) (banks.Bank, error) {
	var bank banks.Bank
	var rawConfig, createdAt string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, config_json, created_at FROM banks WHERE id = ?`, id,
	).Scan(&bank.ID, &bank.Name, &rawConfig, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return banks.Bank{}, fmt.Errorf("%w: %q", banks.ErrNotFound, id)
	}
	if err != nil {
		return banks.Bank{}, fmt.Errorf("sqlite: get bank %q: %w", id, err)
	}
	cfg, err := banks.ParseConfig(rawConfig)
	if err != nil {
		return banks.Bank{}, fmt.Errorf("sqlite: bank %q: %w", id, err)
	}
	bank.Config = cfg
	bank.CreatedAt, err = parseTime(createdAt)
	if err != nil {
		return banks.Bank{}, fmt.Errorf("sqlite: bank %q created_at: %w", id, err)
	}
	return bank, nil
}
