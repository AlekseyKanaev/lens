package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/output"
)

func TestValidate(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "model.go"), "package model\n//lens:generate\ntype Event struct{}\n"+
		"type User struct { ID int `lens:\"show\"` }\n"+
		"type Bad struct { ID int `lens-all:\"len\"` }\n"+
		"type Wrapper struct { Child Detail `lens-all:\"show\"` }\n"+
		"type Detail struct { ID int `lens-all:\"show\"`; Label string `lens:\"mask\"` }\n"+
		"type Order struct { ID int `lens-all:\"show\"` }\n")
	write(t, filepath.Join(dir, "lens.json"), `{"types":["User"],"views":["audit"],"strict":true}`)
	write(t, filepath.Join(dir, "other.json"), `{"types":["Order"]}`)
	write(t, filepath.Join(dir, "existing.go"), "package model\n")

	for _, tc := range []struct {
		args []string
		ok   bool
		want string
	}{
		{nil, false, "User.ID: missing Lens rules for audit"},
		{[]string{"-check"}, false, "User.ID: missing Lens rules for audit"},
		{[]string{"-validate", "-check"}, false, "mutually exclusive"},
		{[]string{"-validate"}, false, "User.ID: missing Lens rules for audit"},
		{[]string{"-validate", "-type", "Bad"}, false, "Bad.ID"},
		{[]string{"-validate", "-type", "Wrapper"}, false, "Label: missing Lens rules for audit"},
		{[]string{"-validate", "-strict=false"}, true, "Event, User"},
		{[]string{"-validate", "-views="}, true, "Event, User"},
		{[]string{"-validate", "-type", "Order,Event", "-strict"}, true, "Validated typed projections for Event, Order"},
		{[]string{"-validate", "-config", "other.json", "-embedded", "inline", "-output", "existing.go"}, true, "Event, Order"},
		{[]string{"-validate", "-config="}, false, "nonempty path"},
		{[]string{"-validate", "other"}, false, "unexpected positional"},
		{[]string{"-help"}, true, "Usage: lensgen"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			invoke(t, dir, tc.ok, tc.want, tc.args...)
		})
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 4 {
		t.Fatal("expected the original four files only")
	}
	if read(t, filepath.Join(dir, "existing.go")) != "package model\n" {
		t.Fatal("existing output changed")
	}
}

func invoke(t *testing.T, dir string, ok bool, want string, args ...string) {
	t.Helper()
	var log bytes.Buffer
	status := run(dir, args, &log, &log)
	if (status == 0) != ok || !strings.Contains(log.String(), want) {
		t.Fatalf("lensgen %v: got status %d and %q, want success=%t and %q", args, status, log.String(), ok, want)
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const model = "package model\n//lens:generate\ntype Event struct { ID int `lens:\"show\"` }\n"

type closedWriter struct{}

func (closedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestStatusWriteFailure(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "model.go"), model)
	var stderr bytes.Buffer
	code := run(dir, []string{"-validate"}, closedWriter{}, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), io.ErrClosedPipe.Error()) {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
}

func TestGenerateAndCheck(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "views.go")
	src := filepath.Join(dir, "model.go")
	write(t, src, model)
	write(t, filepath.Join(dir, "lens.json"), `{"output":"views.go"}`)
	invoke(t, dir, false, "missing", "-check")
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("freshness check wrote a missing file")
	}
	invoke(t, dir, true, "Generated views.go")
	original := read(t, path)
	if !strings.HasPrefix(original, output.Header+"\n") || !strings.Contains(original, "type EventView struct") {
		t.Fatal("missing header or generated view")
	}
	invoke(t, dir, true, "up to date", "-check")
	invoke(t, dir, true, "Unchanged views.go")
	stale := output.Header + "\npackage model\nimport _ \"example.invalid/missing\"\n"
	write(t, path, stale)
	invoke(t, dir, false, "stale", "-check")
	write(t, src, strings.Replace(model, "show", "len", 1))
	invoke(t, dir, false, "Event.ID")
	if read(t, path) != stale {
		t.Fatal("failed check or validation changed the previous output")
	}
	write(t, src, model)
	invoke(t, dir, true, "Generated views.go")
	if read(t, path) != original {
		t.Fatal("regeneration produced different bytes for the same source")
	}
}

func TestChangeRedaction(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "model.go"), strings.Replace(model, "show", "redact", 1))
	path := filepath.Join(dir, "zz_lens.gen.go")
	invoke(t, dir, true, "Generated")
	original := read(t, path)
	if !strings.Contains(original, `"[REDACTED]"`) {
		t.Fatal("missing default redaction")
	}

	write(t, filepath.Join(dir, "lens.json"), `{"redaction":"[HIDDEN]"}`)
	invoke(t, dir, false, "stale", "-check")
	if read(t, path) != original {
		t.Fatal("-check changed the generated file")
	}
	invoke(t, dir, true, "Generated")
	if got := read(t, path); got != strings.ReplaceAll(original, "[REDACTED]", "[HIDDEN]") {
		t.Fatal("expected only the redaction literal to change")
	}
}

func TestGenerateWithCallers(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "go.mod"), "module example.com/model\n\ngo 1.24.0\n")
	src := filepath.Join(dir, "model.go")
	path := filepath.Join(dir, "zz_lens.gen.go")
	const callers = model + "func project(e *Event) EventView { return e.Lens() }\n"
	write(t, src, callers)
	invoke(t, dir, true, "Generated zz_lens.gen.go")
	first := read(t, path)
	invoke(t, dir, true, "Validated typed projections", "-validate")
	write(t, src, callers+"func broken(e *Event) int { return e.Lens().Missing }\n")
	invoke(t, dir, false, "Missing")
	if read(t, path) != first {
		t.Fatal("generated file changed despite a caller type error")
	}
}

func TestGenerateProtectsUserFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "custom.go")
	write(t, filepath.Join(dir, "model.go"), model)
	const handwritten = "package model\nconst Important = true\n"
	write(t, path, handwritten)
	invoke(t, dir, false, "refusing to overwrite", "-output", "custom.go")
	if read(t, path) != handwritten {
		t.Fatal("overwrote a handwritten file")
	}
	if err := os.Symlink(path, filepath.Join(dir, "link.go")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	invoke(t, dir, false, "regular file", "-output", "link.go")
}
