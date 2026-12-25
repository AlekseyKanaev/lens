package sample

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"testing"
)

type projection interface {
	JSON() ([]byte, error)
	Slog(...string) slog.Attr
}

func check(t *testing.T, view projection, want string) {
	t.Helper()
	data, err := json.Marshal(view)
	if err != nil || string(data) != want {
		t.Fatalf("JSON: got %s, %v, want %s", data, err, want)
	}
	if direct, err := view.JSON(); err != nil || !bytes.Equal(direct, data) {
		t.Fatalf("JSON() got %s, %v, want %s", direct, err, data)
	}
	var out bytes.Buffer
	slog.New(slog.NewJSONHandler(&out, nil)).Info("test", view.Slog("event"))
	var record struct{ Event json.RawMessage }
	if err := json.Unmarshal(out.Bytes(), &record); err != nil || string(record.Event) != want {
		t.Fatalf("slog: got %s, %v, want event %s", out.String(), err, want)
	}
}

func TestCollectionPoliciesInTextHandler(t *testing.T) {
	n := 3
	item := Record{Ref: &n, Password: "SECRET", ID: 99, Num: math.NaN(), Unknown: "SECRET"}
	valid := Record{Token: "TOKEN", ID: 7, Num: 1.25}
	view := (&Group{
		Direct: &valid,
		Rows:   []Record{item, valid},
		Labels: map[string]Record{"A": item},
		Nodes:  []any{valid, "SECRET"},
		Pairs:  map[int]*Record{1: &item},
	}).Lens()
	const first = `{"number":3,"public":99,"amount":"[REDACTED]","extra":"[REDACTED]"}`
	const second = `{"short":"***","public":7,"amount":1.25}`
	const rows = `[` + first + `,` + second + `]`
	const labels = `{"A":` + first + `}`
	const nodes = `[` + second + `,"[REDACTED]"]`
	const pairs = `[{"key":1,"value":` + first + `}]`
	check(t, view, `{"Direct":`+second+`,"Rows":`+rows+`,"Labels":`+labels+`,"Nodes":`+nodes+`,"Pairs":`+pairs+`}`)
	var out bytes.Buffer
	slog.New(slog.NewTextHandler(&out, nil)).Info("test", "event", view)
	text := out.String()
	if !strings.Contains(text, "event.Direct.public=7 event.Direct.amount=1.25") {
		t.Errorf("missing direct child group in %s", text)
	}
	for name, want := range map[string]string{"Rows": rows, "Labels": labels, "Nodes": nodes, "Pairs": pairs} {
		if !strings.Contains(text, "event."+name+"="+strconv.Quote(want)) {
			t.Errorf("missing projected %s in %s", name, text)
		}
	}
	for _, private := range []string{"SECRET", "TOKEN", "presence:", "Token:", "NaN", "0x"} {
		if strings.Contains(text, private) {
			t.Errorf("unexpected %q in %s", private, text)
		}
	}
	check(t, (&Group{}).Lens(), `{"Rows":null,"Labels":null,"Nodes":null,"Pairs":null}`)
	check(t, (&Group{Rows: []Record{}, Labels: map[string]Record{}, Nodes: []any{}, Pairs: map[int]*Record{}}).Lens(), `{"Rows":[],"Labels":{},"Nodes":[],"Pairs":[]}`)
}

func TestJSONFieldNames(t *testing.T) {
	check(t, (*Simple)(nil).Lens(), `null`)
	check(t, (&Simple{Label: "safe", Secret: "private"}).Lens(), `{"公開_id":"safe","n":0}`)
	// encoding/json would ignore a struct tag containing this key.
	check(t, (&Special{Label: "safe"}).Lens(), `{"💬":"safe"}`)
}

