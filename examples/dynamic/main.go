// Command dynamic restricts an interface field to explicitly allowed types.
package main

import (
	"encoding/json"
	"log"
	"os"
)

//go:generate go run ../../cmd/lensgen

type DeliveryBatch struct {
	Destination any `json:"destination" lens:"show"`
}

type Address struct {
	Country string `json:"country" lens:"show"`
	Street  string `lens:"-"`
}

// PickupPoint has its own projection. The list in lens.json still excludes
// this type from DeliveryBatch.Destination.
type PickupPoint struct {
	Code       string `json:"code" lens:"show"`
	AccessCode string `lens:"-"`
}

func main() {
	stops := []any{
		Address{Country: "DE", Street: "Example Street 1"},
		&Address{Country: "FR", Street: "Example Street 2"},
		PickupPoint{Code: "P42", AccessCode: "1234"},
	}
	enc := json.NewEncoder(os.Stdout)
	for _, stop := range stops {
		batch := DeliveryBatch{Destination: stop}
		if err := enc.Encode(batch.Lens()); err != nil {
			log.Fatal(err)
		}
	}
}
