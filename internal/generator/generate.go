// Package generator emits ordinary Go source from a checked projection plan.
// It performs no filesystem writes. The caller owns validation and publication.
package generator

import (
	"bytes"
	"fmt"
	"go/format"
	"go/types"
	"maps"
	"path"
	"reflect"
	"slices"
	"strconv"

	"github.com/AlekseyKanaev/lens"
	"github.com/AlekseyKanaev/lens/internal/output"
	"github.com/AlekseyKanaev/lens/internal/projection"
)

// Generate emits a complete file. All private names, imports, and declarations
// are derived from the package and plan. No absolute paths or dates are emitted.
func Generate(plan *projection.Plan) ([]byte, error) {
	if plan == nil || plan.Types == nil || len(plan.Roots) == 0 {
		return nil, fmt.Errorf("lensgen: expected a resolved plan with roots")
	}
	g := newEmitter(plan)
	if plan.Slog || plan.Zap {
		g.emitLogKey()
	}
	for _, v := range plan.Views {
		g.declare(v)
		g.projection(v)
		g.serialize(v)
		g.consumers(v)
		g.line("")
	}
	if g.redactMapKeys != "" {
		g.emitRedactMapKeys()
	}
	if err := g.checkPredeclared(); err != nil {
		return nil, err
	}
	return g.source()
}

// Reserve public identifiers before choosing any private helper names.
func newEmitter(plan *projection.Plan) *emitter {
	g := &emitter{
		plan: plan, imports: make(map[string]string), used: make(map[string]bool),
		next: make(map[string]int), project: make(map[*projection.View]string),
		redactionLiteral: strconv.Quote(plan.Redaction),
		explicitCalls:    make(map[string]int),
	}
	for _, name := range plan.Types.Scope().Names() {
		g.used[name] = true
	}
	for _, v := range plan.Views {
		g.used[v.Name] = true
		if plan.Functions && v.IsRoot() {
			g.used[v.Entry] = true
		}
	}
	for _, v := range plan.Views {
		g.project[v] = g.fresh("lensProject" + v.Name)
	}
	return g
}

func (g *emitter) source() ([]byte, error) {
	var file bytes.Buffer
	fmt.Fprintf(&file, "%s\n\npackage %s\n\n", output.Header, g.plan.Types.Name())
	if len(g.imports) != 0 {
		file.WriteString("import (\n")
		for _, pkg := range slices.Sorted(maps.Keys(g.imports)) {
			if alias := g.imports[pkg]; alias != path.Base(pkg) {
				fmt.Fprintf(&file, "%s ", alias)
			}
			fmt.Fprintf(&file, "%q\n", pkg)
		}
		file.WriteString(")\n\n")
	}
	file.Write(g.body.Bytes())
	src, err := format.Source(file.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated code: %w", err)
	}
	return src, nil
}

type emitter struct {
	plan             *projection.Plan
	redactionLiteral string
	body             bytes.Buffer
	imports          map[string]string
	used             map[string]bool
	next             map[string]int
	project          map[*projection.View]string
	wire             wireState
	redactMapKeys    string
	explicitCalls    map[string]int
}

func (g *emitter) line(format string, args ...any) {
	fmt.Fprintf(&g.body, format, args...)
	g.body.WriteByte('\n')
}

// Package declarations must also avoid imports in other files. The generated
// file's own imports may reuse names like time or json from those files.
func (g *emitter) fresh(prefix string) string {
	for {
		name := g.unique(prefix)
		if g.plan.Imports[name] == nil {
			return name
		}
	}
}

func (g *emitter) unique(prefix string) string {
	name := prefix
	for g.used[name] {
		g.next[prefix]++
		name = prefix + strconv.Itoa(g.next[prefix])
	}
	g.used[name] = true
	return name
}

func (g *emitter) use(pkg string) string {
	return g.importAs(pkg, path.Base(pkg))
}

func (g *emitter) importAs(pkg, preferred string) string {
	if alias, ok := g.imports[pkg]; ok {
		return alias
	}
	alias := g.unique(preferred)
	g.imports[pkg] = alias
	return alias
}

func (g *emitter) runtime(name string) string {
	// Derive the path from the compiled tool so module renames stay in sync.
	pkg := reflect.TypeFor[lens.Entry[string, string]]().PkgPath()
	if pkg == g.plan.Types.Path() {
		return name
	}
	return g.use(pkg) + "." + name
}

func (g *emitter) goType(t types.Type) string {
	return types.TypeString(t, func(pkg *types.Package) string {
		if pkg == g.plan.Types {
			return ""
		}
		return g.importAs(pkg.Path(), "lens"+pkg.Name())
	})
}
