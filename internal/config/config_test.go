package config

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, name, contents string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T, dir, path string, flags Overrides) Config {
	t.Helper()
	got, err := Load(dir, path, flags)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func wantError(t *testing.T, dir, path string, flags Overrides, part string) {
	t.Helper()
	got, err := Load(dir, path, flags)
	if err == nil || !strings.Contains(err.Error(), part) {
		t.Fatalf("Load(%q, %q, ...) = %+v, %v, want error containing %q", dir, path, got, err, part)
	}
}

func TestDefaults(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.com/empty")
	want := Config{
		Version: 1, Types: []string{}, Views: []string{},
		API: "methods", Embedded: "nested", JSON: true, Slog: true,
		Redaction: "[REDACTED]", Output: "zz_lens.gen.go", Dynamic: map[string][]string{},
	}
	for _, path := range []string{"", "empty.json"} {
		if path != "" {
			writeFile(t, dir, path, "{}")
		}
		if got := load(t, dir, path, Overrides{}); !reflect.DeepEqual(got, want) {
			t.Errorf("Load(%q) = %+v, want %+v", path, got, want)
		}
	}
}

func TestConsumers(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		input           string
		json, slog, zap bool
	}{
		{`{"consumers":[]}`, false, false, false},
		{`{"consumers":["json"]}`, true, false, false},
		{`{"consumers":["slog"]}`, false, true, false},
		{`{"consumers":["zap"]}`, false, false, true},
		{`{"consumers":["zap","json","slog"]}`, true, true, true},
		{`{"slog":false}`, true, false, false},
		{`{"slog":true}`, true, true, false},
	} {
		writeFile(t, dir, "lens.json", tc.input)
		c := load(t, dir, "", Overrides{})
		if c.JSON != tc.json || c.Slog != tc.slog || c.Zap != tc.zap {
			t.Errorf("%s selected JSON=%t Slog=%t Zap=%t", tc.input, c.JSON, c.Slog, c.Zap)
		}
	}
}

func TestDiscovery(t *testing.T) {
	root := t.TempDir()
	wantError(t, filepath.Join(root, "missing"), "", Overrides{}, "missing")
	dir := filepath.Join(root, "inner", "pkg")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "lens.json", `{"strict":true, "api":"functions"}`)
	wantError(t, filepath.Join(root, "lens.json"), "", Overrides{}, "not a directory")
	if c := load(t, dir, "", Overrides{}); c.Strict {
		t.Fatal("inherited ancestor config outside a module")
	}
	writeFile(t, root, "go.mod", "module example.com/outer")
	if c := load(t, dir, "", Overrides{}); !c.Strict || c.API != "functions" {
		t.Fatalf("missing module config: %+v", c)
	}
	writeFile(t, root, "inner/go.mod", "module example.com/inner")
	if c := load(t, dir, "", Overrides{}); c.Strict {
		t.Fatal("crossed nested module boundary")
	}
	writeFile(t, root, "inner/lens.json", `{"consumers":["zap"], "strict":true}`)
	if c := load(t, dir, "", Overrides{}); !c.Zap || !c.Strict || c.API != "methods" {
		t.Fatalf("incorrect nearest config: %+v", c)
	}
	writeFile(t, dir, "lens.json", `{"views":["audit"]}`)
	if c := load(t, dir, "", Overrides{}); c.Zap || c.Strict || !slices.Equal(c.Views, []string{"audit"}) {
		t.Fatalf("merged settings from parent: %+v", c)
	}
	writeFile(t, dir, "lens.json", "{")
	wantError(t, dir, "", Overrides{}, filepath.Join(dir, "lens.json"))
}

func TestExplicitConfig(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "lens.json", "malformed")
	writeFile(t, dir, "etc/selected.json", `{"output":"views.go","types":["User"]}`)
	// The output file belongs to the package, even when the config lives elsewhere.
	writeFile(t, dir, "etc/views.go/other", "")
	for _, path := range []string{"etc/selected.json", filepath.Join(dir, "etc", "selected.json")} {
		got := load(t, dir, path, Overrides{})
		if got.Output != "views.go" || !slices.Equal(got.Types, []string{"User"}) {
			t.Fatalf("wrong explicit config: %+v", got)
		}
	}
	wantError(t, dir, "missing.json", Overrides{}, "missing.json")
	wantError(t, dir, "etc", Overrides{}, "etc")
}

