package fixtures

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
)

// This handwritten preview redacts each failing account independently.
type Payment struct {
	ID       int      `json:"id" lens:"show"`
	Accounts []string `json:"accounts" lens:"[]@maskAccount=2"`
}

type PaymentView struct {
	ID       int      `json:"id"`
	Accounts []string `json:"accounts"`
}

func (v PaymentView) LogValue() slog.Value {
	return slog.GroupValue(slog.Int("id", v.ID), slog.Any("accounts", v.Accounts))
}

func (v PaymentView) JSON() ([]byte, error) { return json.Marshal(v) }

func (v PaymentView) Slog(key ...string) slog.Attr {
	name := "payment"
	if len(key) > 0 {
		name = key[0]
	}
	return slog.Any(name, v)
}

func (p Payment) Lens() PaymentView {
	return p.project(maskAccount)
}

// Passing the mask explicitly lets the test simulate a faulty application rule.
func (p Payment) project(mask func(string, int) (string, error)) PaymentView {
	view := PaymentView{ID: p.ID}
	if p.Accounts == nil {
		return view
	}
	view.Accounts = make([]string, len(p.Accounts))
	for i, account := range p.Accounts {
		view.Accounts[i] = projectAccount(account, mask)
	}
	return view
}

func projectAccount(account string, mask func(string, int) (string, error)) (value string) {
	defer func() {
		if recover() != nil {
			value = redacted
		}
	}()
	value, err := mask(account, 2)
	if err != nil {
		return redacted
	}
	return value
}

func TestLoggingPreview(t *testing.T) {
	const private = "private-input"
	payment := Payment{ID: 42, Accounts: []string{"AC-12345678", private, "AC-87654321"}}
	view := payment.Lens()
	if payment.Accounts[1] != private {
		t.Fatal("projecting a payment changed the source")
	}

	data, err := view.JSON()
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"id":42,"accounts":["AC-***78","[REDACTED]","AC-***21"]}`
	if string(data) != want {
		t.Fatal("JSON did not preserve the detached masks and the redacted position")
	}

	var structured, plain bytes.Buffer
	slog.New(slog.NewJSONHandler(&structured, nil)).Info("payment", view.Slog("event"))
	slog.New(slog.NewTextHandler(&plain, nil)).Info("payment", view.Slog("event"))
	var record struct{ Event json.RawMessage }
	if err := json.Unmarshal(structured.Bytes(), &record); err != nil || string(record.Event) != want {
		t.Fatal("slog JSON event differs from the projected JSON")
	}
	if !strings.Contains(plain.String(), "event.id=42") ||
		!strings.Contains(plain.String(), `event.accounts="[AC-***78 [REDACTED] AC-***21]"`) {
		t.Fatal("slog text is missing a projected attribute or the redaction marker")
	}
	for _, out := range []string{structured.String(), plain.String(), fmt.Sprintf("%+v", view), fmt.Sprintf("%#v", view)} {
		if strings.Contains(out, private) || strings.Contains(out, "12345678") || strings.Contains(out, "87654321") {
			t.Fatal("a source value reached the output")
		}
	}
	t.Logf("JSON event %s", record.Event)
	t.Logf("slog text %s", plain.String())

	for _, failure := range []string{"error", "panic"} {
		t.Run(failure, func(t *testing.T) {
			faultyMask := func(s string, last int) (string, error) {
				if s != private {
					return maskAccount(s, last)
				}
				if failure == "panic" {
					panic(s)
				}
				return s, errors.New(s)
			}
			got := payment.project(faultyMask)
			if !slices.Equal(got.Accounts, view.Accounts) {
				t.Fatal("a faulty transform changed the expected redaction or its neighbors")
			}
		})
	}

	payment.Accounts[0] = "changed"
	if view.Accounts[0] != "AC-***78" {
		t.Fatal("changing the source changed a completed projection")
	}
}
