// Command nested projects an order and its shipping address in two views.
package main

import (
	"encoding/json"
	"log"
	"os"
)

//go:generate go run ../../cmd/lensgen

//lens:generate
type Order struct {
	ID       int      `json:"id" lens-all:"show"`
	Shipping *Address `json:"ship_to" lens-all:"show,omitempty"`
}

// The child uses the same view as its parent. Only audit includes the city.
type Address struct {
	Country string `json:"country" lens-all:"show"`
	City    string `json:"city" lens:"-" lens-audit:"show"`
	Street  string `lens-all:"-"`
}

func main() {
	order := Order{
		ID:       42,
		Shipping: &Address{Country: "DE", City: "Berlin", Street: "Example Street 1"},
	}
	enc := json.NewEncoder(os.Stdout)
	if err := enc.Encode(order.Lens()); err != nil {
		log.Fatal(err)
	}
	if err := enc.Encode(order.LensAudit()); err != nil {
		log.Fatal(err)
	}
}
