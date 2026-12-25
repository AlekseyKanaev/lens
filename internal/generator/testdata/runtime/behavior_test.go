package fixture

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
)

const hidden = "[REDACTED]"

func TestView(t *testing.T) {
	flag, n := false, 4
	first := &Record{"alice@example.com", "SECRET"}
	second := &Record{"bad", "SECRET"}
	calls = 0
	e := &Event{
		Invisible: "SECRET", Names: []string{" café ", "bad", "panic", "nil", "again"},
		Text: [][]byte{[]byte("café"), {0xff}, {}}, Original: []byte("ok"),
		Safe: [3]byte{0xab, 0xcd, 0xef}, Encoded: []byte("ok"), Never: []byte("SECRET"), Codepoints: "café",
		Lapsed: 500 * time.Microsecond, Created: time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("east", 3600)),
		Flags: []*bool{nil, &flag}, Empty: []Label{}, Absent: []Label{},
		Child: first, List: [2][]*Record{{nil, second}, {}},
		Indexed: map[Label][]Label{"public": {"label"}},
		ByMail:  map[string]string{"bad-key": "bad"},
		Keys:    map[string]int{"abcd": 1}, Values: map[string]Record{"SECRET": *second},
		Hide:    map[string]string{"SECRET": "SECRET"},
		Dynamic: []any{*first, second, (*Record)(nil), nil, map[string]string{"SECRET": "SECRET"}},
		Generic: Box[Label]{"label"}, Hook: func() { panic("source method") },
		Pipe: make(chan string), Full: "SECRET", Approval: &flag, Number: &n, Account: "bad",
	}
	e.Literal.Value = 6
	v := e.Lens()
	if calls != 2 || !slices.Equal(v.Names, []string{"C***É", hidden, hidden, hidden, "A***N"}) || v.HasOptional() {
		t.Fatalf("chain results %v, %d calls", v.Names, calls)
	}
	if !slices.Equal(v.Text, []string{"***é", hidden, "***"}) || v.Safe != "***ef" || v.Encoded != "b2s=" || v.Never != "***" {
		t.Errorf("byte conversions %v %q %q %q", v.Text, v.Safe, v.Encoded, v.Never)
	}
	if !v.HasLapsed() || v.Lapsed != 0 || v.Created != "2025-12-31T23:00:00Z" || v.Codepoints != 4 || !v.Empty || v.HasAbsent() || !v.Approval || !slices.Equal(v.Flags, []bool{false, true}) {
		t.Error("length, presence or time conversion")
	}
	if v.List[0][0] != nil || v.List[0][1].Email != hidden || v.List[1] == nil || v.Generic.Item != "label" || v.Literal.Value != 6 {
		t.Error("struct projections")
	}
	if v.ByMail[0].Key != hidden || v.ByMail[0].Value != hidden || v.Keys[0] != "a***d" || v.Values[0].Email != hidden || v.Hide[0].Key != "***" || v.Hide[0].Value != hidden {
		t.Error("key and value projections")
	}
	if v.Dynamic[0].(RecordView).Email != "a***@example.com" || v.Dynamic[1].(RecordView).Email != hidden || v.Dynamic[2] != nil || v.Dynamic[3] != nil || v.Dynamic[4] != hidden {
		t.Errorf("dynamic cases %v", v.Dynamic)
	}
	if v.Hook != hidden || v.Pipe != hidden || v.Pointer != hidden || v.Full != hidden {
		t.Error("redaction")
	}

	audit := e.LensAudit()
	if v.Account != "bad" || audit.Account != hidden || audit.List[0][1].Email != hidden ||
		audit.Dynamic[1].(RecordAuditView).Email != hidden || audit.Dynamic[4] != hidden {
		t.Errorf("audit redaction %+v", audit)
	}
	e.Original[0] = 'x'
	e.Indexed["public"][0] = "SECRET"
	first.Email = "other@example.com"
	n = 42
	if string(v.Original) != "ok" || v.Indexed["public"][0] != "label" || v.Child.Email != "a***@example.com" || *v.Number != 4 {
		t.Error("source mutation visible")
	}
	b, err := json.Marshal(v)
	var log bytes.Buffer
	slog.New(slog.NewJSONHandler(&log, nil)).Info("example", v.Slog("view"))
	if err != nil || bytes.Contains(b, []byte("SECRET")) || !bytes.Contains(b, []byte(`"ms":0`)) || strings.Contains(log.String(), "SECRET") || !strings.Contains(log.String(), `"ms":0`) || calls != 2 {
		t.Errorf("serialization %s, %v, %s, %d calls", b, err, log.String(), calls)
	}
}

func TestNilAndEmpty(t *testing.T) {
	var e *Event
	v := e.Lens()
	if !v.IsNil() || v.HasLapsed() {
		t.Fatal("nil root")
	}
	e = &Event{}
	v = e.Lens()
	if v.IsNil() || v.HasLapsed() || v.Child != nil || v.Original != nil || v.ByMail != nil || v.Indexed != nil || v.Empty || v.Approval {
		t.Fatal("zero projection")
	}
	e.ByMail = map[string]string{"alice@example.com": "one", "anna@example.com": "two"}
	e.Indexed = map[Label][]Label{}
	v = e.Lens()
	if len(v.ByMail) != 2 || v.ByMail[0].Key != v.ByMail[1].Key || v.Indexed == nil {
		t.Errorf("map shape %+v", v.ByMail)
	}
}

func TestChainParameters(t *testing.T) {
	buf := [3]byte{'g', 'o', '!'}
	v := (&Encodings{Encoded: buf, Bytes: buf, Title: buf, Labels: [][]string{{"", "next"}}}).Lens()
	if v.Encoded != "676f21" || v.Bytes != "Z28h" || v.Title != "go!" || v.Labels[0][0] != "[REDACTED]" || v.Labels[0][1] != "next" {
		t.Errorf("chain results %+v", v)
	}
}
