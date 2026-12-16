package util

import (
	"os"
	"strconv"
	"time"
)

// GetEnv reads env and parses it into the type of alt.
// It returns alt when env is empty or cannot be parsed.
func GetEnv[T any](env string, alt T) T {
	value := os.Getenv(env)
	if value == "" {
		return alt
	}

	var result any
	switch any(alt).(type) {
	case string:
		result = value
	case int:
		if v, err := strconv.Atoi(value); err == nil {
			result = v
		}
	case int32:
		if v, err := strconv.ParseInt(value, 10, 32); err == nil {
			result = int32(v)
		}
	case int64:
		if v, err := strconv.ParseInt(value, 10, 64); err == nil {
			result = v
		}
	case float64:
		if v, err := strconv.ParseFloat(value, 64); err == nil {
			result = v
		}
	case bool:
		if v, err := strconv.ParseBool(value); err == nil {
			result = v
		}
	case time.Duration:
		if v, err := time.ParseDuration(value); err == nil {
			result = v
		}
	}

	if result == nil {
		return alt
	}
	return result.(T)
}
