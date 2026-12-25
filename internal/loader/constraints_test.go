package loader

import (
	"go/parser"
	"go/token"
	"testing"
)

func TestConstrainedFile(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      bool
	}{
		{"model_linux.go", "package model", true},
		{"model_arm64.go", "package model", true},
		{"model_linux_amd64.go", "package model", true},
		{"model_unsupported.go", "package model", false},
		{"linux.go", "package model", false},
		{"model.go", "//go:build sample || test\n\npackage model", true},
		{"model.go", "// +build !production\n\npackage model", true},
		{"model.go", "package model\nimport \"C\"", true},
		{"model.go", "package model\n// +build test\nvar X int", false},
		{"model.go", "//go:generate lensgen\npackage model", false},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), tc.name, tc.src, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		if got := constrainedFile(tc.name, f); got != tc.want {
			t.Errorf("%s (%q): got constrained=%t, want %t", tc.name, tc.src, got, tc.want)
		}
	}
}
