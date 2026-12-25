package optional

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"reflect"
	"testing"
	"time"
)

func TestOptionalViews(t *testing.T) {
	const secret = "private-token"
	yes, no := true, false
	for _, tc := range []struct {
		name string
		in   Request
		want string
	}{
		{"omitted", Request{}, `{"id":0}`},
		{
			"mixed",
			Request{ID: 1, Token: secret, Latency: 5 * time.Millisecond},
			`{"id":1,"token":"***","latency_ms":5}`,
		},
		{
			"present zero results",
			Request{ID: 2, Label: "   ", Latency: time.Microsecond, Consent: &no},
			`{"id":2,"label":"","latency_ms":0,"consent":false}`,
		},
		{
			"all present",
			Request{ID: 3, Token: secret, Label: "  demo  ", Latency: 2 * time.Second, Consent: &yes},
			`{"id":3,"token":"***","label":"demo","latency_ms":2000,"consent":true}`,
		},
		{
			"escaped label",
			Request{ID: 4, Label: "  say \"yes\"\\no\nnext\tline  "},
			`{"id":4,"label":"say \"yes\"\\no\nnext\tline"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			views := []struct {
				name string
				view slog.LogValuer
			}{
				{"pointers", WithPointers(tc.in)},
				{"optionals", WithOptionals(tc.in)},
				{"flags", WithFlags(tc.in)},
			}
			// A completed view must retain the original value after the caller changes it.
			if tc.in.Consent != nil {
				*tc.in.Consent = !*tc.in.Consent
			}
			var want map[string]any
			if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatal(err)
			}
			for _, v := range views {
				t.Run(v.name, func(t *testing.T) {
					data, err := json.Marshal(v.view)
					if err != nil || string(data) != tc.want {
						t.Errorf("expected projected JSON %s", tc.want)
					}

					var buf bytes.Buffer
					slog.New(slog.NewJSONHandler(&buf, nil)).Info("request", "event", v.view)
					var record struct{ Event map[string]any }
					if err := json.Unmarshal(buf.Bytes(), &record); err != nil || !reflect.DeepEqual(record.Event, want) {
						t.Errorf("expected slog event matching %s", tc.want)
					}
					if bytes.Contains(data, []byte(secret)) || bytes.Contains(buf.Bytes(), []byte(secret)) {
						t.Error("original token reached the output")
					}
				})
			}
		})
	}
}
