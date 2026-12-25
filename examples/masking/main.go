// Command masking shows how much of each string a Lens mask reveals.
package main

import (
	"encoding/json"
	"log"
	"os"
)

//go:generate go run ../../cmd/lensgen

//lens:generate
type Payment struct {
	Token     string `json:"token" lens:"mask"`
	Reference string `json:"reference" lens:"mask=2"`
	Card      string `json:"card" lens:"mask=0,4"`
	Name      string `json:"name" lens:"mask=1"`
}

func main() {
	payment := Payment{
		Token:     "private-token",
		Reference: "AB123456YZ",
		Card:      "0000000000001234",
		Name:      "Élodie雪", // Counts are Unicode code points.
	}
	if err := json.NewEncoder(os.Stdout).Encode(payment.Lens()); err != nil {
		log.Fatal(err)
	}
}
