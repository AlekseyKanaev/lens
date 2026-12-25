package chaining

import (
	"strings"
	"unicode/utf8"
)

func trim(s string) string      { return strings.TrimSpace(s) }
func uppercase(s string) string { return strings.ToUpper(s) }

// projectedName is a handwritten example of the code a generator could emit.
// No tag lookup, intermediate collection or function registry is needed here.
func projectedName(value string) (result string) {
	defer protectField(&result)
	value = trim(value)
	value = uppercase(value)
	return maskEdges(value, 2, 2)
}

const redacted = "[REDACTED]"

func protectField(result *string) {
	if recover() != nil {
		*result = redacted
	}
}

// Walk in from the edges without allocating a rune slice for the whole field.
func maskEdges(value string, first, last int) string {
	if first < 0 || last < 0 || (first == 0 && last == 0) || !utf8.ValidString(value) {
		return "***"
	}
	left, right := 0, len(value)
	for range first {
		_, size := utf8.DecodeRuneInString(value[left:right])
		left += size
		if left >= right {
			return "***"
		}
	}
	for range last {
		_, size := utf8.DecodeLastRuneInString(value[left:right])
		right -= size
		if left >= right {
			return "***"
		}
	}
	return value[:left] + "***" + value[right:]
}