func TestByteElements(t *testing.T) {
	check(t, (&Bytes{}).Lens(), `{"Whole":null,"Elements":null,"Buffers":null,"Rows":null}`)
	rows := [][]byte{nil, {}, {1, 2, 3}}
	view := (&Bytes{Whole: rows[2], Elements: rows[2], Buffers: rows, Rows: rows}).Lens()
	check(t, view, `{"Whole":"AQID","Elements":[1,2,3],"Buffers":[null,"","AQID"],"Rows":[null,[],[1,2,3]]}`)
}

func TestFloatSlices(t *testing.T) {
	view := (&Series{X: []float64{1.25, 2}, Y: []float32{3, 4.5}}).Lens()
	check(t, view, `{"X":[1.25,2],"Y":[3,4.5]}`)
	attrs := view.LogValue().Group()
	if _, ok := attrs[0].Value.Any().([]float64); !ok {
		t.Error("boxed finite float64 slice")
	}
	if _, ok := attrs[1].Value.Any().([]float32); !ok {
		t.Error("boxed finite float32 slice")
	}
	view.X[1] = math.Inf(1)
	view.Y[0] = float32(math.NaN())
	check(t, view, `{"X":[1.25,"[REDACTED]"],"Y":["[REDACTED]",4.5]}`)
	check(t, (&Series{Y: []float32{}}).Lens(), `{"X":null,"Y":[]}`)
}

func TestSparseAttributes(t *testing.T) {
	v := (&Flat{ID: 1, P: 4}).Lens()
	check(t, v, `{"ID":1,"P":4}`)
	attrs := v.LogValue().Group()
	if len(attrs) != 2 || attrs[0].Value.Kind() != slog.KindInt64 || attrs[1].Value.Kind() != slog.KindInt64 {
		t.Errorf("expected two numeric attributes, got %v", attrs)
	}
	check(t, (&Wide{H7: 2, Last: 3}).Lens(), `{"H7":2,"Last":3}`)
	check(t, (&Wide{}).Lens(), `{}`)
	check(t, (*Wide)(nil).Lens(), `null`)
}

func TestInline(t *testing.T) {
	var h *Header
	check(t, h.Lens(), "null")
	h = &Header{}
	check(t, h.Lens(), "{}")
	h.Labels = &Labels{}
	check(t, h.Lens(), "{}")
	h.Title = "sale"
	check(t, h.Lens(), "{\"rate%\":\"sale\"}")
}

func TestNumbers(t *testing.T) {
	finite, invalid := 1.25, math.NaN()
	src := Data{
		Header:  &Header{Labels: &Labels{Title: "sale"}},
		Child:   &Labels{},
		Number:  math.Inf(-1),
		Pair:    complex(3, float32(invalid)),
		Fixed:   [2]float32{float32(math.Inf(1)), 4.5},
		Values:  []*float64{nil, &finite, &invalid},
		Object:  map[string][]float32{"empty": {}, "nil": nil, "nums": {2, float32(invalid)}},
		Entries: map[float64]complex128{math.Inf(1): complex(math.Inf(-1), 7)},
		Keys:    map[float64]string{invalid: "omitted"},
		Items:   map[string]float64{"omitted": math.Inf(1)},
	}
	view := src.Lens()
	if !math.IsInf(view.Number, -1) || !math.IsNaN(*view.Values[2]) {
		t.Fatal("the detached view must keep the original numeric types and values")
	}
	check(t, view, `{"rate%":"sale","Child":{},"Number":"[REDACTED]","Pair":{"real":3,"imag":"[REDACTED]"},"Fixed":["[REDACTED]",4.5],"Values":[null,1.25,"[REDACTED]"],"Object":{"empty":[],"nil":null,"nums":[2,"[REDACTED]"]},"Entries":[{"key":"[REDACTED]","value":{"real":"[REDACTED]","imag":7}}],"Keys":["[REDACTED]"],"Items":["[REDACTED]"]}`)
	check(t, (&Data{}).Lens(), `{"Child":null,"Number":0,"Pair":{"real":0,"imag":0},"Fixed":[0,0],"Values":null,"Object":null,"Entries":null,"Keys":null,"Items":null}`)
}
