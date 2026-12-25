// Package loader type-checks a single Go package and selects its Lens roots.
package loader

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/AlekseyKanaev/lens/internal/config"
	"github.com/AlekseyKanaev/lens/internal/output"
)

// Package keeps roots, source positions and target sizes from one type universe.
type Package struct {
	Types *types.Package
	Files *token.FileSet
	Sizes types.Sizes
	Roots []*types.Named

	constrained map[*token.File]bool
	typeSource  map[token.Pos]token.Pos // type A B and type A = B
}

// Load type-checks the current build's non-test files, excluding the existing
// Lens output. Roots are the sorted union of configured and marked types.
func Load(dir string, cfg config.Config) (*Package, error) {
	input, err := prepare(dir, cfg, false)
	if err != nil {
		return nil, err
	}
	return input.Package, nil
}

// Input records whether the application needs the generated API to type-check.
type Input struct {
	Package    *Package
	Output     *output.File
	NeedsCheck bool
	target     string
}

// Prepare loads a generator input. Unresolved references to a generated API
// can be temporary. If NeedsCheck is set the caller must run CheckGenerated
// with fresh output before reporting success or updating any files.
func Prepare(dir string, cfg config.Config) (*Input, error) {
	return prepare(dir, cfg, true)
}

func prepare(dir string, cfg config.Config, generation bool) (*Input, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	input := &Input{}
	var overlay map[string][]byte
	if cfg.Output != "" {
		input.target = filepath.Join(dir, cfg.Output)
		input.Output, err = output.Inspect(input.target)
		if err != nil {
			return nil, err
		}
		if input.Output.Generated() {
			// Hide stale declarations and imports from both go list and
			// go/types, even if the old file no longer parses.
			overlay = map[string][]byte{input.target: []byte("//go:build lensgen && !lensgen\n\npackage ignored\n")}
		}
	}
	p, err := loadPackage(dir, overlay)
	if err != nil {
		return nil, err
	}
	if p.IllTyped || len(p.Errors) != 0 {
		if !generation || input.Output == nil || !mayNeedGeneratedAPI(p) {
			return nil, packageErrors(dir, p)
		}
		input.NeedsCheck = true
	}
	input.Package, err = selectRoots(p, cfg)
	if err != nil {
		return nil, err
	}
	return input, nil
}

// Only defer local type errors. Parse, import and build errors are final.
// All deferred errors are checked again without exceptions in CheckGenerated.
func mayNeedGeneratedAPI(pkg *packages.Package) bool {
	for _, dep := range pkg.Imports {
		if dep.IllTyped {
			return false
		}
	}
	candidate := false
	for _, problem := range pkg.Errors {
		if problem.Kind != packages.TypeError {
			return false
		}
		if strings.Contains(problem.Msg, "Lens") || strings.Contains(problem.Msg, "View") {
			candidate = true
		}
	}
	return candidate
}

func (in *Input) CheckGenerated(data []byte) error {
	if err := in.Output.CanReplace(); err != nil {
		return err
	}
	dir := filepath.Dir(in.target)
	p, err := loadPackage(dir, map[string][]byte{in.target: data})
	if err != nil {
		return err
	}
	if p.IllTyped || len(p.Errors) > 0 {
		return packageErrors(dir, p)
	}
	name := filepath.Base(in.target)
	if !slices.ContainsFunc(p.CompiledGoFiles, func(path string) bool { return filepath.Base(path) == name }) {
		return fmt.Errorf("output %s is excluded from the current build", name)
	}
	return nil
}

