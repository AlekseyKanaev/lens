package lens

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Mask keeps prefix and suffix Unicode code points and replaces the middle
// with "***". It returns just "***" for negative counts, invalid UTF-8 or
// whenever the requested ends would leave no code point hidden.
func Mask(value string, prefix, suffix int) string {
	if prefix < 0 || suffix < 0 || (prefix == 0 && suffix == 0) || !utf8.ValidString(value) {
		return "***"
	}

	// Stop as soon as the ends meet. Even very large counts never need to
	// be added together, and no copy of the input as a rune slice is needed.
	left, right := 0, len(value)
	for range prefix {
		_, size := utf8.DecodeRuneInString(value[left:right])
		left += size
		if left >= right {
			return "***"
		}
	}
	for range suffix {
		_, size := utf8.DecodeLastRuneInString(value[left:right])
		right -= size
		if left >= right {
			return "***"
		}
	}
	return value[:left] + "***" + value[right:]
}

// MaskEmail keeps the domain and replaces the local part with "***", retaining
// its first Unicode code point only when at least one other code point is hidden.
// Unsupported input returns "[REDACTED]", false.
//
// MaskEmail accepts bare local@domain addresses up to 254 bytes. The local part
// is 1–64 bytes of dot-separated segments. Each starts with a Unicode letter or
// decimal digit and may continue with those characters or '+', '-' and '_'.
// The domain has at least two dot-separated ASCII labels of 1–63 bytes each.
// Labels allow letters, digits and internal hyphens. The final label consists
// of at least two letters. Whitespace is never trimmed.
func MaskEmail(value string) (string, bool) {
	const redacted = "[REDACTED]"
	if len(value) > 254 {
		return redacted, false
	}
	local, domain, ok := strings.Cut(value, "@")
	if !ok || !validLocalPart(local) || !validDomain(domain) {
		return redacted, false
	}
	_, size := utf8.DecodeRuneInString(local)
	if size == len(local) {
		size = 0
	}
	return local[:size] + "***@" + domain, true
}

func validLocalPart(local string) bool {
	if len(local) == 0 || len(local) > 64 {
		return false
	}
	for {
		segment, rest, more := strings.Cut(local, ".")
		if segment == "" {
			return false
		}
		for i, r := range segment {
			if i > 0 && (r == '+' || r == '-' || r == '_') {
				continue
			}
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				return false
			}
		}
		if !more {
			return true
		}
		local = rest
	}
}

func validDomain(domain string) bool {
	lastDot := strings.LastIndexByte(domain, '.')
	if lastDot < 0 || len(domain[lastDot+1:]) < 2 {
		return false
	}
	for _, c := range domain[lastDot+1:] {
		if !asciiLetter(c) {
			return false
		}
	}
	for {
		label, rest, more := strings.Cut(domain, ".")
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !asciiLetter(c) && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
		if !more {
			return true
		}
		domain = rest
	}
}

func asciiLetter(c rune) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
