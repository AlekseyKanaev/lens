package projection

import (
	"go/token"
	"go/types"
	"path/filepath"
	"testing"
)

func TestFloatHandlingUsesProjectedType(t *testing.T) {
	number, text := types.Typ[types.Float64], types.Typ[types.String]
	for _, tc := range []struct {
		value Value
		want  bool
	}{
		{Value{Kind: Scalar, Input: number, Output: number}, true},
		{Value{Kind: Scalar, Input: number, Output: text}, false},
		{Value{Kind: Complex, Output: number}, false}, // checked one component at a time
		{Value{Kind: Struct}, false},
	} {
		if got := tc.value.IsFloat(); got != tc.want {
			t.Errorf("IsFloat(%+v) = %t, want %t", tc.value, got, tc.want)
		}
	}
}

func TestPosition(t *testing.T) {
	p := Plan{Files: token.NewFileSet()}
	file := p.Files.AddFile(filepath.Join("project", "models", "user.go"), -1, 50)
	file.AddLine(10)
	if got := p.Position(file.Pos(12)); got.String() != "user.go:2:3" {
		t.Errorf("location = %s", got)
	}
	if got := p.Position(token.NoPos); got.Filename != "" || got.IsValid() {
		t.Errorf("unexpected location for missing position: %s", got)
	}
}
