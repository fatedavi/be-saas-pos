package util

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Sentinel errors. Usecases return these; handlers map them to transport codes.
var (
	ErrResourceNotFound     = errors.New("resource not found")
	ErrInvalidArgument      = errors.New("invalid argument")
	ErrHttpTimeout          = errors.New("request timeout")
	ErrDuplicateEntry       = errors.New("duplicate entry")
	ErrFeatureUnimplemented = errors.New("feature is incomplete")
	ErrTableNotFound        = errors.New("database table not found")

	// Auth.
	ErrUnauthenticated        = errors.New("unauthenticated")
	ErrInvalidCredentials     = errors.New("invalid credentials")
	ErrRefreshInvalid         = errors.New("refresh token invalid")
	ErrMerchantSuspended      = errors.New("merchant suspended")
	ErrAccountLocked          = errors.New("account temporarily locked")
	ErrForbidden              = errors.New("forbidden")
	ErrPasswordChangeRequired = errors.New("password change required")

	// Merchant / user.
	ErrSlugExists  = errors.New("slug already in use")
	ErrEmailExists = errors.New("email already registered")
)

// FieldError menjelaskan satu field yang gagal validasi.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError dikembalikan usecase/handler bila input tidak lolos validasi.
type ValidationError struct {
	Errors []FieldError
}

func (e *ValidationError) Error() string { return "validation failed" }

// LockedError membawa sisa waktu kunci akun; cocok dengan errors.Is(err, ErrAccountLocked).
type LockedError struct {
	RetryAfter time.Duration
}

func (e *LockedError) Error() string        { return ErrAccountLocked.Error() }
func (e *LockedError) Is(target error) bool { return target == ErrAccountLocked }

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
