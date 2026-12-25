package parser

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Tags holds one field's declarations. JSONName has no effect on selection.
type Tags struct {
	JSONName string
	rules    map[string]*Rule // "" is the default projection, "all" is shared
}

// Lookup selects a complete rule for the default ("") or a declared named
// view. An explicit exclusion is a decision, so it also returns true.
func (t Tags) Lookup(view string) (*Rule, bool) {
	rule, ok := t.rules[view]
	if !ok {
		rule, ok = t.rules["all"]
	}
	return rule, ok
}

// ParseTag takes the content of a Go struct tag after unquoting the Go
// source literal, e.g. json:"id" lens-all:"show". views contains the
// validated named views. Read each pair in source order so malformed tags,
// duplicates and unused invalid overrides cannot hide behind a lookup.
func ParseTag(tag string, views []string) (Tags, error) {
	var tags Tags
	var hasJSON, includes bool
	for i := 0; i < len(tag); {
		if tag[i] == ' ' {
			i++
			continue
		}
		start := i
		for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
			i++
		}
		if i == start || !strings.HasPrefix(tag[i:], `:"`) {
			return Tags{}, fmt.Errorf("struct tag byte %d: expected key:\"value\"", start+1)
		}
		key := tag[start:i]
		i++ // colon
		value, size, err := quoted(tag[i:])
		if err != nil {
			return Tags{}, fmt.Errorf("struct tag byte %d: invalid quoted value", i+1)
		}
		i += size
		if i < len(tag) && tag[i] != ' ' {
			return Tags{}, fmt.Errorf("struct tag byte %d: expected a space between tags", i+1)
		}

		var view string
		switch {
		case key == "json":
			if hasJSON {
				return Tags{}, fmt.Errorf("duplicate json tag")
			}
			hasJSON = true
			tags.JSONName, _, _ = strings.Cut(value, ",")
			if !utf8.ValidString(tags.JSONName) {
				return Tags{}, fmt.Errorf("struct tag byte %d: json field name must be valid UTF-8", start+1)
			}
			continue
		case key == "lens":
			view = ""
		case strings.HasPrefix(key, "lens-"):
			view = strings.TrimPrefix(key, "lens-")
			if view == "" || (view != "all" && !slices.Contains(views, view)) {
				return Tags{}, fmt.Errorf("undeclared Lens view %q", view)
			}
		default:
			continue
		}
		if tags.rules == nil {
			tags.rules = make(map[string]*Rule)
		}
		if _, exists := tags.rules[view]; exists {
			return Tags{}, fmt.Errorf("duplicate %s tag", key)
		}
		rule, err := Parse(value)
		if err != nil {
			return Tags{}, fmt.Errorf("%s: %w", key, err)
		}
		tags.rules[view] = rule
		if !rule.Excluded() {
			includes = true
		}
	}
	if shared := tags.rules["all"]; shared != nil && shared.Excluded() && includes {
		return Tags{}, fmt.Errorf("cannot override absolute exclusion lens-all:\"-\"")
	}
	return tags, nil
}
