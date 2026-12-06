package pgerr

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	UniqueViolation     = "23505"
	ForeignKeyViolation = "23503"
)

// Code returns the PostgreSQL SQLSTATE if err wraps a *pgconn.PgError.
func Code(err error) (string, bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, true
	}
	return "", false
}

func IsUniqueViolation(err error) bool {
	code, ok := Code(err)
	return ok && code == UniqueViolation
}

// ConstraintName returns the PostgreSQL constraint/index name if present.
func ConstraintName(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}

func IsForeignKeyViolation(err error) bool {
	code, ok := Code(err)
	return ok && code == ForeignKeyViolation
}
