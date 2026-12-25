package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"unicode/utf8"
)

// Decode the two JSON objects explicitly. Unmarshaling straight into Config
// would silently accept case variants, duplicate keys and null settings.
func decode(data []byte, c *Config) error {
	if !utf8.Valid(data) {
		return fmt.Errorf("invalid UTF-8 in configuration")
	}
	var consumers []string
	var slog *bool // Older files may specify just the slog switch.
	fields := map[string]any{
		"version": &c.Version, "types": &c.Types, "views": &c.Views,
		"api": &c.API, "embedded": &c.Embedded, "output": &c.Output,
		"strict": &c.Strict, "consumers": &consumers, "slog": &slog,
		"redaction": &c.Redaction,
	}
	err := readObject(data, func(key string, value json.RawMessage) error {
		if key == "dynamic" {
			return readObject(value, func(field string, list json.RawMessage) error {
				var names []string
				if err := decodeStrings(list, &names); err != nil {
					return err
				}
				c.Dynamic[field] = names
				return nil
			})
		}
		dest, ok := fields[key]
		if !ok {
			return fmt.Errorf("unknown configuration key %q", key)
		}
		if list, ok := dest.(*[]string); ok {
			return decodeStrings(value, list)
		}
		return json.Unmarshal(value, dest)
	})
	if err != nil {
		return err
	}
	if consumers != nil {
		if slog != nil {
			return fmt.Errorf("consumers and slog cannot be specified together")
		}
		return c.setConsumers(consumers)
	}
	if slog != nil {
		c.Slog = *slog
	}
	return nil
}

// An explicit list replaces the defaults, including when it is empty.
func (c *Config) setConsumers(names []string) error {
	enabled := make(map[string]bool)
	for _, name := range names {
		if name != "json" && name != "slog" && name != "zap" {
			return fmt.Errorf("unknown consumer %q (expected json, slog or zap)", name)
		}
		if enabled[name] {
			return fmt.Errorf("duplicate consumer %q", name)
		}
		enabled[name] = true
	}
	c.JSON, c.Slog, c.Zap = enabled["json"], enabled["slog"], enabled["zap"]
	return nil
}

func decodeStrings(raw json.RawMessage, dest *[]string) error {
	if err := json.Unmarshal(raw, dest); err != nil {
		return err
	}
	// encoding/json decodes a null string element as the empty string.
	if slices.Contains(*dest, "") {
		return fmt.Errorf("names must not be empty or null")
	}
	return nil
}

func readObject(data []byte, read func(string, json.RawMessage) error) error {
	d := json.NewDecoder(bytes.NewReader(data))
	start, err := d.Token()
	if err != nil {
		return fmt.Errorf("expected a JSON object: %w", err)
	}
	if start != json.Delim('{') {
		return fmt.Errorf("expected a JSON object")
	}
	keys := make(map[string]bool)
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		key := token.(string) // object keys are always strings
		if keys[key] {
			return fmt.Errorf("duplicate key %q", key)
		}
		keys[key] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if string(value) == "null" {
			return fmt.Errorf("%s cannot be null", key)
		}
		if err := read(key, value); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
	}
	if _, err := d.Token(); err != nil {
		return fmt.Errorf("expected end of object: %w", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("unexpected data after JSON object")
	}
	return nil
}
