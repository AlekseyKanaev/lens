// Package fixtures contains the models used to test projection resolution.
package fixtures

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// maskAccount accepts an AC- prefix followed by decimal digits.
// This application allows at most four trailing digits to be visible.
func maskAccount(value string, last int) (string, error) {
	digits, ok := strings.CutPrefix(value, "AC-")
	if !ok || last < 1 || last > 4 || len(digits) <= last ||
		strings.Trim(digits, "0123456789") != "" {
		return "", errors.New("invalid account or suffix length")
	}
	return "AC-***" + digits[len(digits)-last:], nil
}

// formatSize renders a byte count with the requested unit and precision.
func formatSize(bytes int64, unit string, precision int) (string, error) {
	if bytes < 0 || precision < 0 || precision > 3 {
		return "", errors.New("invalid size or precision")
	}
	var divisor float64
	switch unit {
	case "KiB":
		divisor = 1 << 10
	case "MiB":
		divisor = 1 << 20
	default:
		return "", errors.New("unknown size unit")
	}
	number := strconv.FormatFloat(float64(bytes)/divisor, 'f', precision, 64)
	return number + " " + unit, nil
}

// formatDate uses a fixed UTC convention for the audit view.
func formatDate(value time.Time, layout string) string {
	return value.UTC().Format(layout)
}

// MaskAccount makes the same formatting rule available to the chaining benchmark.
func MaskAccount(value string, last int) (string, error) {
	return maskAccount(value, last)
}
