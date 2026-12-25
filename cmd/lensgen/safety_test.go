package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/output"
)

// Reusing a projection built for support in a normal build must never
// expose Account. These models deliberately have identical Go field types.
func TestRejectBuildDependentProjection(t *testing.T) {
	for _, tc := range []struct{ name, flags string }{
		{"support", "-tags=support"}, {"default", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOFLAGS", tc.flags)
			dir := t.TempDir()
			write(t, filepath.Join(dir, "support.go"), "//go:build support\n\n"+entryModel("Account string `lens:\"show\"`"))
			write(t, filepath.Join(dir, "normal.go"), "//go:build !support\n\n"+entryModel("Account string `lens-all:\"-\"`"))
			checkRejected(t, dir, "build constraint")
		})
	}
	t.Run("nested platform file", func(t *testing.T) {
		dir := t.TempDir()
		write(t, filepath.Join(dir, "root.go"), entryModel("Child *Child `lens:\"show\"`"))
		write(t, filepath.Join(dir, "child_"+runtime.GOOS+".go"), "package model\ntype Child struct{Account string `lens:\"show\"`}")
		checkRejected(t, dir, "build constraint")
	})
}

// A local type definition inherits the imported model's fields and tags.
// The same generated file would compile with either disclosure policy.
func TestRejectImportedProjectionModel(t *testing.T) {
	const header = "package model\nimport \"example.org/sample/other\"\n"
	const root = "//lens:generate\ntype Entry other.Entry\n"
	for _, tc := range []struct{ name, flags, model, config string }{
		{"support", "-tags=support", root, ""},
		{"default", "", root, ""},
		{"nested", "-tags=support", "type Child other.Entry\n//lens:generate\ntype Parent struct{ Child Child `lens:\"show\"` }", ""},
		{"dynamic", "-tags=support", "type Child other.Entry\n//lens:generate\ntype Parent struct{ Data any `lens:\"show\"` }",
			`{"dynamic":{"Parent.Data":["Child"]}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOFLAGS", tc.flags)
			dir := t.TempDir()
			write(t, filepath.Join(dir, "go.mod"), "module example.org/sample\n\ngo 1.24.0\n")
			write(t, filepath.Join(dir, "model.go"), header+tc.model)
			if tc.config != "" {
				write(t, filepath.Join(dir, "lens.json"), tc.config)
			}
			other := filepath.Join(dir, "other")
			if err := os.Mkdir(other, 0o700); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(other, "support.go"), "//go:build support\n\npackage other\ntype Entry struct{ Account string `lens:\"show\"` }\n")
			write(t, filepath.Join(other, "normal.go"), "//go:build !support\n\npackage other\ntype Entry struct{ Account string `lens:\"-\"` }\n")
			checkRejected(t, dir, "external struct")
		})
	}
}

// The generated len call for a byte buffer would still compile in the text
// build, but it would count bytes instead of Unicode code points.
func TestRejectBuildDependentTransform(t *testing.T) {
	for _, tc := range []struct{ name, flags string }{
		{"bytes", ""}, {"text", "-tags=text"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOFLAGS", tc.flags)
			dir := t.TempDir()
			write(t, filepath.Join(dir, "model.go"), entryModel("Data Buffer `lens:\"len\"`"))
			write(t, filepath.Join(dir, "bytes.go"), "//go:build !text\n\npackage model\ntype Buffer = []byte\n")
			write(t, filepath.Join(dir, "text.go"), "//go:build text\n\npackage model\ntype Buffer = string\n")
			checkRejected(t, dir, "build constraint")
		})
	}
}

// Even a valid, compiling call to a package helper must not replace the
// builtin for panic recovery, length-only access or a plain scalar result.
func TestRejectShadowedPredeclaredNames(t *testing.T) {
	for _, tc := range []struct{ name, decl, field, config string }{
		{"recover", "func recover() {}\nfunc format(s string) string {panic(s)}", "Token string `lens:\"@format\"`", `{}`},
		{"recover", "func recover() {}\nfunc format(s string) string {panic(s)}", "Token string `lens:\"@format|mask\"`", `{"api":"functions"}`},
		{"len", "func len(v any) int {return 42}", "Data []byte `lens:\"len\"`", `{}`},
		{"int32", "type Code rune\ntype int32 = Code", "Code Code `lens:\"show\"`", `{}`},
		{"true", "const true = false", "ID int `lens:\"show\"`", `{}`},
		{"copy", "func copy(dst, src []byte) {}", "Public []byte `lens:\"show\"`", `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, filepath.Join(dir, "model.go"), strings.Replace(entryModel(tc.field), "package model\n", "package model\n"+tc.decl+"\n", 1))
			write(t, filepath.Join(dir, "lens.json"), tc.config)
			checkRejected(t, dir, "shadows predeclared "+tc.name)
		})
	}
}

func TestRejectGeneratedImportAlias(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "model.go"), model)
	write(t, filepath.Join(dir, "alias.go"), "package model\nimport EventView \"unsafe\"\nvar _ EventView.Pointer\n")
	checkRejected(t, dir, "generated name EventView conflicts")
}

func TestRejectOutputExcludedFromBuild(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "model.go"), model)
	name := "views_windows.go"
	if runtime.GOOS == "windows" {
		name = "views_linux.go"
	}
	invoke(t, dir, false, "excluded from the current build", "-output", name)
	if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
		t.Fatal("generated a file the Go toolchain ignored")
	}
}

func TestStrictOverrideWithDynamicList(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "lens.json"), `{"strict":true,"dynamic":{"Event.Target":["User"]}}`)
	invoke(t, dir, false, "dynamic requires strict mode", "-validate", "-strict=false")
}

func TestAllowExplicitCustomCallAndPrivateHelperCollision(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "model.go"), entryModel("Label string `lens:\"@cap,name=copy\"`")+
		"func cap(s string) string { return s }\nfunc copy() {}\n")
	write(t, filepath.Join(dir, "alias.go"), "package model\nimport lensProjectEntryView \"unsafe\"\nvar _ lensProjectEntryView.Pointer\n")
	invoke(t, dir, true, "Generated")
	if !strings.Contains(read(t, filepath.Join(dir, "zz_lens.gen.go")), "func lensProjectEntryView1(") {
		t.Fatal("expected a fresh name for the private helper")
	}
}

func entryModel(fields string) string {
	return "package model\n//lens:generate\ntype Entry struct {" + fields + "}\n"
}

func checkRejected(t *testing.T, dir, want string) {
	t.Helper()
	path := filepath.Join(dir, "zz_lens.gen.go")
	const initial = output.Header + "\npackage model\n"
	write(t, path, initial)
	for _, mode := range []string{"-validate", "-check", "generate"} {
		t.Run(mode, func(t *testing.T) {
			args := []string{"-strict"}
			if mode != "generate" {
				args = append(args, mode)
			}
			invoke(t, dir, false, want, args...)
		})
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != initial {
		t.Error("previous output changed after failed validation")
	}
}
