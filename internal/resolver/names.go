package resolver

import (
	"fmt"
	"go/token"
	"go/types"

	"github.com/AlekseyKanaev/lens/internal/projection"
)

// Generated view types and free functions share the package namespace.
// Projection methods instead occupy the namespace of their source receiver.
func checkNames(plan *projection.Plan) []error {
	plan.Imports = importNames(plan.Types)
	type symbol struct {
		receiver types.Type // nil for package declarations
		name     string
	}
	generated := make(map[symbol]string)
	var errs []error
	outputs := make(outputKeys)
	for _, v := range plan.Views {
		var pos token.Pos
		if named, ok := v.Source.(*types.Named); ok {
			pos = named.Obj().Pos()
		} else if len(v.Fields) != 0 {
			pos = v.Fields[0].Source.Pos()
		}
		claim := func(receiver types.Type, name string) {
			existing := existingName(plan, receiver, name)
			key := symbol{receiver, name}
			if existing != nil {
				reason := fmt.Sprintf("generated name %s conflicts with declaration at %s", name, plan.Position(existing.Pos()))
				errs = append(errs, diagnostic(plan, pos, v.Path, v.Projection, reason))
			} else if previous, ok := generated[key]; ok {
				reason := fmt.Sprintf("generated name %s already used by %s", name, previous)
				errs = append(errs, diagnostic(plan, pos, v.Path, v.Projection, reason))
			} else {
				generated[key] = v.Path
			}
		}
		claim(nil, v.Name)
		if v.IsRoot() {
			var receiver types.Type
			if !plan.Functions {
				receiver = v.Source
			}
			claim(receiver, v.Entry)
		}

		errs = append(errs, checkMembers(plan, v)...)
		outputs.collect(plan, v, &errs)
	}
	return errs
}

func importNames(pkg *types.Package) map[string]types.Object {
	// A package-level declaration also conflicts with imports in other
	// files. Keep these names reserved for the emitter's private helpers.
	imports := make(map[string]types.Object)
	for file := range pkg.Scope().Children() {
		for _, name := range file.Names() {
			if imports[name] == nil {
				imports[name] = file.Lookup(name)
			}
		}
	}
	return imports
}

func existingName(plan *projection.Plan, receiver types.Type, name string) types.Object {
	if receiver == nil {
		if obj := plan.Types.Scope().Lookup(name); obj != nil {
			return obj
		}
		return plan.Imports[name]
	}
	// A direct method may shadow a promoted member. Addressability
	// includes existing methods on both T and *T.
	obj, index, _ := types.LookupFieldOrMethod(receiver, true, plan.Types, name)
	if len(index) == 1 {
		return obj
	}
	return nil
}

// A projected field cannot have the same Go name as a generated method,
// regardless of its JSON key or the order in which fields are declared.
func checkMembers(plan *projection.Plan, v *projection.View) []error {
	var errs []error
	reserved := map[string]bool{
		"MarshalJSON": true,
		"JSON":        plan.JSON,
		"LogValue":    plan.Slog,
		"Slog":        plan.Slog,
		"Zap":         plan.Zap,
		"IsNil":       v.IsRoot(),
	}
	for _, f := range v.Fields {
		if f.OptionalIndex >= 0 {
			reserved["Has"+f.Source.Name()] = true
		}
	}
	for _, f := range v.Fields {
		if name := f.Source.Name(); reserved[name] {
			errs = append(errs, diagnostic(plan, f.Source.Pos(), v.Path+"."+name, v.Projection, "conflicting Go member "+name))
		}
	}
	return errs
}

type outputKey struct {
	key  string
	path string // relative to the declaring view, so sibling paths stay distinct
	pos  token.Pos
}

type outputKeys map[*projection.View][]outputKey

// collect validates each object's keys once. Inline fields contribute their
// child keys directly, including those from deeper embedded pointers.
func (keys outputKeys) collect(plan *projection.Plan, v *projection.View, errs *[]error) []outputKey {
	if fields, ok := keys[v]; ok {
		return fields
	}
	// Resolution may have diagnosed a cycle and left an incomplete plan.
	keys[v] = nil
	used := make(map[string]string)
	var fields []outputKey
	add := func(k outputKey) {
		path := v.Path + "." + k.path
		if previous, ok := used[k.key]; ok {
			err := diagnostic(plan, k.pos, path, v.Projection, fmt.Sprintf("duplicate output key %q", k.key))
			*errs = append(*errs, fmt.Errorf("%w, also used by %s", err, previous))
			return
		}
		used[k.key] = path
		fields = append(fields, k)
	}
	for _, f := range v.Fields {
		if !f.Inline {
			add(outputKey{f.Key, f.Source.Name(), f.Source.Pos()})
			continue
		}
		child := f.Value
		for child != nil && child.Kind == projection.Pointer {
			child = child.Elem
		}
		if child == nil || child.View == nil {
			continue
		}
		for _, k := range keys.collect(plan, child.View, errs) {
			k.path = f.Source.Name() + "." + k.path
			add(k)
		}
	}
	keys[v] = fields
	return fields
}
