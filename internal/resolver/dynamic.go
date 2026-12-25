package resolver

import (
	"cmp"
	"fmt"
	"go/types"
	"maps"
	"slices"
	"strings"

	"github.com/AlekseyKanaev/lens/internal/projection"
)

// Each switch belongs to a specific use of an interface. Two interfaces
// under the same collection field use the same configured list, but may
// have different method sets.
type dynamicSite struct {
	site
	iface  *types.Interface
	result *projection.Value

	// Strict mode retains the configured names, including type aliases.
	configKey    string
	declarations []*types.TypeName
}

func (r *resolver) dynamic(s site, iface *types.Interface, result *projection.Value) {
	sw := dynamicSite{site: s, iface: iface, result: result}
	if r.cfg.Strict {
		r.configureCases(&sw)
	}
	r.switches = append(r.switches, sw)
}

func (r *resolver) configureCases(sw *dynamicSite) {
	s := sw.site
	named, ok := s.parent.Source.(*types.Named)
	if !ok {
		r.invalid(s, "strict dynamic fields require a named declaring struct for configuration")
		return
	}
	sw.configKey = named.Obj().Name() + "." + s.field.Name()
	names := r.cfg.Dynamic[sw.configKey]
	if len(names) == 0 {
		r.invalid(s, "missing dynamic type list for "+sw.configKey)
		return
	}
	for _, name := range names {
		decl, concrete, err := r.concrete(name)
		if decl != nil {
			sw.declarations = append(sw.declarations, decl)
		}
		if err != nil {
			r.invalid(s, err.Error())
			continue
		}
		if !types.Implements(concrete, sw.iface) {
			r.invalid(s, name+" does not implement the declared interface")
			continue
		}
		if slices.ContainsFunc(sw.result.Cases, func(c projection.Case) bool { return types.Identical(c.Type, concrete) }) {
			r.invalid(s, "duplicate dynamic case "+name)
			continue
		}
		hint := decl.Name() + suffix(s.parent.Projection)
		child := r.link(s.child("("+name+")", hint), decl.Type())
		sw.result.Cases = append(sw.result.Cases, projection.Case{Type: concrete, View: child})
	}
}

// Return the original declaration for build checks and the unaliased type
// for the generated switch. A configured case allows one optional pointer.
func (r *resolver) concrete(name string) (*types.TypeName, types.Type, error) {
	base, ptr := strings.CutPrefix(name, "*")
	obj, ok := r.pkg.Types.Scope().Lookup(base).(*types.TypeName)
	if !ok {
		return nil, nil, fmt.Errorf("unknown dynamic type %s", name)
	}
	source, named := types.Unalias(obj.Type()).(*types.Named)
	_, isStruct := obj.Type().Underlying().(*types.Struct)
	if !named || !isStruct || source.Obj().Pkg() != r.pkg.Types || source.TypeParams().Len() != source.TypeArgs().Len() {
		return obj, nil, fmt.Errorf("dynamic type %s must be a concrete local struct", name)
	}
	var concrete types.Type = source
	if ptr {
		concrete = types.NewPointer(source)
	}
	return obj, concrete, nil
}

// A configuration file can also cover projections or roots omitted by the
// current invocation. Check their declarations without building extra views.
func (r *resolver) checkDynamicConfig() {
	unused := maps.Clone(r.cfg.Dynamic)
	for _, sw := range r.switches {
		delete(unused, sw.configKey)
	}
	pkg := r.pkg.Types
	for _, key := range slices.Sorted(maps.Keys(unused)) {
		name, field, _ := strings.Cut(key, ".")
		var src *types.Var
		if decl, ok := pkg.Scope().Lookup(name).(*types.TypeName); ok && !decl.IsAlias() {
			obj, index, _ := types.LookupFieldOrMethod(decl.Type(), false, pkg, field)
			if len(index) == 1 {
				src, _ = obj.(*types.Var)
			}
		}
		if src == nil {
			r.problems = append(r.problems, fmt.Errorf("unknown dynamic field %s", key))
			continue
		}
		var targets []*types.Interface
		collectInterfaces(src.Type(), make(map[types.Type]bool), &targets)
		if len(targets) == 0 {
			r.problems = append(r.problems, fmt.Errorf("dynamic field %s has no interface to project", key))
			continue
		}
		for _, name := range unused[key] {
			_, t, err := r.concrete(name)
			if err != nil {
				r.problems = append(r.problems, fmt.Errorf("%s: %w", key, err))
			} else if !slices.ContainsFunc(targets, func(i *types.Interface) bool { return types.Implements(t, i) }) {
				r.problems = append(r.problems, fmt.Errorf("%s: %s does not implement the declared interface", key, name))
			}
		}
	}
}

// A struct boundary changes the declaring field used for dynamic lookup.
func collectInterfaces(t types.Type, seen map[types.Type]bool, out *[]*types.Interface) {
	if seen[t] {
		return
	}
	seen[t] = true
	switch v := t.Underlying().(type) {
	case *types.Interface:
		*out = append(*out, v)
	case *types.Map:
		collectInterfaces(v.Key(), seen, out)
		collectInterfaces(v.Elem(), seen, out)
	case *types.Pointer:
		collectInterfaces(v.Elem(), seen, out)
	case *types.Array:
		collectInterfaces(v.Elem(), seen, out)
	case *types.Slice:
		collectInterfaces(v.Elem(), seen, out)
	}
}

// Consider cases in a stable order. Automatic discovery never expands the
// static set of views, substitutes another projection or admits a cycle.
func (r *resolver) discoverCases() {
	if len(r.switches) == 0 {
		return
	}
	parents := make(map[*projection.View][]*projection.View)
	for _, v := range r.plan.Views {
		for _, e := range r.edges[v] {
			parents[e.target] = append(parents[e.target], v)
		}
	}
	slices.SortStableFunc(r.switches, func(a, b dynamicSite) int {
		return cmp.Or(cmp.Compare(a.parent.Projection, b.parent.Projection), cmp.Compare(a.path, b.path))
	})
	candidates := slices.Clone(r.plan.Views)
	slices.SortStableFunc(candidates, func(a, b *projection.View) int { return cmp.Compare(a.Name, b.Name) })
	for _, sw := range r.switches {
		blocked := ancestors(parents, sw.parent)
		for _, v := range candidates {
			n, ok := v.Source.(*types.Named)
			if !ok || blocked[v] || sw.parent.Projection != v.Projection || len(v.Fields) == 0 {
				continue
			}
			before := len(sw.result.Cases)
			for _, t := range []types.Type{n, types.NewPointer(n)} {
				if types.Implements(t, sw.iface) {
					sw.result.Cases = append(sw.result.Cases, projection.Case{Type: t, View: v})
				}
			}
			if len(sw.result.Cases) != before {
				// Earlier choices affect later sites. Adding outgoing edges
				// cannot change the current site's own ancestors.
				parents[v] = append(parents[v], sw.parent)
			}
		}
	}
}
