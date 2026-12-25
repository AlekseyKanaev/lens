package resolver

import (
	"go/types"
	"slices"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/config"
	"github.com/AlekseyKanaev/lens/internal/projection"
)

func caseNames(v *projection.Value) []string {
	var names []string
	for _, c := range v.Cases {
		names = append(names, types.TypeString(c.Type, func(*types.Package) string { return "" }))
	}
	return names
}

const envelope = `package model
type Destination interface{ deliver() }
type Address struct { ID int "lens-all:\"show\"" }
func (*Address) deliver(){}
type Pickup struct { Code string "lens-all:\"mask\"" }
func (Pickup) deliver(){}
type Envelope struct {
 Items []Destination "lens-all:\"[]show\""
 Count []any "lens-all:\"len\""
}
`

func TestDynamicDiscovery(t *testing.T) {
	cfg := config.Config{Types: []string{"Pickup", "Envelope", "Address"}, Views: []string{"audit"}}
	p := mustResolve(t, envelope, cfg)
	for _, v := range p.Roots {
		if v.Path != "Envelope" {
			continue
		}
		value := v.Fields[0].Value.Elem
		if value.Kind != projection.Dynamic || !slices.Equal(caseNames(value), []string{"*Address", "Pickup", "*Pickup"}) {
			t.Fatalf("unexpected normal switch %v", caseNames(value))
		}
		for _, c := range value.Cases {
			if c.View.Projection != v.Projection {
				t.Fatal("projection mismatch")
			}
		}
	}
	// A declared target may be reached solely through the interface.
	cfg.Types = []string{"Envelope"}
	cfg.Strict = true
	cfg.Dynamic = map[string][]string{"Envelope.Items": {"*Address"}}
	p = mustResolve(t, envelope, cfg)
	if len(p.Views) != 4 || !slices.Equal(caseNames(p.Roots[0].Fields[0].Value.Elem), []string{"*Address"}) {
		t.Fatalf("incorrect strict switch: %+v", p)
	}
	cfg.Dynamic["Envelope.Items"] = []string{"*Home"}
	p = mustResolve(t, envelope+"type Home = Address", cfg)
	for _, root := range p.Roots {
		value := root.Fields[0].Value.Elem
		if !slices.Equal(caseNames(value), []string{"*Address"}) || value.Cases[0].View.Projection != root.Projection {
			t.Fatalf("incorrect alias switch for %s: %v", root.Name, caseNames(value))
		}
	}
}

func TestDynamicErrors(t *testing.T) {
	cfg := config.Config{Types: []string{"Envelope"}, Strict: true}
	wantFailure(t, envelope, cfg, "Envelope.Items[]", "missing dynamic type list")
	for _, tc := range []struct{ name, extra, want string }{
		{"Address", "", "does not implement"},
		{"Missing", "", "unknown dynamic type"},
		{"Destination", "", "concrete local struct"},
		{"Label", "type Label string", "concrete local struct"},
		{"Box", "type Box[T any] struct{ V T }", "concrete local struct"},
		{"None", "type None struct{}\nfunc(None)deliver(){}", "no default fields"},
	} {
		cfg.Dynamic = map[string][]string{"Envelope.Items": {tc.name}}
		wantFailure(t, envelope+tc.extra, cfg, tc.want)
	}
	cfg.Dynamic = map[string][]string{"Envelope.Items": {"Pickup"}, "Envelope.Counts": {"Pickup"}}
	wantFailure(t, envelope, cfg, "unknown dynamic field Envelope.Counts")
	cfg.Dynamic = map[string][]string{"Envelope.Items": {"Pickup", "Alias"}}
	wantFailure(t, envelope+"type Alias = Pickup", cfg, "duplicate dynamic case")
}

func TestDynamicCycle(t *testing.T) {
	const src = `package model
type A struct { Data any "lens:\"show\"" }
type B struct { Data any "lens:\"show\"" }
type C struct { Static A "lens:\"show\"" }
type Empty struct{}
`
	cfg := config.Config{Types: []string{"B", "A", "Empty", "C"}}
	p := mustResolve(t, src, cfg)
	// A.Data is first in lexical order. The reverse edge and C (which
	// already reaches A) would cause cycles. Empty has no selected fields.
	if got := caseNames(p.Roots[0].Fields[0].Value); !slices.Equal(got, []string{"B", "*B"}) {
		t.Fatalf("A.Data: %v", got)
	}
	if got := caseNames(p.Roots[1].Fields[0].Value); len(got) != 0 {
		t.Fatalf("B.Data: %v", got)
	}
	cfg.Strict = true
	cfg.Dynamic = map[string][]string{"A.Data": {"B"}, "B.Data": {"*A"}}
	wantFailure(t, src, cfg, "recursive projection", "B.Data(*A)")
	cfg.Dynamic = map[string][]string{"A.Data": {"*A"}, "B.Data": {"A"}}
	wantFailure(t, src, cfg, "recursive projection", "A.Data(*A)")
}

func TestDynamicMapSides(t *testing.T) {
	const src = `package model
type Detail struct { X int "lens:\"show\"" }
type Table struct { Entries map[any]any "lens:\"map[show]show\"" }
`
	p := mustResolve(t, src, config.Config{Types: []string{"Table"}, Strict: true, Dynamic: map[string][]string{"Table.Entries": {"Detail", "*Detail"}}})
	m := p.Roots[0].Fields[0].Value
	if m.Kind != projection.MapEntries || len(m.Key.Cases) != 2 || len(m.Elem.Cases) != 2 || m.Key.Cases[0].View != m.Elem.Cases[0].View {
		t.Fatal("inconsistent interface selections")
	}
}

func TestUnusedDynamicLists(t *testing.T) {
	// Lists can describe fields outside the selected root set. Check the
	// types but never turn their targets into implicitly selected views.
	src := envelope + `type Empty struct{}
type Extra struct {
  Rows *[2]map[string][]Destination
  Text string
  Other int
}
`
	cfg := config.Config{Types: []string{"Empty"}, Strict: true, Dynamic: map[string][]string{"Extra.Rows": {"*Address"}}}
	if p := mustResolve(t, src, cfg); len(p.Views) != 1 {
		t.Fatal("unselected types were projected")
	}
	cfg.Dynamic["Extra.Rows"] = []string{"Address", "Unknown"}
	cfg.Dynamic["Extra.Text"] = []string{"Address"}
	wantFailure(t, src, cfg, "does not implement", "unknown dynamic type", "no interface")
}
