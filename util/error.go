package util

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Sentinel errors. Usecases return these; handlers map them to transport codes.
var (
	ErrResourceNotFound     = errors.New("resource not found")
	ErrInvalidArgument      = errors.New("invalid argument")
	ErrHttpTimeout          = errors.New("request timeout")
	ErrDuplicateEntry       = errors.New("duplicate entry")
	ErrFeatureUnimplemented = errors.New("feature is incomplete")
	ErrTableNotFound        = errors.New("database table not found")
)

// HandleError converts raw database errors into sentinel errors.
func HandleError(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, sql.ErrNoRows) {
		return ErrResourceNotFound
	}

	errStr := err.Error()
	if strings.Contains(errStr, "relation") && strings.Contains(errStr, "does not exist") {
		return fmt.Errorf("%w: %v", ErrTableNotFound, err)
	}
	if strings.Contains(errStr, "duplicate key value violates unique constraint") {
		return ErrDuplicateEntry
	}

	return err
}
