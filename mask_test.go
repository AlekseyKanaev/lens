package lens

import (
	"math"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMask(t *testing.T) {
	for _, tc := range []struct {
		value          string
		prefix, suffix int
		want           string
	}{
		{"", 0, 0, "***"},
		{"", 0, 1, "***"},
		{"abcdef", 0, 0, "***"},
		{"abcdef", 2, 0, "ab***"},
		{"abcdef", 0, 2, "***ef"},
		{"ABCDEFGHIJKLMNOP", 6, 4, "ABCDEF***MNOP"},
		{"abcdef", 3, 3, "***"},
		{"abc", 1, 3, "***"},
		{"文字", 2, 0, "***"},
		{"文字", 0, 2, "***"},
		{"🦊東京é", 2, 1, "🦊東***é"},
		{"cafe\u0301", 1, 2, "c***e\u0301"},
		{"a\xffc", 1, 1, "***"},
		{"abcdef", -1, 2, "***"},
		{"abcdef", 1, -1, "***"},
		{"abc", math.MaxInt, 1, "***"},
		{"abc", 1, math.MaxInt, "***"},
	} {
		if got := Mask(tc.value, tc.prefix, tc.suffix); got != tc.want {
			t.Errorf("Mask(%q, %d, %d) = %q, want %q", tc.value, tc.prefix, tc.suffix, got, tc.want)
		}
	}
}

func TestMaskEmail(t *testing.T) {
	local := strings.Repeat("é", 32)
	label := strings.Repeat("a", 63)
	domain := label + "." + label + "." + strings.Repeat("b", 61)
	for _, tc := range []struct{ value, want string }{
		{"alice@example.com", "a***@example.com"},
		{"a@example.com", "***@example.com"},
		{"李@example.com", "***@example.com"},
		{"李华@example.com", "李***@example.com"},
		{"A.b_c-d+1@api-2.Example.CO.UK", "A***@api-2.Example.CO.UK"},
		{"12@3.co", "1***@3.co"},
		{local + "@" + domain, "é***@" + domain}, // 254 bytes
	} {
		if got, ok := MaskEmail(tc.value); got != tc.want || !ok {
			t.Errorf("MaskEmail(%q) = %q, %v, want %q, true", tc.value, got, ok, tc.want)
		}
	}
	for _, value := range []string{
		"", "alice", "@example.com", "alice@", "a@b@example.com",
		" a@example.com", "a@example.com ", "a b@example.com",
		"\"alice\"@example.com", "Alice <a@example.com>", "a(comment)@example.com",
		".a@example.com", "a.@example.com", "a..b@example.com", "a.+b@example.com",
		"+a@example.com", "a,secret@example.com", "a\x00@example.com", "a\xff@example.com",
		"a@localhost", "a@.example.com", "a@ex..com", "a@example.com.",
		"a@-example.com", "a@example-.com", "a@ex_ample.com", "a@é.com",
		"a@ex.c", "a@ex.c0m", "a@[127.0.0.1]", "a@127.0.0.1",
		"a@ex.com,secret", "a@ex.com/secret", "a@ex.com?secret", "a@ex.com:secret",
		"a@ex.com\r\nsecret", "a@ex.\xffcom", "a@ex\u202e.com",
		local + "x@example.com", "a@" + label + "x.com", local + "@" + domain + "x",
	} {
		if got, ok := MaskEmail(value); ok || got != "[REDACTED]" {
			t.Errorf("MaskEmail(%q) = %q, %v, want [REDACTED], false", value, got, ok)
		}
	}
}

func FuzzMask(f *testing.F) {
	f.Add("a🦊c", 1, 1)
	f.Add("a\xffc", 1, 1)
	f.Add("café", math.MaxInt, 2)
	f.Fuzz(func(t *testing.T, value string, prefix, suffix int) {
		want := "***"
		if prefix >= 0 && suffix >= 0 && utf8.ValidString(value) {
			runes := []rune(value)
			if prefix < len(runes) && suffix < len(runes)-prefix {
				want = string(runes[:prefix]) + "***" + string(runes[len(runes)-suffix:])
			}
		}
		if got := Mask(value, prefix, suffix); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func FuzzMaskEmail(f *testing.F) {
	f.Add("alice", "example.com")
	f.Add("李", "ex.co")
	f.Add("alice", "example.com,secret")
	safe := regexp.MustCompile(`^[\pL\p{Nd}]?\*\*\*@[a-zA-Z0-9.-]+$`)
	f.Fuzz(func(t *testing.T, local, domain string) {
		value := local + "@" + domain
		got, ok := MaskEmail(value)
		if !ok {
			if got != "[REDACTED]" {
				t.Fatalf("failure returned %q", got)
			}
			return
		}
		want := "***@" + domain
		if runes := []rune(local); len(runes) > 1 {
			want = string(runes[0]) + want
		}
		if got != want || got == value || !safe.MatchString(got) || !utf8.ValidString(value) {
			t.Fatalf("unsafe masked address %q", got)
		}
	})
}

func BenchmarkMask(b *testing.B) {
	for b.Loop() {
		Mask("ABCDEFGHIJKLMNOP", 6, 4)
	}
}

func BenchmarkMaskEmail(b *testing.B) {
	for b.Loop() {
		MaskEmail("alice@example.com")
	}
}
