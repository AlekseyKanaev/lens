package parser

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func mustParse(t *testing.T, value string) *Rule {
	t.Helper()
	r, err := Parse(value)
	if err != nil {
		t.Fatalf("Parse(%q): %v", value, err)
	}
	return r
}

func TestActions(t *testing.T) {
	for _, a := range []Action{Show, Redact, Length, Present, Text, Hex, Base64, Mask, MaskEmail, Millis, RFC3339} {
		got := mustParse(t, string(a))
		want := &Rule{Expr: Expr{Kind: Chain, Steps: []Step{{Action: a}}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Parse(%s) = %+v, want %+v", a, got, want)
		}
	}
	if !mustParse(t, "-").Excluded() {
		t.Error("'-' did not exclude field")
	}
}

func TestMaskAndOptions(t *testing.T) {
	max := int(^uint(0) >> 1)
	for _, tc := range []struct {
		rule        string
		first, last int
	}{
		{"mask", 0, 0},
		{"mask=0", 0, 0},
		{"mask=3", 3, 3},
		{"mask=6,4", 6, 4},
		{"mask=0,4", 0, 4},
		{"mask=0007,0", 7, 0},
		{"mask=" + strconv.Itoa(max), max, max},
	} {
		for _, opt := range []string{",name=id,omitempty", ",omitempty,name=id"} {
			r := mustParse(t, tc.rule+opt)
			s := r.Expr.Steps[0]
			if r.Name != "id" || !r.OmitEmpty || s.Action != Mask || s.Prefix != tc.first || s.Suffix != tc.last {
				t.Errorf("Parse(%s%s) = %+v", tc.rule, opt, r)
			}
		}
	}
}

func TestCollectionChain(t *testing.T) {
	r := mustParse(t, `[]map[@trim|@maskAccount=2]map[-][][]text|@trim|mask=0,4,name=items,omitempty`)
	if r.Name != "items" || !r.OmitEmpty || r.Expr.Kind != Sequence || r.Expr.Elem.Kind != Map {
		t.Fatalf("outer field = %+v", r)
	}
	m := r.Expr.Elem
	if m.Key.Kind != Chain || len(m.Key.Steps) != 2 || m.Key.Steps[0].Function != "trim" ||
		m.Key.Steps[1].Function != "maskAccount" || m.Key.Steps[1].Args[0].Value != "2" {
		t.Fatalf("unexpected key: %+v", m.Key)
	}
	n := m.Elem
	if n.Kind != Map || n.Key.Kind != Exclude || n.Elem.Kind != Sequence || n.Elem.Elem.Kind != Sequence {
		t.Fatalf("unexpected nested map: %+v", n)
	}
	s := n.Elem.Elem.Elem.Steps
	if len(s) != 3 || s[0].Action != Text || s[1].Action != Custom || s[2].Action != Mask || s[2].Suffix != 4 {
		t.Errorf("unexpected chain: %+v", s)
	}

	r = mustParse(t, "map[map[show]-]-,omitempty")
	if r.Excluded() || r.Expr.Key.Kind != Map || r.Expr.Elem.Kind != Exclude || !r.OmitEmpty {
		t.Errorf("map with skipped values = %+v", r)
	}
}

func TestLiteralArguments(t *testing.T) {
	input := `map[@f="a,b|c]=d",2,"x\"y","",true]@g=KiB,-2,001,omitemptysuffix,"omitempty","name=value",name=公開`
	r := mustParse(t, input)
	key := r.Expr.Key.Steps[0]
	val := r.Expr.Elem.Steps[0]
	if r.Name != "公開" || key.Offset != 4 || val.Offset != strings.Index(input, "@g") {
		t.Fatalf("wrong name or offsets: %+v %+v %+v", r, key, val)
	}
	wantKey := []Argument{{"a,b|c]=d", true}, {"2", false}, {`x"y`, true}, {"", true}, {"true", false}}
	wantVal := []Argument{{"KiB", false}, {"-2", false}, {"001", false}, {"omitemptysuffix", false}, {"omitempty", true}, {"name=value", true}}
	if !reflect.DeepEqual(key.Args, wantKey) || !reflect.DeepEqual(val.Args, wantVal) {
		t.Fatalf("unexpected arguments: %#v %#v", key.Args, val.Args)
	}
}

func TestRejectInvalidRule(t *testing.T) {
	invalid := []string{
		"", " ", " show", "show ", "emial", "show=x", "mask=", "mask=+1", "mask=-1", "mask= 3",
		"mask=0,-1", "mask=1,", "mask=,1", "mask=3,4,5", "mask=1.5", "mask=email,2", "mask=phone",
		"mask=18446744073709551616", "mask=0,9223372036854775808", "format", "format=", "format=hex",
		"format=text", "format=base64", "format=ms,extra", "text=raw", "redact=1",
		"@", "@1", "@_", "@type", "@other.f", "@foo()", "@foo=bar()", "@foo=1+2", "@foo=hello world",
		"@foo=", "@foo=1,", "@foo=1,,2", "@foo=,1", "@f=omitempty", "@f=x,opt=value",
		`@foo="unfinished`, `@foo="a"b`, `@foo="\q"`, `@foo=foo"bar"`, "mask=\"2\"",
		"show,name=", "show,name=a b", "show,name=x,name=y", "show,unknown", "show,omitempty,omitempty",
		"show,name=x,3", "@trim,name=x|mask", "@trim=2,omitempty,3", "show,", "show,,omitempty",
		"-|show", "-,omitempty", "-,name=id", "|@trim", "@trim|", "@trim||mask", "@trim|@",
		"mask|@foo", "mask=email|mask", "show|mask", "@foo|present", "len|@foo", "hex|text", "@foo|base64",
		"format=ms|@foo", "text|show", "[]", "[]-", "[]map[-]-", "map", "map[]show", "map[show]",
		"map[show]show]", "map[show", "map[-]-", "map[mask=1,2,name=k]show", "map[-,omitempty]show",
		"map[[]-]show", "map[show]-,name=", "map[show]-|mask", "map[foo]show", "show\xff",
		strings.Repeat("[]", maxDepth+1) + "show",
	}
	for _, input := range invalid {
		got, err := Parse(input)
		var syntax *SyntaxError
		if got != nil || !errors.As(err, &syntax) || syntax.Offset < 0 || syntax.Offset > len(input) {
			t.Errorf("Parse(%q) = %v, %v, want a positioned syntax error", input, got, err)
		}
	}
	mustParse(t, strings.Repeat("[]", maxDepth)+"show")
}

func TestErrorOffset(t *testing.T) {
	input := `@format="a secret"|mask=-1`
	_, err := Parse(input)
	var syntax *SyntaxError
	if !errors.As(err, &syntax) || syntax.Offset != strings.Index(input, "-1") || strings.Contains(err.Error(), "secret") {
		t.Errorf("unexpected diagnostic: %v", err)
	}
}
