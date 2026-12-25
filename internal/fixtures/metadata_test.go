package fixtures

import (
	"encoding/json"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/AlekseyKanaev/lens"
)

// This handwritten preview keeps the source field names in Go.
// Only the output keys change.
type submissionView struct {
	Title   int    `json:"title_length"`
	Payload int    `json:"payload_bytes"`
	Tags    bool   `json:"tags_set"`
	Consent bool   `json:"consent_set"`
	Note    bool   `json:"note_set,omitempty"`
	Token   string `json:"token,omitempty"`
	Latency *int64 `json:"latency_ms,omitempty"`
}

func previewSubmission(in Submission) submissionView {
	out := submissionView{
		Title:   utf8.RuneCountInString(in.Title),
		Payload: len(in.Payload),
		Tags:    in.Tags != nil,
		Consent: in.Consent != nil,
		Note:    in.Note != nil,
	}
	if in.Token != "" {
		out.Token = lens.Mask(in.Token, 0, 0)
	}
	if in.Latency != 0 {
		// A nonzero duration can still produce zero whole milliseconds.
		ms := in.Latency.Milliseconds()
		out.Latency = &ms
	}
	return out
}

func TestMetadataPreview(t *testing.T) {
	consent, note := false, ""
	for _, tc := range []struct {
		name string
		in   Submission
		want string
	}{
		{
			name: "empty",
			want: `{"title_length":0,"payload_bytes":0,"tags_set":false,"consent_set":false}`,
		},
		{
			name: "explicit zero values",
			in: Submission{
				Title: "café", Payload: []byte("café"), Tags: []string{},
				Consent: &consent, Latency: 500 * time.Microsecond,
			},
			want: `{"title_length":4,"payload_bytes":5,"tags_set":true,"consent_set":true,"latency_ms":0}`,
		},
		{
			name: "populated optional fields",
			in:   Submission{Note: &note, Token: "example", Latency: 3 * time.Millisecond},
			want: `{"title_length":0,"payload_bytes":0,"tags_set":false,"consent_set":false,"note_set":true,"token":"***","latency_ms":3}`,
		},
	} {
		got, err := json.Marshal(previewSubmission(tc.in))
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: got %s, %v, want %s", tc.name, got, err, tc.want)
		}
		t.Logf("%s: %s", tc.name, got)
	}
}
