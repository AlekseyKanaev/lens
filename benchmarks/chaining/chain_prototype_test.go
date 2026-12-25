package chaining

// This test-only interpreter lets us exercise the proposed tags without a
// generator. It accepts just the string operations in the chaining example.

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/AlekseyKanaev/lens/internal/fixtures"
)

type step func(string) (string, error)
type chain []step

func (c chain) apply(value string) (result string) {
	if c == nil {
		return redacted
	}
	defer protectField(&result)
	for _, transform := range c {
		next, err := transform(value)
		if err != nil {
			return redacted
		}
		value = next
	}
	return value
}

// selectChain resolves the entire rule before running any transformations.
// nil means omit the field. A non-nil empty chain means show it unchanged.
func selectChain(tags reflect.StructTag, key string) (chain, error) {
	shared, hasShared := tags.Lookup("lens-all")
	rule, hasRule := tags.Lookup(key)
	if shared == "-" && hasRule && rule != "-" {
		return nil, fmt.Errorf("cannot override absolute exclusion")
	}
	if !hasRule {
		if !hasShared {
			return nil, nil
		}
		rule = shared
	}
	if rule == "-" {
		return nil, nil
	}
	return compileChain(rule)
}

func count(s string) (int, error) {
	n, err := strconv.ParseUint(s, 10, strconv.IntSize-1)
	if err != nil {
		return 0, fmt.Errorf("expected a nonnegative integer")
	}
	return int(n), nil
}

func compileChain(tag string) (chain, error) {
	if tag == "show" {
		return chain{}, nil
	}
	// The sample has no string arguments. Reject quotes instead of splitting
	// a literal containing a pipe or comma.
	if strings.ContainsRune(tag, '"') {
		return nil, fmt.Errorf("quoted arguments are outside this prototype")
	}
	parts := strings.Split(tag, "|")
	steps := make(chain, 0, len(parts))
	for i, part := range parts {
		var transform step
		switch {
		case part == "@trim":
			transform = func(s string) (string, error) { return trim(s), nil }
		case part == "@uppercase":
			transform = func(s string) (string, error) { return uppercase(s), nil }
		case strings.HasPrefix(part, "@maskAccount="):
			last, err := count(strings.TrimPrefix(part, "@maskAccount="))
			if err != nil {
				return nil, err
			}
			transform = func(s string) (string, error) { return fixtures.MaskAccount(s, last) }
		case part == "mask" || strings.HasPrefix(part, "mask="):
			if i != len(parts)-1 {
				return nil, fmt.Errorf("mask must be the final step")
			}
			first, last := 0, 0
			if part != "mask" {
				prefix, suffix, both := strings.Cut(strings.TrimPrefix(part, "mask="), ",")
				if !both {
					suffix = prefix
				}
				var err error
				first, err = count(prefix)
				if err != nil {
					return nil, err
				}
				last, err = count(suffix)
				if err != nil {
					return nil, err
				}
			}
			transform = func(s string) (string, error) { return maskEdges(s, first, last), nil }
		default:
			return nil, fmt.Errorf("empty or unsupported step %d", i+1)
		}
		steps = append(steps, transform)
	}
	return steps, nil
}
