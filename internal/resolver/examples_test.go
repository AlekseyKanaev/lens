package resolver

import (
	"go/constant"
	"slices"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/config"
	"github.com/AlekseyKanaev/lens/internal/loader"
)

// Exercise the fixture models, including imported time types and
// unexported formatters. None of the fixture functions run during analysis.
func TestExamplePackage(t *testing.T) {
	const dir = "../fixtures"
	names := []string{"Export", "AccountDirectory", "Contact", "Submission", "Order", "ByteFields", "RecipientBatch", "DeliveryBatch", "Address", "PickupPoint", "Shipment", "ContactIndex", "Employee", "PublicBytes", "AccountEvent", "Masks"}
	views := []string{"audit", "debug"}
	cfg, err := config.Load(dir, "", config.Overrides{Types: &names, Views: &views})
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := loader.Load(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Resolve(pkg, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Roots) != 3*len(names) {
		t.Fatal("missing root projections")
	}
	var date, destination bool
	for _, v := range p.Roots {
		if v.Projection != "audit" {
			continue
		}
		for _, f := range v.Fields {
			switch v.Path + "." + f.Source.Name() {
			case "Export.CreatedAt":
				step := f.Value.Steps[0]
				date = step.Function.Name() == "formatDate" && constant.StringVal(step.Args[0]) == "Jan 2, 2006"
			case "DeliveryBatch.Destination":
				destination = slices.Contains(caseNames(f.Value), "PickupPoint")
			}
		}
	}
	if !date || !destination {
		t.Fatal("missing custom argument or auto-discovered type")
	}
}
