package resolver

import (
	"strings"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/config"
)

func TestProjectionNameScopes(t *testing.T) {
	for _, tc := range []struct {
		name, api, declarations, conflict string
	}{
		{"existing type", "methods", "type User struct{}; type UserView struct{}", "UserView"},
		{"package variable", "methods", "type User struct{}; var UserAuditView int", "UserAuditView"},
		{"source field", "methods", "type User struct{ Lens string }", "Lens"},
		{"value receiver", "methods", "type User struct{}; func (User) LensAudit() {}", "LensAudit"},
		{"pointer receiver", "methods", "type User struct{}; func (*User) Lens() {}", "Lens"},
		{"function", "functions", "type User struct{}; func LensUser() {}", "LensUser"},
		{"named projection", "functions", "type User struct{}; const LensUserAudit = 1", "LensUserAudit"},
		{"function ignores receiver", "functions", "type User struct{ Lens string }; func (*User) LensAudit() {}", ""},
		{"method ignores package", "methods", "type User struct{}; func LensUser() {}", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Config{Types: []string{"User"}, Views: []string{"audit"}, API: tc.api}
			_, err := resolveSource(t, "package model\n"+tc.declarations, cfg)
			if tc.conflict == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "generated name "+tc.conflict+" conflicts") {
				t.Fatalf("want conflict for %s, got %v", tc.conflict, err)
			}
		})
	}
}

func TestGeneratedNamesAcrossRoots(t *testing.T) {
	const src = `package model
type User struct{}
type UserAudit struct{}
type LensOrder struct{}
type OrderView struct{}`
	cfg := config.Config{
		Types: []string{"User", "UserAudit", "LensOrder", "OrderView"},
		Views: []string{"audit"}, API: "functions",
	}
	_, err := resolveSource(t, src, cfg)
	for _, name := range []string{"UserAuditView", "LensUserAudit", "LensOrderView"} {
		if err == nil || !strings.Contains(err.Error(), "generated name "+name+" already used") {
			t.Errorf("want collision for %s, got %v", name, err)
		}
	}
}

func TestIndependentMethodSets(t *testing.T) {
	const src = `package model
type User struct{ JSON bool }
type Event struct{ *User }
func (*Event) Slog() {}
func (User) Zap() {}`
	cfg := config.Config{
		Types: []string{"User", "Event"}, Views: []string{"audit"}, API: "methods",
		JSON: true, Slog: true, Zap: true,
	}
	if _, err := resolveSource(t, src, cfg); err != nil {
		t.Fatal(err)
	}
}

func TestNestedViewMemberNames(t *testing.T) {
	const src = "package model\n" +
		"type User struct { Details Profile `lens-all:\"show\"` }\n" +
		"type Profile struct {\n" +
		" IsNil bool `lens-all:\"show\"`\n" +
		" LogValue bool `lens-all:\"show\"`\n" +
		" HasToken bool `lens-all:\"show,name=renamed\"`\n" +
		" Token string `lens-all:\"mask,omitempty\" lens-audit:\"mask\"`\n" +
		"}"
	cfg := config.Config{Types: []string{"User"}, Views: []string{"audit"}}
	_, err := resolveSource(t, src, cfg)
	if err == nil || !strings.Contains(err.Error(), "Go member HasToken in default") {
		t.Fatalf("want conflict with the default presence accessor, got %v", err)
	}
	for _, unexpected := range []string{"Go member IsNil", "Go member LogValue", "Go member HasToken in audit"} {
		if strings.Contains(err.Error(), unexpected) {
			t.Errorf("unexpected %q in %v", unexpected, err)
		}
	}
}

func TestConsumerNamesReservedIndependently(t *testing.T) {
	const src = `package model
type User struct { Details Profile "lens:\"show\"" }
type Profile struct { JSON, Slog, LogValue, Zap bool "lens:\"show\"" }`
	for _, cfg := range []config.Config{{JSON: true}, {Slog: true}, {Zap: true}} {
		cfg.Types = []string{"User"}
		_, err := resolveSource(t, src, cfg)
		if err == nil {
			t.Fatalf("no member conflict for %+v", cfg)
		}
		for name, reserved := range map[string]bool{
			"JSON": cfg.JSON, "Slog": cfg.Slog, "LogValue": cfg.Slog, "Zap": cfg.Zap,
		} {
			if strings.Contains(err.Error(), "Go member "+name+" in default") != reserved {
				t.Errorf("want %s reserved=%t, got %v", name, reserved, err)
			}
		}
	}
}

func TestInlineOutputKeyConflict(t *testing.T) {
	const src = "package model\n" +
		"type User struct {\n" +
		" ID int `json:\"id\" lens-all:\"show\"`\n" +
		" *Details `lens-all:\"show\"`\n" +
		"}\n" +
		"type Details struct { Profile `lens-all:\"show\"` }\n" +
		"type Profile struct { Code int `lens-all:\"show\" lens-audit:\"show,name=id\"` }"
	cfg := config.Config{Types: []string{"User"}, Views: []string{"audit"}, Embedded: "nested"}
	if _, err := resolveSource(t, src, cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Embedded = "inline"
	_, err := resolveSource(t, src, cfg)
	const want = `User.Details.Profile.Code: duplicate output key "id" in audit, also used by User.ID`
	if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "in default") {
		t.Fatalf("expected only an audit conflict with both paths, got %v", err)
	}
}

func TestInlineKeysRetainSiblingPaths(t *testing.T) {
	const src = "package model\n" +
		"type User struct { Left `lens:\"show\"`; Right `lens:\"show\"` }\n" +
		"type Left struct { Detail `lens:\"show\"` }\n" +
		"type Right struct { Detail `lens:\"show\"` }\n" +
		"type Detail struct { ID int `lens:\"show\"` }"
	cfg := config.Config{Types: []string{"User"}, Embedded: "inline"}
	_, err := resolveSource(t, src, cfg)
	if err == nil || !strings.Contains(err.Error(), "User.Left.Detail.ID") ||
		!strings.Contains(err.Error(), "User.Right.Detail.ID") {
		t.Fatalf("expected both sibling paths, got %v", err)
	}
}

func TestInlineCycleKeepsGraphDiagnostic(t *testing.T) {
	const src = "package model\ntype Node struct { *Node `lens:\"show\"` }"
	cfg := config.Config{Types: []string{"Node"}, Embedded: "inline"}
	_, err := resolveSource(t, src, cfg)
	if err == nil || !strings.Contains(err.Error(), "recursive projection") {
		t.Fatalf("expected the original cycle diagnostic, got %v", err)
	}
}
