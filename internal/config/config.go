// Package config loads the per-package settings used by lensgen.
package config

import (
	"fmt"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Config contains effective settings. Types lists explicit roots only.
// The source analyzer adds roots marked with //lens:generate.
type Config struct {
	Version               int
	Types, Views          []string
	API, Embedded, Output string
	Redaction             string
	Strict                bool
	JSON, Slog, Zap       bool
	Dynamic               map[string][]string
}

// Overrides distinguishes omitted flags from explicit empty lists and false.
type Overrides struct {
	Types, Views     *[]string
	Strict           *bool
	Embedded, Output *string
}

func defaults() Config {
	return Config{
		Version: 1, Types: []string{}, Views: []string{},
		API: "methods", Embedded: "nested", Output: "zz_lens.gen.go",
		Redaction: "[REDACTED]",
		JSON:      true, Slog: true, Dynamic: make(map[string][]string),
	}
}

// Load reads one configuration for the package in dir. An explicit path
// is relative to dir unless absolute. The output always belongs to dir.
func Load(dir, explicitPath string, overrides Overrides) (Config, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Config{}, err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return Config{}, err
	}
	if !info.IsDir() {
		return Config{}, fmt.Errorf("package path %q is not a directory", dir)
	}
	path := explicitPath
	if path == "" {
		path, err = discover(dir)
		if err != nil {
			return Config{}, err
		}
	} else if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}

	c := defaults()
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return Config{}, err
		}
		if err := decode(data, &c); err != nil {
			return Config{}, fmt.Errorf("%s: %w", path, err)
		}
	}
	if overrides.Types != nil {
		c.Types = slices.Clone(*overrides.Types)
	}
	if overrides.Views != nil {
		c.Views = slices.Clone(*overrides.Views)
	}
	if overrides.Strict != nil {
		c.Strict = *overrides.Strict
	}
	if overrides.Embedded != nil {
		c.Embedded = *overrides.Embedded
	}
	if overrides.Output != nil {
		c.Output = *overrides.Output
	}
	if err := c.validate(dir); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return c, nil
}

// The package's own config always wins. Only consider ancestor configs
// after locating a module boundary.
func discover(dir string) (string, error) {
	local := filepath.Join(dir, "lens.json")
	if _, err := os.Lstat(local); err == nil {
		return local, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	var boundary string
	for d := dir; ; d = filepath.Dir(d) {
		info, err := os.Stat(filepath.Join(d, "go.mod"))
		if err == nil && !info.IsDir() {
			boundary = d
			break
		}
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if d == filepath.Dir(d) {
			return "", nil
		}
	}
	for d := dir; d != boundary; {
		d = filepath.Dir(d)
		path := filepath.Join(d, "lens.json")
		if _, err := os.Lstat(path); err == nil {
			return path, nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	return "", nil
}

func (c *Config) validate(dir string) error {
	if c.Version != 1 {
		return fmt.Errorf("unsupported version %d (expected 1)", c.Version)
	}
	if c.API != "methods" && c.API != "functions" {
		return fmt.Errorf("api must be methods or functions, got %q", c.API)
	}
	if c.Embedded != "nested" && c.Embedded != "inline" {
		return fmt.Errorf("embedded must be nested or inline, got %q", c.Embedded)
	}
	if strings.TrimSpace(c.Redaction) == "" {
		return fmt.Errorf("redaction must be a non-blank string")
	}
	if err := validateOutput(dir, c.Output); err != nil {
		return err
	}

	seen := make(map[string]bool)
	roots := c.Types[:0]
	for _, name := range c.Types {
		if !identifier(name) {
			return fmt.Errorf("invalid type name %q", name)
		}
		if !seen[name] {
			roots = append(roots, name)
			seen[name] = true
		}
	}
	c.Types = roots
	if err := validateViews(c.Views); err != nil {
		return err
	}

	for _, key := range slices.Sorted(maps.Keys(c.Dynamic)) {
		owner, field, _ := strings.Cut(key, ".")
		if !identifier(owner) || !identifier(field) {
			return fmt.Errorf("invalid dynamic field %q (expected Type.Field)", key)
		}
		if len(c.Dynamic[key]) == 0 {
			return fmt.Errorf("dynamic field %q needs at least one concrete type", key)
		}
		allowed := make(map[string]bool)
		for _, name := range c.Dynamic[key] {
			if !identifier(strings.TrimPrefix(name, "*")) {
				return fmt.Errorf("invalid dynamic type %q for %s", name, key)
			}
			if allowed[name] {
				return fmt.Errorf("duplicate dynamic type %q for %s", name, key)
			}
			allowed[name] = true
		}
	}
	if len(c.Dynamic) > 0 && !c.Strict {
		return fmt.Errorf("dynamic requires strict mode, enable -strict or remove the dynamic type lists")
	}
	return nil
}

func identifier(s string) bool {
	return s != "_" && token.IsIdentifier(s)
}

func validateOutput(dir, name string) error {
	if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") ||
		strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") ||
		strings.ContainsAny(name, "/\\:\x00\r\n") {
		return fmt.Errorf("output must be a Go source filename in the target package, got %q", name)
	}
	info, err := os.Lstat(filepath.Join(dir, name))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("output %q must be a regular file", name)
	}
	return nil
}

var viewName = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

// ViewSuffix converts a named view such as security_audit to SecurityAudit.
// The default projection has no suffix and needs no conversion.
func ViewSuffix(name string) (string, error) {
	if name == "all" {
		return "", fmt.Errorf("view %q is reserved for shared rules", name)
	}
	if !viewName.MatchString(name) {
		return "", fmt.Errorf("invalid view name %q", name)
	}
	var suffix strings.Builder
	for part := range strings.SplitSeq(name, "_") {
		suffix.WriteString(strings.ToUpper(part[:1]))
		suffix.WriteString(part[1:])
	}
	return suffix.String(), nil
}

func validateViews(views []string) error {
	seen := make(map[string]string)
	for _, name := range views {
		suffix, err := ViewSuffix(name)
		if err != nil {
			return err
		}
		if prev, exists := seen[suffix]; exists {
			if prev == name {
				return fmt.Errorf("duplicate view %q", name)
			}
			return fmt.Errorf("view %q conflicts with %q at suffix %s", name, prev, suffix)
		}
		seen[suffix] = name
	}
	return nil
}
