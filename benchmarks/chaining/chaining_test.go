package chaining

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/fixtures"
)

// TestChainPreview exercises the actual tags on Contact. A map makes the
// selected fields visible here without generating three Go types.
func TestChainPreview(t *testing.T) {
	contact := fixtures.Contact{ID: "u7", Account: "AC-12345678", Name: "  Ada Lovelace  "}
	v := reflect.ValueOf(contact)
	for _, tc := range []struct{ key, want string }{
		{"lens", `{"account":"AC-***78","id":"u7","name":"AD***CE"}`},
		{"lens-audit", `{"account":"AC-***5678","id":"u7"}`},
		{"lens-debug", `{"id":"u7"}`},
	} {
		out := make(map[string]string)
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			c, err := selectChain(f.Tag, tc.key)
			if err != nil {
				t.Fatalf("%s.%s: %v", tc.key, f.Name, err)
			}
			if c != nil {
				out[f.Tag.Get("json")] = c.apply(v.Field(i).String())
			}
		}
		got, err := json.Marshal(out)
		if err != nil || string(got) != tc.want {
			t.Fatalf("%s: got %s, %v, want %s", tc.key, got, err, tc.want)
		}
		t.Logf("%-10s %s", tc.key, got)
	}
}

func TestWholeChainReplacement(t *testing.T) {
	tags := reflect.StructTag(`lens-all:"@uppercase|mask=2" lens-audit:"mask=1" lens-debug:"-"`)
	for key, want := range map[string]string{"lens": "AB***EF", "lens-audit": "a***f"} {
		c, err := selectChain(tags, key)
		if err != nil || c == nil || c.apply("abcdef") != want {
			t.Fatalf("%s: expected %q, err=%v", key, want, err)
		}
	}
	if c, err := selectChain(tags, "lens-debug"); err != nil || c != nil {
		t.Fatal("debug must omit the field")
	}
	for _, tags := range []reflect.StructTag{
		`lens-all:"-" lens:"show"`,
		`lens-all:"show" lens:""`,
		`lens-all:"show" lens:"@typo"`,
	} {
		if _, err := selectChain(tags, "lens"); err == nil {
			t.Errorf("expected a configuration error for %s", tags)
		}
	}
}

func TestNameChain(t *testing.T) {
	field, ok := reflect.TypeFor[fixtures.Contact]().FieldByName("Name")
	if !ok {
		t.Fatal("missing example field")
	}
	c, err := selectChain(field.Tag, "lens")
	if err != nil || c == nil {
		t.Fatalf("missing or invalid name chain: %v", err)
	}
	for _, tc := range []struct{ input, want string }{
		{"  Ada Lovelace  ", "AD***CE"},
		{"  你好世界朋友  ", "你好***朋友"},
		{"  ábcde  ", "ÁB***DE"},
		{"abcd", "***"},
		{"  a ", "***"},
		{"", "***"},
	} {
		if got := c.apply(tc.input); got != tc.want || projectedName(tc.input) != tc.want {
			t.Errorf("for %q: interpreted %q, direct %q, want %q", tc.input, got, projectedName(tc.input), tc.want)
		}
	}
}

func TestChainRejectsInvalidRules(t *testing.T) {
	for _, tag := range []string{
		"", "@trim||mask", "|mask", "@trim|", "show|mask", "-|@trim",
		"mask=2|@uppercase", "mask=-1", "mask=2,3,4", "mask=1,",
		"mask=999999999999999999999", "@maskAccount=four",
	} {
		if _, err := compileChain(tag); err == nil {
			t.Errorf("accepted %q", tag)
		}
	}
}

func TestChainMasks(t *testing.T) {
	for _, tc := range []struct{ tag, value, want string }{
		{"mask", "abcdef", "***"},
		{"mask=0", "abcdef", "***"},
		{"mask=6,4", "ABCDEFGHIJKLMNOP", "ABCDEF***MNOP"},
		{"mask=6,4", "0123456789", "***"},
		{"mask=0,2", "東京大阪", "***大阪"},
		{"mask=2,0", "東京大阪", "東京***"},
		{"mask=1", "abc\xffde", "***"},
		{"@trim|@maskAccount=4", " AC-12345678 ", "AC-***5678"},
		{"@trim|@maskAccount=4", " AC-1234 ", redacted},
	} {
		c, err := compileChain(tc.tag)
		if err != nil || c.apply(tc.value) != tc.want {
			t.Errorf("%s: expected %q, err=%v", tc.tag, tc.want, err)
		}
	}
}

func TestChainFailureStopsImmediately(t *testing.T) {
	for _, fail := range []step{
		func(s string) (string, error) { return s, errors.New(s) },
		func(s string) (string, error) { panic(s) },
	} {
		ran := false
		c := chain{fail, func(s string) (string, error) { ran = true; return s, nil }}
		if got := c.apply("private"); got != redacted || ran {
			t.Fatal("failed chain must discard the value and skip subsequent steps")
		}
	}
}
