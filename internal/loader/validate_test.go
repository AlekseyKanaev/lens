package loader_test

import (
	"strings"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/config"
	"github.com/AlekseyKanaev/lens/internal/loader"
	"github.com/AlekseyKanaev/lens/internal/resolver"
)

// Exercise real source tags and positions through loading and resolution.
func loadFixture(t *testing.T, model string) *loader.Package {
	t.Helper()
	dir := t.TempDir()
	source(t, dir, "model.go", "package models\n//lens:generate\n"+model)
	pkg, err := loader.Load(dir, config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func TestRootCoverage(t *testing.T) {
	pkg := loadFixture(t, "type User struct {\n"+
		" ID, Count int `lens-all:\"show\"`\n"+
		" _, Name, Label string `lens-debug:\"show\"`\n"+
		" *Group[int, string] `lens:\"-\"`\n"+
		" secret string `lens-all:\"-\"`\n"+
		" Active bool \"lens-all:\\\"show\\\"\"\n}\n"+
		"type Group[K, V any] struct{ Key K; Value V }\n")
	cfg := config.Config{Views: []string{"audit", "debug"}}
	if _, err := resolver.Resolve(pkg, cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Strict = true
	_, err := resolver.Resolve(pkg, cfg)
	for _, want := range []string{
		"model.go:5:5: User.Name: missing Lens rules for default, audit",
		"model.go:5:11: User.Label: missing Lens rules for default, audit",
		"model.go:6:3: User.Group: missing Lens rules for audit, debug",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want diagnostic containing %q", err, want)
		}
	}
}

func TestRootFieldErrors(t *testing.T) {
	pkg := loadFixture(t, "type User struct {\n"+
		" Name string `lens:\"mask=wrong\"`\n"+
		" View int `lens-aduit:\"show\"`\n"+
		" Conflict int `lens-all:\"-\" lens:\"show\"`\n"+
		" secret string `lens-all:\"show\"`\n"+
		" Excluded string `json:\"-\" lens:\"mask\"`\n"+
		" ID int `json:\"id,omitempty\" lens-all:\"show\"`\n"+
		" Code int `lens-audit:\"show,name=id\"`\n}\n")
	_, err := resolver.Resolve(pkg, config.Config{Views: []string{"audit"}})
	for _, want := range []string{
		"User.Name:", "User.View:", "User.Conflict:", "private field must be excluded",
		"User.Excluded:", `duplicate output key "id" in audit, also used by User.ID`,
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want diagnostic containing %q", err, want)
		}
	}
}

func TestRootMemberCollisions(t *testing.T) {
	pkg := loadFixture(t, "type Event struct {\n"+
		" IsNil bool `lens:\"show,name=nil_flag\"`\n"+
		" MarshalJSON bool `lens-audit:\"show\"`\n"+
		" JSON bool `lens-audit:\"show\"`\n"+
		" Slog bool `lens:\"show\"`\n"+
		" Zap bool `lens:\"show,name=zap_key\"`\n"+
		" LogValue bool `lens:\"show\"`\n"+
		" Token string `lens-all:\"mask,omitempty\" lens-audit:\"mask\"`\n"+
		" HasToken bool `lens-all:\"show,name=token_set\"`\n"+
		" HasLabel bool `lens-audit:\"show\"`\n"+
		" Label string `lens-audit:\"show,omitempty\"`\n}\n")
	cfg := config.Config{Views: []string{"audit"}, JSON: true, Slog: true, Zap: true}
	_, err := resolver.Resolve(pkg, cfg)
	if err == nil {
		t.Fatal("expected conflicting view members")
	}
	for _, want := range []string{
		"Go member IsNil in default", "Go member MarshalJSON in audit", "Go member LogValue in default",
		"Go member JSON in audit", "Go member Slog in default", "Go member Zap in default",
		"Go member HasToken in default", "Go member HasLabel in audit",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "HasToken in audit") {
		t.Error("audit override removed omitempty and its presence accessor")
	}
}

func TestAvailableMemberNames(t *testing.T) {
	pkg := loadFixture(t, "type Event struct {\n"+
		" IsNil bool `lens-all:\"-\"`\n"+
		" JSON, Slog, Zap bool `lens-all:\"show\"`\n"+
		" LogValue bool `lens-all:\"show\"`\n"+
		" HasToken bool `lens:\"show\"`\n"+
		" Token string `lens-audit:\"mask,omitempty\"`\n}\n")
	if _, err := resolver.Resolve(pkg, config.Config{Views: []string{"audit"}}); err != nil {
		t.Fatal(err)
	}
}
