package accounts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"testing"
)

func ExampleUser_Lens() {
	user := User{
		ID: 7, Email: "alice@example.com", Password: "private", TraceID: "req-42",
		Profile: &Profile{Country: "DE", Region: "Berlin"},
	}
	printJSON := func(data []byte, err error) {
		if err != nil {
			panic(err)
		}
		fmt.Println(string(data))
	}
	printJSON(user.Lens().JSON())
	printJSON(user.LensAudit().JSON())
	printJSON(user.LensDebug().JSON())
	// Output:
	// {"id":7,"email":"a***@example.com","profile":{"country":"DE"}}
	// {"id":7,"email":"alice@example.com","profile":{"country":"DE","region":"Berlin"}}
	// {"id":7,"trace_id":"req-42"}
}

func TestRedactionAndLogging(t *testing.T) {
	user := User{ID: 7, Email: "not an email", Password: "private", TraceID: "req-42"}
	view := user.Lens()
	if view.HasProfile() || view.Email != "[REDACTED]" {
		t.Fatalf("default view %+v", view)
	}
	if audit := user.LensAudit(); audit.Email != user.Email || audit.Slog().Key != "user" {
		t.Errorf("audit view %+v", audit)
	}
	var absent *User
	missing := absent.Lens()
	if !missing.IsNil() || missing.HasProfile() {
		t.Fatal("nil user")
	}
	var log bytes.Buffer
	slog.New(slog.NewJSONHandler(&log, nil)).Info("example", view.Slog(), missing.Slog("missing"))
	var event map[string]json.RawMessage
	if err := json.Unmarshal(log.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	if string(event["user"]) != `{"id":7,"email":"[REDACTED]"}` || string(event["missing"]) != "null" {
		t.Errorf("log event: %s", log.String())
	}
}

func benchmarkUser() User {
	return User{
		ID: 7, Email: "alice@example.com", Password: "private", TraceID: "req-42",
		Profile: &Profile{Country: "DE", Region: "Berlin"},
	}
}

func BenchmarkProjection(b *testing.B) {
	user := benchmarkUser()
	b.Run("default", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			user.Lens()
		}
	})
	b.Run("debug", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			user.LensDebug()
		}
	})
}

func BenchmarkSerialization(b *testing.B) {
	user := benchmarkUser()
	view := user.Lens()
	b.Run("JSON", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := view.JSON(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("json.Marshal", func(b *testing.B) {
		b.ReportAllocs()
		var data []byte
		var err error
		for b.Loop() {
			data, err = json.Marshal(view)
			if err != nil {
				b.Fatal(err)
			}
		}
		if len(data) == 0 {
			b.Fatal("empty JSON")
		}
	})
	b.Run("LogValue", func(b *testing.B) {
		b.ReportAllocs()
		var value slog.Value
		for b.Loop() {
			value = view.LogValue()
		}
		if value.Kind() != slog.KindGroup {
			b.Fatal("expected a log group")
		}
	})
	b.Run("JSONHandler", func(b *testing.B) {
		logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
		b.ReportAllocs()
		for b.Loop() {
			logger.Info("example", view.Slog())
		}
	})
}
