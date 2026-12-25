package resolver

import (
	"fmt"
	"go/types"
	"strings"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/config"
	"github.com/AlekseyKanaev/lens/internal/parser"
	"github.com/AlekseyKanaev/lens/internal/projection"
)

func mustResolve(t *testing.T, src string, cfg config.Config) *projection.Plan {
	t.Helper()
	plan, err := resolveSource(t, src, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func wantFailure(t *testing.T, src string, cfg config.Config, want ...string) {
	t.Helper()
	plan, err := resolveSource(t, src, cfg)
	if err == nil || plan != nil {
		t.Fatalf("expected no usable plan and a diagnostic, got %+v %v", plan, err)
	}
	for _, fragment := range want {
		if !strings.Contains(err.Error(), fragment) {
			t.Errorf("want %q in %v", fragment, err)
		}
	}
}

func TestPlanPerProjection(t *testing.T) {
	src := `package model
 type ID string
 type Child struct {
     ID ID ` + "`lens:\"show\" lens-audit:\"mask=2\"`" + `
     private string ` + "`lens-all:\"-\"`" + `
 }
 type User struct {
     Secret string ` + "`lens-all:\"-\"`" + `
     Account string ` + "`json:\"acct\" lens-all:\"@trim|mask=0,4,name=account,omitempty\" lens-audit:\"show\" lens-debug:\"-\"`" + `
     Home *Child ` + "`lens-all:\"show,omitempty\" lens-debug:\"-\"`" + `
     Work Child ` + "`lens-all:\"show\" lens-debug:\"-\"`" + `
 }
 func trim(s string) string {panic("must not execute")}
 `
	cfg := config.Config{Types: []string{"User"}, Views: []string{"audit", "debug"}, Strict: true}
	p := mustResolve(t, src, cfg)
	if len(p.Roots) != 3 || len(p.Views) != 5 {
		t.Fatalf("unexpected roots or child views: %+v", p)
	}
	base, audit, debug := p.Roots[0], p.Roots[1], p.Roots[2]
	if base.Name != "UserView" || base.Entry != "Lens" || audit.Entry != "LensAudit" || len(debug.Fields) != 0 || !debug.IsRoot() {
		t.Fatalf("unexpected root naming or empty projection %+v", p.Roots)
	}
	if base.Optional != 2 || base.Fields[0].OptionalIndex != 0 || base.Fields[1].OptionalIndex != 1 || base.Fields[2].OptionalIndex != -1 {
		t.Fatal("incorrect optional positions")
	}
	field := base.Fields[0]
	if field.Key != "account" || field.Source.Name() != "Account" || field.Value.Steps[0].Function.Name() != "trim" || field.Value.Steps[1].Action != parser.Mask {
		t.Fatalf("lost shared chain or naming: %+v", field)
	}
	if audit.Optional != 1 || audit.Fields[0].Key != "acct" || len(audit.Fields[0].Value.Steps) != 0 {
		t.Fatal("an override inherited shared options or steps")
	}
	child := base.Fields[1].Value.Elem.View
	if child.IsRoot() || child.Name != "ChildView" || child != base.Fields[2].Value.View || child.Fields[0].Value.Output != types.Typ[types.String] {
		t.Fatal("a named scalar should become a plain string, siblings should share one child view")
	}
	ac := audit.Fields[1].Value.Elem.View
	if ac == child || ac.Projection != "audit" || ac.Fields[0].Value.Steps[0].Prefix != 2 {
		t.Fatal("child projection changed")
	}
	cfg.API = "functions"
	if got := mustResolve(t, src, cfg).Roots[1].Entry; got != "LensUserAudit" {
		t.Fatal(got)
	}
}

func TestCollectionShapes(t *testing.T) {
	src := `package model
 type Key string
 type Child struct{ ID int ` + "`lens:\"show\"`" + ` }
 type Batch struct {
    Matrix [2][]*Child ` + "`lens:\"show\"`" + `
    Rows [3][][]byte ` + "`lens:\"[][]text|mask=2\"`" + `
    Public map[Key][]string ` + "`lens:\"map[show][]mask=email\"`" + `
    Hidden map[string]Child ` + "`lens:\"map[mask=email]show\"`" + `
    Numeric map[int][]Child ` + "`lens:\"map[show]len\"`" + `
    Keys map[string]Batch ` + "`lens:\"map[mask=email]-\"`" + `
    Values map[*Batch]string ` + "`lens:\"map[-]show\"`" + `
    Truth []*bool ` + "`lens:\"[]present\"`" + `
    N complex64 ` + "`lens:\"show\"`" + `
    F func() ` + "`lens:\"show\"`" + `
    C chan string ` + "`lens:\"show\"`" + `
    Count []Batch ` + "`lens:\"len\"`" + `
    Bytes []byte ` + "`lens:\"show\"`" + `
 }
 `
	plan := mustResolve(t, src, config.Config{Types: []string{"Batch"}})
	f := plan.Roots[0].Fields
	want := []projection.Kind{
		projection.Array, projection.Array, projection.MapObject, projection.MapEntries,
		projection.MapEntries, projection.MapKeys, projection.MapValues, projection.Slice,
		projection.Complex, projection.Redacted, projection.Redacted, projection.Scalar, projection.Slice,
	}
	if len(f) != len(want) {
		t.Fatalf("got %d fields", len(f))
	}
	for i, k := range want {
		if f[i].Value.Kind != k {
			t.Errorf("%s: got %d want %d", f[i].Key, f[i].Value.Kind, k)
		}
	}
	if m := f[0].Value; m.Len != 2 || m.Elem.Kind != projection.Slice || m.Elem.Elem.Kind != projection.Pointer || m.Elem.Elem.Elem.View != f[3].Value.Elem.View {
		t.Fatal("nested pointer or child view lost")
	}
	if got := f[1].Value.Elem.Elem; got.Steps[0].Action != parser.Text || got.Steps[1].Prefix != 2 || got.Output != types.Typ[types.String] {
		t.Fatalf("bad byte transformation: %+v", got)
	}
	if f[2].Value.Key.Output != types.Typ[types.String] || f[4].Value.Elem.Output != types.Typ[types.Int] || f[5].Value.Elem != nil || f[6].Value.Key != nil {
		t.Fatal("incorrect map sides")
	}
	if f[7].Value.Elem.Output != types.Typ[types.Bool] || f[8].Value.Output != types.Typ[types.Float32] || f[12].Value.Elem.Output != types.Typ[types.Uint8] {
		t.Fatal("wrong output types")
	}
}

func TestAnonymousAndGenericChildren(t *testing.T) {
	src := `package model
 type Box[T any] struct{ Value T ` + "`lens:\"show\"`" + ` }
 type Alias = Box[int]
 type Holder struct{
    String Box[string] ` + "`lens:\"show\"`" + `
    Integer Alias ` + "`lens:\"show\"`" + `
    Other Box[int] ` + "`lens:\"show\"`" + `
    Detail struct{ Label string ` + "`lens:\"mask\"`" + ` } ` + "`lens:\"show\"`" + `
 }
 `
	plan := mustResolve(t, src, config.Config{Types: []string{"Holder"}})
	f := plan.Roots[0].Fields
	if len(plan.Views) != 4 || f[1].Value.View != f[2].Value.View || f[0].Value.View == f[1].Value.View || f[0].Value.View.Fields[0].Value.Output != types.Typ[types.String] || f[1].Value.View.Fields[0].Value.Output != types.Typ[types.Int] || f[3].Value.View.Name != "HolderDetailView" {
		t.Fatalf("unexpected concrete view reuse: %+v", plan.Views)
	}
}

func TestInvalidProjection(t *testing.T) {
	cfg := config.Config{Types: []string{"Root"}}
	for _, tc := range []struct{ decl, message string }{
		{`M map[string]int ` + "`lens:\"show\"`", "map[show]show"},
		{`M map[string]int ` + "`lens:\"[]mask\"`", "requires a slice"},
		{`S string ` + "`lens:\"map[show]show\"`", "requires a map"},
		{`S []string ` + "`lens:\"mask=email\"`", "mask=email"},
		{`B []byte ` + "`lens:\"[]mask\"`", "Root.B[]"},
		{`X string ` + "`lens:\"@unknown\"`", "@unknown"},
		{`Child struct{ Hidden string } ` + "`lens:\"show\"`", "no default fields"},
		{`Next *Root ` + "`lens:\"show,omitempty\"`", "recursive projection"},
		{`Tree map[string][]Root ` + "`lens:\"map[-]show\"`", "recursive projection"},
	} {
		wantFailure(t, "package model\ntype Root struct { "+tc.decl+" }", cfg, tc.message, "Root.", "model.go:")
	}
	wantFailure(t, `package model
 type Root struct { M map[int]string `+"`lens:\"map[mask]hex\"`"+` }
 `, cfg, "Root.M.key", "Root.M.value")
	wantFailure(t, `package model
 type Tree []Tree
 type Root struct { Items Tree `+"`lens:\"show\"`"+` }
 `, cfg, "recursive projection")
	wantFailure(t, `package model
 type Root struct { Child Other `+"`lens:\"show\"`"+` }
 type Other struct { Parent *Root `+"`lens:\"show\"`"+` }
 `, cfg, "recursive projection", "Root.Child.Parent")
}

func TestStrictReachability(t *testing.T) {
	cfg := config.Config{Types: []string{"Root"}, Views: []string{"audit", "debug"}, Strict: true}
	src := `package model
 type Child struct { Trace string ` + "`lens-debug:\"show\"`" + `; Name string ` + "`lens-all:\"show\"`" + ` }
 type Root struct { Data Child ` + "`lens-all:\"show\" lens-debug:\"-\"`" + `; Hidden []Child ` + "`lens-all:\"len\"`" + ` }
 `
	wantFailure(t, src, cfg, "Root.Data.Trace: missing Lens rules for default, audit")
	cfg.Strict = false
	cfg.Types = append(cfg.Types, "Child")
	wantFailure(t, strings.Replace(src, `lens-all:"show"`, `lens:"show"`, 1), cfg, "Child has no audit fields")
}

func TestOptionalPositions(t *testing.T) {
	var src strings.Builder
	src.WriteString("package model\ntype Example struct {\n")
	for i := range 129 {
		fmt.Fprintf(&src, "F%d int `lens:\"show,omitempty\"`\n", i)
	}
	src.WriteString("}")
	v := mustResolve(t, src.String(), config.Config{Types: []string{"Example"}}).Roots[0]
	for i, f := range v.Fields {
		if f.OptionalIndex != i {
			t.Fatalf("optional %d at %d", i, f.OptionalIndex)
		}
	}
	if v.Optional != 129 {
		t.Fatal(v.Optional)
	}
}