func loadPackage(dir string, overlay map[string][]byte) (*packages.Package, error) {
	pkgs, err := packages.Load(&packages.Config{
		Dir:     dir,
		Overlay: overlay,
		// Read dependency sources too. The export-data reader in x/tools
		// v0.42.0 cannot load Go 1.27 packages reliably.
		Mode: packages.LoadAllSyntax,
		// Respect module boundaries while supporting standalone packages.
		Env: append(os.Environ(), "GO111MODULE=auto"),
	}, ".")
	if err != nil {
		return nil, fmt.Errorf("load Go package: %w", err)
	}
	if len(pkgs) != 1 {
		return nil, fmt.Errorf("expected one Go package in %s, found %d", dir, len(pkgs))
	}
	p := pkgs[0]
	if p.Types == nil || p.TypesSizes == nil || p.Fset == nil {
		if len(p.Errors) > 0 {
			return nil, packageErrors(dir, p)
		}
		return nil, errors.New("incomplete Go package type information")
	}
	return p, nil
}

func selectRoots(p *packages.Package, cfg config.Config) (*Package, error) {
	result := &Package{
		Types: p.Types, Files: p.Fset, Sizes: p.TypesSizes,
		constrained: make(map[*token.File]bool),
		typeSource:  make(map[token.Pos]token.Pos),
	}
	selected := make(map[string]bool)
	for _, name := range cfg.Types {
		selected[name] = true
	}
	for _, file := range p.Syntax {
		src := p.Fset.File(file.Package)
		if constrainedFile(filepath.Base(src.Name()), file) {
			result.constrained[src] = true
		}
		for _, d := range file.Decls {
			decl, ok := d.(*ast.GenDecl)
			if !ok || decl.Tok != token.TYPE {
				continue
			}
			for _, spec := range decl.Specs {
				t := spec.(*ast.TypeSpec)
				// Underlying() erases intermediate declarations that may
				// choose different struct tags in another build.
				if ref, ok := p.TypesInfo.TypeOf(t.Type).(interface{ Obj() *types.TypeName }); ok && ref.Obj().Pkg() == p.Types {
					result.typeSource[t.Name.Pos()] = ref.Obj().Pos()
				}
				if marked(decl.Doc) || marked(t.Doc) {
					selected[t.Name.Name] = true
				}
			}
		}
	}
	if len(selected) == 0 {
		return nil, errors.New("no roots selected, add //lens:generate above a struct or supply -type")
	}

	var problems []error
	for _, name := range slices.Sorted(maps.Keys(selected)) {
		obj := p.Types.Scope().Lookup(name)
		if obj == nil {
			problems = append(problems, fmt.Errorf("root %q not found in the current package", name))
			continue
		}
		pos := p.Fset.Position(obj.Pos())
		pos.Filename = filepath.Base(pos.Filename)
		decl, isType := obj.(*types.TypeName)
		named, _ := obj.Type().(*types.Named)
		_, isStruct := obj.Type().Underlying().(*types.Struct)
		if !isType || decl.IsAlias() || named == nil || !isStruct {
			problems = append(problems, fmt.Errorf("%s: root %s must be a named struct declaration", pos, name))
			continue
		}
		if named.TypeParams().Len() != 0 {
			problems = append(problems, fmt.Errorf("%s: generic root %s requires type arguments", pos, name))
			continue
		}
		result.Roots = append(result.Roots, named)
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	return result, nil
}

// Imported packages can have errors even when the target has no local ones.
// The dependency graph is unordered, so normalize diagnostics after traversal.
func packageErrors(dir string, root *packages.Package) error {
	var messages []string
	packages.Visit([]*packages.Package{root}, nil, func(pkg *packages.Package) {
		for _, problem := range pkg.Errors {
			messages = append(messages, strings.TrimPrefix(problem.Error(), dir+string(filepath.Separator)))
		}
	})
	if len(messages) == 0 {
		return fmt.Errorf("package %s or its dependencies failed type checking", root.PkgPath)
	}
	slices.Sort(messages)
	return errors.New(strings.Join(slices.Compact(messages), "\n"))
}

func marked(doc *ast.CommentGroup) bool {
	if doc != nil {
		for _, comment := range doc.List {
			if strings.TrimSpace(comment.Text) == "//lens:generate" {
				return true
			}
		}
	}
	return false
}
