package resolver

import (
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/config"
	"github.com/AlekseyKanaev/lens/internal/loader"
)

// Load all declarations once, then vary which branches of the plan are selected.
func TestBuildConstraintSelection(t *testing.T) {
	dir := t.TempDir()
	write := func(name, code string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(code), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("shared.go", `package model
type Shared struct { Name string "lens:\"show\"" }
type Batch struct { Data map[string][]*Alias "lens:\"map[show]show\"" }
type Wrapper struct { Items Bucket "lens:\"show\"" }
type Ignored struct {
 ID int "lens:\"show\""
 Secret *Conditional "lens:\"-\""
 Count []Conditional "lens:\"len\""
 Labels map[Conditional]string "lens:\"map[-]show\""
}
type Message struct { Payload any "lens:\"show\"" }
type Copy Conditional
type CopyAlias Alias
`)
	write("variant.go", `// +build !lens_excluded

package model
type Conditional struct { Value string "lens:\"show\"" }
type Alias = Shared
type Bucket []*Shared
`)
	pkg, err := loader.Load(dir, config.Config{Types: []string{"Shared"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		root     string
		strict   bool
		dynamic  []string
		rejected bool
	}{
		{"Shared", false, nil, false},
		{"Ignored", true, nil, false},
		{"Batch", false, nil, true},
		{"Wrapper", false, nil, true},
		{"Copy", true, nil, true},
		{"CopyAlias", false, nil, true},
		{"Message", true, []string{"*Conditional"}, true},
		{"Message", true, []string{"Alias"}, true},
		{"Message", true, []string{"*Alias"}, true},
		{"Shared", true, []string{"*Alias"}, false}, // Message.Payload is outside the selected graph.
		{"Message", true, []string{"Shared"}, false},
	} {
		t.Run(tc.root+strings.Join(tc.dynamic, ""), func(t *testing.T) {
			in := *pkg
			in.Roots = []*types.Named{pkg.Types.Scope().Lookup(tc.root).Type().(*types.Named)}
			cfg := config.Config{Strict: tc.strict}
			if tc.dynamic != nil {
				cfg.Dynamic = map[string][]string{"Message.Payload": tc.dynamic}
			}
			plan, err := Resolve(&in, cfg)
			if tc.rejected {
				if plan != nil || err == nil || !strings.Contains(err.Error(), "variant.go:") || !strings.Contains(err.Error(), "build constraint") {
					t.Fatalf("expected build constraint diagnostic at variant.go, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}
