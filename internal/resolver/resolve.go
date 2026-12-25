// Package resolver applies Lens rules to Go types and builds a checked
// projection plan without executing application code.
package resolver

import (
	"cmp"
	"errors"
	"fmt"
	"go/token"
	"go/types"
	"strings"

	"github.com/AlekseyKanaev/lens/internal/config"
	"github.com/AlekseyKanaev/lens/internal/loader"
	"github.com/AlekseyKanaev/lens/internal/parser"
	"github.com/AlekseyKanaev/lens/internal/projection"
)

type resolver struct {
	pkg      *loader.Package
	cfg      config.Config
	plan     *projection.Plan
	views    map[viewKey]*projection.View
	fields   map[types.Type][]*declaration
	missing  []*declaration
	problems []error
	edges    map[*projection.View][]edge
	switches []dynamicSite
}

type viewKey struct {
	source     types.Type
	projection string
}

type declaration struct {
	field   *types.Var
	tags    parser.Tags
	path    string
	missing []string
}

// Resolve starts with all public roots, then processes only selected branches.
// Registering each view before expanding its fields also bounds recursive
// declarations. Automatic interface candidates are added after static edges.
func Resolve(pkg *loader.Package, cfg config.Config) (*projection.Plan, error) {
	p := &projection.Plan{
		Types: pkg.Types, Files: pkg.Files, Functions: cfg.API == "functions",
		JSON: cfg.JSON, Slog: cfg.Slog, Zap: cfg.Zap,
		Redaction: cfg.Redaction,
	}
	r := &resolver{
		pkg: pkg, cfg: cfg, plan: p,
		views: make(map[viewKey]*projection.View), fields: make(map[types.Type][]*declaration),
		edges: make(map[*projection.View][]edge),
	}
	r.registerRoots()
	// The queue grows when a field or an explicit dynamic case visits a child.
	for i := 0; i < len(p.Views); i++ {
		r.expand(p.Views[i])
	}
	for _, d := range r.missing {
		r.problems = append(r.problems, fmt.Errorf("%s: %s: missing Lens rules for %s", p.Position(d.field.Pos()), d.path, strings.Join(d.missing, ", ")))
	}
	r.checkGraph()
	if cfg.Strict {
		r.checkDynamicConfig()
	} else if len(r.problems) == 0 {
		r.discoverCases()
	}
	r.checkBuildConstraints()
	r.problems = append(r.problems, checkNames(p)...)
	if err := errors.Join(r.problems...); err != nil {
		return nil, err
	}
	return p, nil
}

func (r *resolver) registerRoots() {
	views := append([]string{""}, r.cfg.Views...)
	for _, source := range r.pkg.Roots {
		name := source.Obj().Name()
		prefix := "Lens"
		if r.plan.Functions {
			prefix += name
		}
		for _, view := range views {
			v := r.ensure(source, view, name, "")
			v.Entry = prefix + suffix(view)
			r.plan.Roots = append(r.plan.Roots, v)
		}
	}
}

func suffix(view string) string {
	if view == "" {
		return ""
	}
	s, _ := config.ViewSuffix(view) // validated before package loading
	return s
}

func (r *resolver) ensure(source types.Type, view, path, hint string) *projection.View {
	source = types.Unalias(source)
	key := viewKey{source, view}
	if v := r.views[key]; v != nil {
		return v
	}
	// Anonymous structs and instantiated generics need a legal, distinct
	// identifier. Use the first deterministic parent/field path for them.
	name := hint + "View"
	if named, ok := source.(*types.Named); ok && named.TypeArgs().Len() == 0 {
		name = named.Obj().Name() + suffix(view) + "View"
	}
	v := &projection.View{Source: source, Projection: view, Path: path, Name: name}
	r.views[key] = v
	r.plan.Views = append(r.plan.Views, v)
	return v
}

// Decode each declaration only once. Missing decisions are grouped across
// reached views, so a child excluded in debug needs no debug-only coverage.
func (r *resolver) declarations(v *projection.View) []*declaration {
	if fields, ok := r.fields[v.Source]; ok {
		return fields
	}
	body := v.Source.Underlying().(*types.Struct)
	var fields []*declaration
	for i := 0; i < body.NumFields(); i++ {
		field := body.Field(i)
		// A local definition such as type Entry other.Entry retains the
		// imported fields and tags. Only local build constraints are known.
		if pkg := field.Pkg(); pkg != nil && pkg != r.pkg.Types {
			pos := field.Pos()
			if named, ok := v.Source.(*types.Named); ok {
				pos = named.Obj().Pos()
			}
			r.problems = append(r.problems, fmt.Errorf("%s: %s: cannot project external struct fields from %s, declare a local struct", r.plan.Position(pos), v.Path, pkg.Path()))
			break
		}
		if field.Name() == "_" {
			continue
		}
		path := v.Path + "." + field.Name()
		tags, err := parser.ParseTag(body.Tag(i), r.cfg.Views)
		if err != nil {
			r.problems = append(r.problems, fmt.Errorf("%s: %s: %w", r.plan.Position(field.Pos()), path, err))
			continue
		}
		fields = append(fields, &declaration{field: field, tags: tags, path: path})
	}
	r.fields[v.Source] = fields
	return fields
}

func (r *resolver) expand(v *projection.View) {
	for _, d := range r.declarations(v) {
		src := d.field
		rule, ok := d.tags.Lookup(v.Projection)
		if !ok {
			if r.cfg.Strict {
				if len(d.missing) == 0 {
					r.missing = append(r.missing, d)
				}
				d.missing = append(d.missing, cmp.Or(v.Projection, "default"))
			}
			continue
		}
		if rule.Excluded() {
			continue
		}
		path := v.Path + "." + src.Name()
		if !src.Exported() {
			r.fail(v, src, path, "private field must be excluded")
			continue
		}
		if d.tags.JSONName == "-" && rule.Name == "" {
			r.fail(v, src, path, `json:"-" requires an explicit name=`)
			continue
		}
		hint := strings.TrimSuffix(v.Name, "View") + src.Name()
		site := site{parent: v, field: src, path: path, hint: hint}
		value := r.expr(site, src.Type(), &rule.Expr)
		if value == nil {
			continue
		}
		field := &projection.Field{Source: src, Key: cmp.Or(rule.Name, d.tags.JSONName, src.Name()), Value: value, OptionalIndex: -1}
		if rule.OmitEmpty {
			field.OptionalIndex = v.Optional
			v.Optional++
		}
		if src.Embedded() && r.cfg.Embedded == "inline" {
			child := value
			for child.Kind == projection.Pointer {
				child = child.Elem
			}
			field.Inline = child.Kind == projection.Struct
		}
		v.Fields = append(v.Fields, field)
	}
}

func diagnostic(plan *projection.Plan, pos token.Pos, path, view, reason string) error {
	return fmt.Errorf("%s: %s: %s in %s", plan.Position(pos), path, reason, cmp.Or(view, "default"))
}

func (r *resolver) fail(v *projection.View, field *types.Var, path, reason string) {
	r.problems = append(r.problems, diagnostic(r.plan, field.Pos(), path, v.Projection, reason))
}