func TestOverridePrecedence(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "lens.json", `{
		"version":1, "api":"functions", "strict":true, "consumers":["json","zap"],
		"types":["Account","User","Account"], "views":["audit"], "embedded":"nested",
		"output":"old.go", "redaction":"[HIDDEN]"
	}`)
	original := load(t, dir, "", Overrides{})
	if !slices.Equal(original.Types, []string{"Account", "User"}) || !original.Strict || original.Slog {
		t.Fatalf("file settings lost: %+v", original)
	}

	roots := []string{"User", "User", "Δοκιμή"}
	views := []string{}
	strict, embedded, output := false, "inline", "new.go"
	got := load(t, dir, "", Overrides{
		Types: &roots, Views: &views, Strict: &strict, Embedded: &embedded, Output: &output,
	})
	want := Config{
		Version: 1, API: "functions", JSON: true, Zap: true, Types: []string{"User", "Δοκιμή"},
		Views: []string{}, Embedded: "inline", Output: "new.go", Redaction: "[HIDDEN]",
		Dynamic: map[string][]string{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if !slices.Equal(roots, []string{"User", "User", "Δοκιμή"}) {
		t.Errorf("Load modified flag input: %v", roots)
	}
}

func TestDynamicRequiresStrictMode(t *testing.T) {
	dir := t.TempDir()
	const list = `"dynamic":{"User.Payload":["Payload","*Payload"]}`
	on, off := true, false

	writeFile(t, dir, "lens.json", "{"+list+"}")
	wantError(t, dir, "", Overrides{}, "dynamic requires strict mode")
	cfg := load(t, dir, "", Overrides{Strict: &on})
	if !cfg.Strict || !slices.Equal(cfg.Dynamic["User.Payload"], []string{"Payload", "*Payload"}) {
		t.Fatalf("lost dynamic types when enabling strict mode: %+v", cfg)
	}

	writeFile(t, dir, "lens.json", `{"strict":true,`+list+"}")
	wantError(t, dir, "", Overrides{Strict: &off}, "dynamic requires strict mode")
	writeFile(t, dir, "lens.json", `{"dynamic":{}}`)
	load(t, dir, "", Overrides{})
}

func TestInvalidJSON(t *testing.T) {
	reject := func(input, part string) {
		t.Helper()
		c := defaults()
		if err := decode([]byte(input), &c); err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("decode(%q) error = %v, want error containing %q", input, err, part)
		}
	}
	for _, tc := range []struct{ input, part string }{
		{"", "object"},
		{"false", "object"},
		{"null", "object"},
		{"[]", "object"},
		{"{", ""},
		{`{} {}`, "after JSON object"},
		{`{} nonsense`, "after JSON object"},
		{`{"strict":`, "strict"},
		{`{"strict":false,}`, ""},
		{`{"Strict":false}`, "unknown"},
		{`{"checked":true}`, "unknown"},
		{`{"undocumented":0}`, "unknown"},
		{`{"consumers":"json"}`, "consumers"},
		{`{"consumers":[null]}`, "null"},
		{`{"consumers":[""]}`, "empty"},
		{`{"consumers":["JSON"]}`, "unknown consumer"},
		{`{"consumers":["slog","log"]}`, "unknown consumer"},
		{`{"consumers":["zap","zap"]}`, "duplicate consumer"},
		{`{"consumers":["slog"],"slog":true}`, "consumers and slog"},
		{`{"slog":false,"consumers":[]}`, "consumers and slog"},
		{`{"strict":true,"strict":false}`, "duplicate"},
		{`{"strict":true,"\u0073trict":false}`, "duplicate"},
		{`{"dynamic":{"A.X":["B"], "A.\u0058":["C"]}}`, "duplicate"},
		{`{"views":["audit",null]}`, "null"},
		{`{"dynamic":{"A.X":null}}`, "A.X"},
		{`{"dynamic":{"A.X":[null]}}`, "null"},
		{`{"dynamic":{"A.X":"B"}}`, "A.X"},
		{`{"dynamic":[]}`, "dynamic"},
		{`{"strict":"true"}`, "strict"},
		{`{"types":"User"}`, "types"},
		{`{"version":1.1}`, "version"},
		{`{"api":123}`, "api"},
		{`{"redaction":false}`, "redaction"},
		{"{\xff}", "UTF-8"},
	} {
		reject(tc.input, tc.part)
	}
	for key := range strings.FieldsSeq("version types views api strict consumers slog redaction embedded output dynamic") {
		reject(fmt.Sprintf(`{"%s":null}`, key), "null")
	}
}

