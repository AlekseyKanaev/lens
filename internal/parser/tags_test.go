package parser

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestProjectionSelection(t *testing.T) {
	tag := `json:"account,omitempty" lens-all:"@trim|mask=2,name=masked,omitempty" lens-audit:"show" lens-debug:"-"`
	tags, err := ParseTag(tag, []string{"audit", "debug", "security_audit"})
	if err != nil {
		t.Fatal(err)
	}
	if tags.JSONName != "account" {
		t.Errorf("unexpected JSON name %q", tags.JSONName)
	}
	for view, value := range map[string]string{
		"":               "@trim|mask=2,name=masked,omitempty",
		"security_audit": "@trim|mask=2,name=masked,omitempty",
		"audit":          "show",
		"debug":          "-",
	} {
		got, ok := tags.Lookup(view)
		if !ok || !reflect.DeepEqual(got, mustParse(t, value)) {
			t.Errorf("view %q: got %+v", view, got)
		}
	}

	tags, err = ParseTag(`json:"id"  lens:"show" lens-debug:"-"`, []string{"audit", "debug"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tags.Lookup("audit"); ok {
		t.Error("audit inherited default")
	}
	if r, ok := tags.Lookup("debug"); !ok || !r.Excluded() {
		t.Error("explicit exclusion is a decision")
	}

	tags, err = ParseTag(`lens-all:"-" lens:"-"`, []string{"audit"})
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := tags.Lookup("audit"); !ok || !r.Excluded() {
		t.Error("shared exclusion lost")
	}
}

func TestJSONNameUTF8(t *testing.T) {
	// Escaped invalid bytes are distinct in Go but collide when encoded as JSON.
	for _, tag := range []string{`json:"\xff" lens:"show"`, `lens:"show" json:"\xfe,omitempty"`} {
		tags, err := ParseTag(tag, nil)
		if err == nil || !strings.Contains(err.Error(), "UTF-8") || len(tags.rules) != 0 {
			t.Errorf("ParseTag(%q) = %+v, %v, want UTF-8 error and no rules", tag, tags, err)
		}
	}
	tags, err := ParseTag(`json:"\uFFFD,omitempty" lens:"show"`, nil)
	if err != nil || tags.JSONName != "\uFFFD" {
		t.Fatalf("valid replacement character: %+v, %v", tags, err)
	}
}

func TestStructTagSyntax(t *testing.T) {
	for _, tag := range []string{"", `xml:"test" json:",omitempty" validate:"required,email"`, `other:"lens:\"mask\""`} {
		tags, err := ParseTag(tag, nil)
		if err != nil || len(tags.rules) != 0 || tags.JSONName != "" {
			t.Errorf("unrelated tag %q: %+v %v", tag, tags, err)
		}
	}
	for _, tag := range []string{
		`lens:""`, `lens:"show" lens:"mask"`, `lens-all:"mask" lens-all:"-"`, `json:"-" json:"a"`,
		`lens-all:"-" lens-debug:"show"`, `lens:"show" lens-all:"-"`, `lens-all:"bad" lens:"show"`,
		`lens-aduit:"show"`, `lens-:"-"`, `lens:"show"lens-debug:"-"`, `lens:show`, `lens:"bad`,
		`lens:"show" malformed`, `json:"x" lens:"\q"`, `:"show"`, `lens-debug:"show" lens-debug:"-"`,
	} {
		tags, err := ParseTag(tag, []string{"debug"})
		if err == nil || len(tags.rules) != 0 {
			t.Errorf("should reject %q without returning partial rules", tag)
		}
	}
	_, err := ParseTag(`lens:"show" lens-debug:"mask=-1"`, []string{"debug"})
	var syntax *SyntaxError
	if !errors.As(err, &syntax) || !strings.Contains(err.Error(), "lens-debug") || syntax.Offset != 5 {
		t.Errorf("expected view and error offset, got %v", err)
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"", "-", "mask=3,4,name=x", "[]map[show]@f=KiB,2|mask", "map[-]-", `@foo="]|,=\""`, "[]", "show\xff"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r, err := Parse(s)
		if err != nil {
			var syntax *SyntaxError
			if r != nil || !errors.As(err, &syntax) || syntax.Offset < 0 || syntax.Offset > len(s) {
				t.Fatalf("bad error: %v", err)
			}
			return
		}
		// Adding the outer Go quoting layer must preserve the entire tree.
		tags, err := ParseTag("lens:"+strconv.Quote(s), nil)
		if err != nil {
			t.Fatal(err)
		}
		fromTag, ok := tags.Lookup("")
		if !ok || !reflect.DeepEqual(fromTag, r) {
			t.Fatalf("tree changed after quoting %q", s)
		}
	})
}

func FuzzStructTag(f *testing.F) {
	for _, s := range []string{"", `lens:"-"`, `lens-all:"-" lens:"show"`, `lens-audit:"@f=\"a,b\""`, `lens:"bad`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, tag string) {
		tags, err := ParseTag(tag, []string{"audit"})
		if err != nil && len(tags.rules) > 0 {
			t.Fatal("partially parsed field returned on error")
		}
		if shared := tags.rules["all"]; shared != nil && shared.Excluded() {
			for _, r := range tags.rules {
				if !r.Excluded() {
					t.Fatal("absolute exclusion overridden")
				}
			}
		}
	})
}
