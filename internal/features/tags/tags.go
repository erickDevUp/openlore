package tags

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrInvalidRecordType = errors.New("invalid record type")
	ErrInvalidTag        = errors.New("invalid tag")
	ErrRecordNotFound    = errors.New("tag target record not found")
)

type RecordType string

const (
	Event    RecordType = "event"
	Memory   RecordType = "memory"
	Document RecordType = "document"
)

func (r RecordType) Valid() bool {
	return r == Event || r == Memory || r == Document
}

func ValidateRecordType(r RecordType) error {
	if !r.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidRecordType, r)
	}
	return nil
}

func ValidateKeyValue(key, value string) error {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(value) == "" {
		return fmt.Errorf("%w: key and value must be non-empty", ErrInvalidTag)
	}
	return nil
}

type Tag struct {
	BankID     string     `json:"bank_id"`
	RecordType RecordType `json:"record_type"`
	RecordID   string     `json:"record_id"`
	Key        string     `json:"key"`
	Value      string     `json:"value"`
}

type Repository interface {
	SetTag(ctx context.Context, bankID string, recordType RecordType, recordID, key, value string) error
	SetTags(ctx context.Context, bankID string, recordType RecordType, recordID string, values map[string]string) error
	GetTags(ctx context.Context, bankID string, recordType RecordType, recordID string) (map[string]string, error)
	DeleteTag(ctx context.Context, bankID string, recordType RecordType, recordID, key string) error
	DeleteTags(ctx context.Context, bankID string, recordType RecordType, recordID string) error
}
