package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func Example() {
	main()
	// Output:
	// {"level":"info","msg":"request","user":{"id":7,"email":"a***@example.com"},"owner":{"id":8,"email":"[REDACTED]"}}
}

// Reuse the same view across consumers, including a failed element, an
// omitted field, and a nil root. The source must never reach either logger.
func TestConsumers(t *testing.T) {
	for _, tc := range []struct {
		name string
		user *User
		want string
	}{
		{"nil", nil, `null`},
		{"omitted", &User{ID: 1, Email: "bad", Token: "secret"}, `{"id":1,"email":"[REDACTED]"}`},
		{"partial", &User{ID: 2, Email: "alice@example.com", CC: []string{"bad", "bob@example.org"}, Token: "secret"},
			`{"id":2,"email":"a***@example.com","cc":["[REDACTED]","b***@example.org"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := tc.user.Lens()
			data, err := view.JSON()
			if err != nil || string(data) != tc.want {
				t.Fatalf("JSON() = %s, %v, want %s", data, err, tc.want)
			}
			var records bytes.Buffer
			encoder := zapcore.NewJSONEncoder(zapcore.EncoderConfig{})
			logger := zap.New(zapcore.NewCore(encoder, zapcore.AddSync(&records), zap.InfoLevel))
			logger.Info("request", view.Zap(), view.Zap("sender"))
			if want := `{"user":` + tc.want + `,"sender":` + tc.want + "}\n"; records.String() != want {
				t.Fatalf("Zap record = %s, want %s", &records, want)
			}
			records.Reset()
			slog.New(slog.NewJSONHandler(&records, nil)).Info("request", view.Slog(), view.Slog("sender"))
			var record map[string]json.RawMessage
			if err := json.Unmarshal(records.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			if string(record["user"]) != tc.want || string(record["sender"]) != tc.want {
				t.Fatalf("slog record = %s, want both views to be %s", &records, tc.want)
			}
		})
	}
}
