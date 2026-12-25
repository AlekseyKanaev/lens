package fixtures

import (
	"encoding/base64"
	"encoding/hex"
	"testing"
	"unicode/utf8"

	"github.com/AlekseyKanaev/lens"
)

// Handwritten preview of text|mask=0,1 on nonempty labels.
func TestByteTextPreview(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   []byte
		want string
	}{
		{"ASCII", []byte("code-7"), "***7"},
		{"multibyte suffix", []byte("café"), "***é"},
		{"single code point", []byte("é"), "***"},
		{"invalid prefix", []byte{0xff, '7'}, redacted},
		{"truncated suffix", []byte{'a', 0xc3}, redacted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := redacted
			if utf8.Valid(tc.in) {
				got = lens.Mask(string(tc.in), 0, 1)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			t.Logf("%d bytes → %s", len(tc.in), got)
		})
	}
}

// The mask counts characters after encoding the whole buffer.
func TestByteEncodingPreview(t *testing.T) {
	in := ByteFields{Digest: [6]byte{0xde, 0xad, 0xbe, 0xef, 0x12, 0x34}}
	in.Proof = in.Digest[:]
	digest := hex.EncodeToString(in.Digest[:])
	proof := base64.StdEncoding.EncodeToString(in.Proof)
	if digest != "deadbeef1234" || proof != "3q2+7xI0" {
		t.Fatal("unexpected encoding of sample buffer")
	}
	if got := lens.Mask(digest, 4, 4); got != "dead***1234" {
		t.Errorf("hex|mask=4 produced %q", got)
	}
	if got := lens.Mask(proof, 2, 2); got != "3q***I0" {
		t.Errorf("base64|mask=2 produced %q", got)
	}
	if got := base64.StdEncoding.EncodeToString([]byte("café")); got != "Y2Fmw6k=" {
		t.Errorf("unexpected Base64 padding in %q", got)
	}
}