func TestInvalidSettings(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ input, part string }{
		{`{"version":0}`, "version"},
		{`{"version":2}`, "version"},
		{`{"api":"method"}`, "api"},
		{`{"redaction":""}`, "redaction"},
		{`{"redaction":" \t "}`, "redaction"},
		{`{"embedded":"flat"}`, "embedded"},
		{`{"types":["pkg.User"]}`, "type"},
		{`{"types":["type"]}`, "type"},
		{`{"types":["_"]}`, "type"},
		{`{"types":["*User"]}`, "type"},
		{`{"dynamic":{"A":[]}}`, "Type.Field"},
		{`{"dynamic":{"A.B.C":["T"]}}`, "Type.Field"},
		{`{"dynamic":{"A._":["T"]}}`, "Type.Field"},
		{`{"dynamic":{"A.B":[]}}`, "A.B"},
		{`{"dynamic":{"A.B":["**T"]}}`, "A.B"},
		{`{"dynamic":{"A.B":["pkg.T"]}}`, "A.B"},
		{`{"dynamic":{"A.B":["T","T"]}}`, "duplicate"},
		{`{"views":["all"]}`, "reserved"},
		{`{"views":["audit","audit"]}`, "duplicate"},
		{`{"views":["audit2","audit_2"]}`, "Audit2"},
	} {
		c := defaults()
		if err := decode([]byte(tc.input), &c); err != nil {
			t.Fatalf("decode(%q): %v", tc.input, err)
		}
		if err := c.validate(dir); err == nil || !strings.Contains(err.Error(), tc.part) {
			t.Errorf("validate(%q) error = %v, want error containing %q", tc.input, err, tc.part)
		}
	}
	badViews := []string{"Audit"}
	wantError(t, dir, "", Overrides{Views: &badViews}, "view")
}

func TestOutput(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"", "go.mod", ".go", ".foo.go", "_bar.go", "x_test.go",
		"../escape.go", "/tmp/file.go", "foo/bar.go", `..\nested.go`, "a\x00b.go", "a\nb.go"} {
		if err := validateOutput(dir, name); err == nil {
			t.Errorf("accepted invalid output %q", name)
		}
	}
	writeFile(t, dir, "lens.json", `{"output":"../escape.go"}`)
	wantError(t, dir, "", Overrides{}, "output")
	name := "existing.go"
	writeFile(t, dir, name, "package p")
	load(t, dir, "", Overrides{Output: &name})
	link := "link.go"
	if err := os.Symlink(filepath.Join(dir, name), filepath.Join(dir, link)); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	wantError(t, dir, "", Overrides{Output: &link}, "regular file")
}

func TestViewSuffix(t *testing.T) {
	for name, want := range map[string]string{
		"a": "A", "audit": "Audit", "security_audit": "SecurityAudit",
		"v2_api": "V2Api", "audit_2": "Audit2",
	} {
		if got, err := ViewSuffix(name); err != nil || got != want {
			t.Errorf("ViewSuffix(%q) = %q, %v, want %q", name, got, err, want)
		}
	}
	for _, name := range []string{"", "all", "audit-log", "_a", "a_", "a__b", "A", "2a", "sécurité", "\n"} {
		if got, err := ViewSuffix(name); err == nil {
			t.Errorf("ViewSuffix(%q) = %q, want error", name, got)
		}
	}
}
