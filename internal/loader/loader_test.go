package loader_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/config"
	"github.com/AlekseyKanaev/lens/internal/loader"
	"github.com/AlekseyKanaev/lens/internal/output"
)

func source(t *testing.T, dir, file, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRootSelection(t *testing.T) {
	dir := t.TempDir()
	source(t, dir, "roots.go", `package models

//lens:generate
type User struct { ID int `+"`lens-all:\"show\"`"+` }
type (
	//lens:generate
	Event struct{}
	Ignored struct { Notice string `+"`lens:\"typo\"`"+` }
	Order struct{}
)
`)
	source(t, dir, "marked.go", "package models\n//lens:generate\ntype (\n A struct{}\n B struct{}\n)\n")
	source(t, dir, "ignored_test.go", "package models\n//lens:generate\ntype TestRoot struct{}\n")
	source(t, dir, "_ignored.go", "invalid Go")
	source(t, dir, "ignored.go", "//go:build lens_ignore && !lens_ignore\n\ninvalid Go")
	source(t, dir, "notes.txt", "invalid Go")
	pkg, err := loader.Load(dir, config.Config{Types: []string{"User", "Order"}, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, root := range pkg.Roots {
		got = append(got, root.Obj().Name())
	}
	if !slices.Equal(got, []string{"A", "B", "Event", "Order", "User"}) {
		t.Fatalf("unexpected roots %v", got)
	}
}

func TestInvalidRoots(t *testing.T) {
	dir := t.TempDir()
	source(t, dir, "model.go", `package models
type Alias = struct{}
//lens:generate
type Scalar string
type Generic[T any] struct{ Value T }
type Event struct{}
var Instance Event
`)
	_, err := loader.Load(dir, config.Config{Types: []string{"Missing", "Generic", "Alias", "Instance"}})
	for _, want := range []string{
		"model.go:2:6: root Alias must be a named struct",
		"model.go:4:6: root Scalar must be a named struct",
		"generic root Generic",
		"root Instance must be a named struct",
		`root "Missing" not found`,
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want diagnostic containing %q", err, want)
		}
	}
}

func TestPackageDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name, decl, want string
	}{
		{"unselected", "type Event struct{ ID int `lens:\"show\"` }", "//lens:generate"},
		{"duplicate", "type Event struct{}\ntype Event struct{}", "Event redeclared"},
		{"type error", "type Event struct{ ID Missing }", "undefined: Missing"},
		{"syntax", "type Event struct{", "model.go:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			source(t, dir, "model.go", "package models\n"+tc.decl+"\n")
			if _, err := loader.Load(dir, config.Config{}); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want diagnostic containing %q", err, tc.want)
			}
		})
	}
}

func TestImportError(t *testing.T) {
	dir := t.TempDir()
	source(t, dir, "go.mod", "module example.com/models\n\ngo 1.24.0\n")
	if err := os.Mkdir(filepath.Join(dir, "bad"), 0o700); err != nil {
		t.Fatal(err)
	}
	source(t, dir, "bad/value.go", "package bad\ntype Value struct{}\nvar x Missing\n")
	source(t, dir, "event.go", "package models\nimport \"example.com/models/bad\"\n//lens:generate\ntype Event struct { V bad.Value }\n")
	if _, err := loader.Load(dir, config.Config{}); err == nil || !strings.Contains(err.Error(), "undefined: Missing") {
		t.Fatalf("expected type error in imported package, got %v", err)
	}
}

func TestLoadModule(t *testing.T) {
	dir := t.TempDir()
	source(t, dir, "go.mod", "module example.com/models\n\ngo 1.24.0\n")
	source(t, dir, "event.go", `package models

import "time"

type Payload[T any] struct{ Value T }

//lens:generate
type Event struct {
	Payload[time.Time]
}
`)
	pkg, err := loader.Load(dir, config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if len(pkg.Roots) != 1 || pkg.Roots[0].Obj() != pkg.Types.Scope().Lookup("Event") {
		t.Fatal("expected a single named root in the loaded package")
	}
	if pkg.Types.Path() != "example.com/models" || pkg.Sizes == nil || pkg.Files == nil {
		t.Fatal("expected module path, target sizes, and source positions")
	}
	if pos := pkg.Files.Position(pkg.Roots[0].Obj().Pos()); filepath.Base(pos.Filename) != "event.go" || pos.Line != 8 {
		t.Fatalf("unexpected root position %v", pos)
	}
}

func TestGeneratedOverlay(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{Output: "view.go"}
	source(t, dir, "go.mod", "module example.com/models\n\ngo 1.24.0\n")
	source(t, dir, "model.go", `package models
//lens:generate
type User struct{}
func use(u *User) UserView { return u.Lens() }
`)
	const replacement = `package models
type UserView struct{}
func (*User) Lens() UserView { return UserView{} }
`
	for _, stale := range []bool{false, true} {
		if stale {
			source(t, dir, cfg.Output, output.Header+"\ninvalid Go\n")
		}
		input, err := loader.Prepare(dir, cfg)
		if err != nil {
			t.Fatal(err)
		}
		if !input.NeedsCheck {
			t.Fatal("references to generated declarations must be verified")
		}
		if err := input.CheckGenerated([]byte(replacement)); err != nil {
			t.Fatal(err)
		}
		if err := input.CheckGenerated([]byte("package models\n")); err == nil {
			t.Fatal("ignored unresolved references after generation")
		}
	}
	got, err := os.ReadFile(filepath.Join(dir, cfg.Output))
	if err != nil || string(got) != output.Header+"\ninvalid Go\n" {
		t.Fatal("overlay changed the generated file on disk")
	}
}

func TestGeneratedOverlayRejectsUnrelatedErrors(t *testing.T) {
	dir := t.TempDir()
	source(t, dir, "model.go", `package models
//lens:generate
type User struct{}
func use(u *User) int { return LensUser(u) }
var x Missing
`)
	input, err := loader.Prepare(dir, config.Config{Output: "view.go"})
	if err == nil {
		err = input.CheckGenerated([]byte("package models\nfunc LensUser(*User) int {return 1}\n"))
	}
	if err == nil || !strings.Contains(err.Error(), "undefined: Missing") {
		t.Fatalf("expected the unrelated error, got %v", err)
	}
}
