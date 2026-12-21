package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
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
	if err := withImmediateTx(ctx, s.db, func(conn *sql.Conn) error {
		id = newID()
		if _, err := conn.ExecContext(ctx,
			`INSERT INTO banks (id, name, config_json, created_at) VALUES (?, ?, ?, ?)
			 ON CONFLICT(name) DO NOTHING`,
			id, name, banks.DefaultConfigJSON(), formatTime(time.Now()),
		); err != nil {
			return fmt.Errorf("sqlite: insert bank: %w", err)
		}
		var rawConfig string
		if err := conn.QueryRowContext(ctx,
			`SELECT id, config_json FROM banks WHERE name = ?`, name,
		).Scan(&id, &rawConfig); err != nil {
			return fmt.Errorf("sqlite: find bank by name: %w", err)
		}
		if _, err := banks.ParseConfig(rawConfig); err != nil {
			return fmt.Errorf("sqlite: bank %q: %w", name, err)
		}
		return nil
	}); err != nil {
		return "", err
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

func (s *Store) UpdateBankConfig(ctx context.Context, bankID string, cfg banks.Config) error {
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return err
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("sqlite: encode bank %q config: %w", bankID, err)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE banks SET config_json = ? WHERE id = ?`, string(data), bankID)
	if err != nil {
		return fmt.Errorf("sqlite: update bank %q config: %w", bankID, err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return fmt.Errorf("%w: %q", banks.ErrNotFound, bankID)
	}
	return nil
}

func (s *Store) SetEmbeddingConfig(ctx context.Context, bankID, model string, dim int) error {
	clear := strings.TrimSpace(model) == "" && dim == 0
	if !clear && (strings.TrimSpace(model) == "" || dim <= 0) {
		return fmt.Errorf("%w: embedding requires non-empty model and positive dim", banks.ErrInvalidConfig)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin set embedding config: %w", err)
	}
	defer rollbackTx(tx)

	cfg, err := getBankConfig(ctx, tx, bankID)
	if err != nil {
		return err
	}
	if clear {
		cfg.Embedding = nil
	} else {
		cfg.Embedding = &banks.EmbeddingConfig{Model: model, Dim: dim}
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("sqlite: encode bank %q config: %w", bankID, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE banks SET config_json = ? WHERE id = ?`, string(data), bankID); err != nil {
		return fmt.Errorf("sqlite: update bank %q embedding config: %w", bankID, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit bank %q embedding config: %w", bankID, err)
	}
	return nil
}
