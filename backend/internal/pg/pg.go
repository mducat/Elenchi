// Package pg holds small conversion helpers between Go values and pgx/sqlc types.
package pg

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Text returns a non-null text, or NULL when s is empty.
func Text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// TextPtr maps a nil pointer to NULL.
func TextPtr(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// StrPtr returns nil for NULL text.
func StrPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}

// UUID wraps a UUID as non-null.
func UUID(id uuid.UUID) uuid.NullUUID { return uuid.NullUUID{UUID: id, Valid: true} }

// UUIDPtr maps a nil pointer to NULL.
func UUIDPtr(id *uuid.UUID) uuid.NullUUID {
	if id == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

// UUIDOrNil returns nil for NULL.
func UUIDOrNil(id uuid.NullUUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	v := id.UUID
	return &v
}

// Time maps a nil pointer to NULL.
func Time(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// TimePtr returns nil for NULL timestamps.
func TimePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

// Float maps a nil pointer to NULL.
func Float(f *float64) pgtype.Float8 {
	if f == nil {
		return pgtype.Float8{}
	}
	return pgtype.Float8{Float64: *f, Valid: true}
}

// Int2 maps a nil pointer to NULL.
func Int2(i *int) pgtype.Int2 {
	if i == nil {
		return pgtype.Int2{}
	}
	return pgtype.Int2{Int16: int16(*i), Valid: true}
}

// Int4 wraps an int as non-null.
func Int4(i int) pgtype.Int4 { return pgtype.Int4{Int32: int32(i), Valid: true} }

// IntPtr gives the value of a column that may have none.
func IntPtr(i pgtype.Int4) *int {
	if !i.Valid {
		return nil
	}
	n := int(i.Int32)
	return &n
}
