package fixtures

import (
	"encoding/json"
	"errors"
	"net/url"
	"testing"
)

// Handwritten preview of DeliveryBatch.Destination in the audit view.
type addressAuditPreview struct {
	Country string `json:"country"`
	City    string `json:"city"`
}

type pickupPointAuditPreview struct {
	Code string `json:"code"`
}

// Normal mode discovers both local audit projections, including their pointers.
func previewDestinationAudit(value any) any {
	switch v := value.(type) {
	case nil:
		return nil
	case Address:
		return addressAuditPreview{Country: v.Country, City: v.City}
	case *Address:
		if v == nil {
			return nil
		}
		return addressAuditPreview{Country: v.Country, City: v.City}
	case PickupPoint:
		return pickupPointAuditPreview{Code: v.Code}
	case *PickupPoint:
		if v == nil {
			return nil
		}
		return pickupPointAuditPreview{Code: v.Code}
	default:
		return redacted
	}
}

// Mirror dynamic.strict.json. A local projection alone cannot authorize a type.
func previewStrictDestinationAudit(value any) any {
	switch value.(type) {
	case nil, Address, *Address:
		return previewDestinationAudit(value)
	default:
		return redacted
	}
}

// A method with a familiar name is insufficient to select a projection.
type unreviewedDestination struct{}

func (unreviewedDestination) LensAudit() addressAuditPreview { panic("unexpected LensAudit call") }
func (unreviewedDestination) MarshalJSON() ([]byte, error)   { panic("unexpected MarshalJSON call") }

func TestDynamicPreview(t *testing.T) {
	address := Address{Country: "DE", City: "Berlin", Street: "private"}
	point := PickupPoint{Code: "P42", AccessCode: "private"}
	cycle := &DeliveryBatch{}
	cycle.Destination = cycle
	const (
		empty   = "null"
		berlin  = `{"country":"DE","city":"Berlin"}`
		pickup  = `{"code":"P42"}`
		blocked = `"[REDACTED]"`
	)

	for _, tc := range []struct {
		name           string
		in             any
		normal, strict string
	}{
		{"nil", nil, empty, empty},
		{"typed nil", (*Address)(nil), empty, empty},
		{"address", address, berlin, berlin},
		{"address pointer", &address, berlin, berlin},
		{"pickup point", point, pickup, blocked},
		{"pickup point pointer", &point, pickup, blocked},
		{"enclosing value", DeliveryBatch{}, blocked, blocked},
		{"self reference", cycle, blocked, blocked},
		{"unknown URL", url.URL{RawQuery: "token=private"}, blocked, blocked},
		{"unknown string", "private", blocked, blocked},
		{"error", errors.New("private"), blocked, blocked},
		{"unexpected methods", unreviewedDestination{}, blocked, blocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			batch := DeliveryBatch{Destination: tc.in}
			check := func(mode, want string, project func(any) any) {
				t.Helper()
				data, err := json.Marshal(project(batch.Destination))
				if err != nil || string(data) != want {
					t.Errorf("%s mode returned an unexpected projection", mode)
				}
			}
			check("normal", tc.normal, previewDestinationAudit)
			check("strict", tc.strict, previewStrictDestinationAudit)
		})
	}
}
