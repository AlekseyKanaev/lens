package generator

import (
	"bytes"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/config"
)

func TestLogKey(t *testing.T) {
	for name, want := range map[string]string{
		"User": "user", "HTTPResponse": "httpResponse", "ID": "id",
		"OAuthToken": "oAuthToken", "Événement": "événement", "eventID": "eventID",
	} {
		if got := logKey(name); got != want {
			t.Errorf("logKey(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestConsumerSelection(t *testing.T) {
	const dir = "testdata/constant"
	cfg, err := config.Load(dir, "", config.Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name            string
		json, slog, zap bool
	}{
		{"defaults", true, true, false},
		{"json", true, false, false},
		{"slog", false, true, false},
		{"zap", false, false, true},
		{"none", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings := cfg
			if tc.name != "defaults" {
				settings.JSON, settings.Slog, settings.Zap = tc.json, tc.slog, tc.zap
			}
			code := render(t, dir, settings)
			for fragment, want := range map[string]bool{
				") MarshalJSON()":   true,
				") JSON()":          tc.json,
				") LogValue()":      tc.slog,
				") Slog(":           tc.slog,
				`"log/slog"`:        tc.slog,
				") Zap(":            tc.zap,
				`"go.uber.org/zap"`: tc.zap,
			} {
				if bytes.Contains(code, []byte(fragment)) != want {
					t.Errorf("expected %q present = %t", fragment, want)
				}
			}
		})
	}
}
