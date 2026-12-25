package fixture

import "testing"

func TestStrictFunctions(t *testing.T) {
	check := func(stop any, want string) {
		t.Helper()
		b := Shipment{Stop: stop}
		view := LensShipmentAudit(&b)
		data, err := view.JSON()
		if err != nil || string(data) != want {
			t.Fatalf("got %s, %v, want %s", data, err, want)
		}
		if key := view.Slog().Key; key != "shipment" {
			t.Errorf("audit key %q", key)
		}
	}
	a := Address{Country: "DE", City: "Berlin", Street: "private"}
	check(a, `{"stop":{"City":"Berlin","Country":"DE"}}`)
	check(&a, `{"stop":{"City":"Berlin","Country":"DE"}}`)
	check((*Address)(nil), `{"stop":null}`)
	check(Pickup{Code: "private"}, `{"stop":"[REDACTED]"}`)
	if v := LensShipment(&Shipment{Stop: a}); v.Stop.(AddressView).Country != "DE" {
		t.Fatal("default view")
	}
	if v := LensShipmentAudit(nil); !v.IsNil() {
		t.Fatal("nil root")
	}
}
