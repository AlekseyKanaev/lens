package fixture

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"maps"
	"math"
	"testing"
)

func TestRedaction(t *testing.T) {
	const marker = `«"hidden" \ %s»`
	src := Event{
		Secret: "private", Masked: "private", Literal: "[REDACTED]",
		Email: "invalid", Bytes: []byte{0xff}, Failed: "private", Panic: "panic",
		Dynamic: "private", Score: math.Inf(1),
	}
	view := src.Lens()
	if view.Secret != marker || view.Email != marker || !math.IsInf(view.Score, 1) {
		t.Fatalf("unexpected projection %+v", view)
	}

	want := map[string]string{
		"Secret": marker, "Masked": "***", "Literal": "[REDACTED]", "Hook": marker,
		"Email": marker, "Bytes": marker, "Failed": marker, "Panic": marker,
		"Dynamic": marker, "Score": marker,
	}
	data, err := view.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]string
	if err := json.Unmarshal(data, &fields); err != nil || !maps.Equal(fields, want) {
		t.Errorf("unexpected JSON %s (%v)", data, err)
	}
	var log bytes.Buffer
	slog.New(slog.NewJSONHandler(&log, nil)).Info("test", view.Slog())
	var record struct{ Event map[string]string }
	if err := json.Unmarshal(log.Bytes(), &record); err != nil || !maps.Equal(record.Event, want) {
		t.Errorf("unexpected log %s (%v)", log.String(), err)
	}
}

func TestInvalidMapKeys(t *testing.T) {
	const prefix = `«"hidden" \ %s»#`
	src := Counts{Labels: map[Label]int{
		"a\xfe": 1, "a\xff": 2, "a�": 3, prefix + "1": 4, prefix + "3": 5, "ok": 6,
	}}
	want := map[string]int{
		prefix + "2": 1, prefix + "4": 2, "a�": 3, prefix + "1": 4, prefix + "3": 5, "ok": 6,
	}
	view := src.Lens()
	if !maps.Equal(view.Labels, want) {
		t.Errorf("projected labels = %v, want %v", view.Labels, want)
	}
	if len(src.Labels) != 6 || src.Labels["a\xfe"] != 1 || src.Labels["a\xff"] != 2 {
		t.Fatal("projection modified the source map")
	}
	data, err := view.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var decoded CountsView
	if err := json.Unmarshal(data, &decoded); err != nil || !maps.Equal(decoded.Labels, want) {
		t.Errorf("JSON lost or changed entries: %s (%v)", data, err)
	}
	var log bytes.Buffer
	slog.New(slog.NewJSONHandler(&log, nil)).Info("test", view.Slog())
	var record struct{ Counts CountsView }
	if err := json.Unmarshal(log.Bytes(), &record); err != nil || !maps.Equal(record.Counts.Labels, want) {
		t.Errorf("slog lost or changed entries: %s (%v)", log.String(), err)
	}
}
