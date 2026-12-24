package utils

import (
	"errors"
	"strings"
	"time"
)

var ErrInvalidDateFormat = errors.New("invalid date format")

func ParseDateFilter(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)

	if value == "" {
		return nil, nil
	}

	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, ErrInvalidDateFormat
	}

	utc := parsed.UTC()

	return &utc, nil
}
