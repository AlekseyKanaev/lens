// Command basic writes a masked request as JSON.
package main

import (
	"fmt"
	"log"
)

//go:generate go run ../../cmd/lensgen

//lens:generate
type Request struct {
	ID      int64  `json:"id" lens-all:"show"`
	Email   string `json:"email" lens:"mask=email"`
	Token   string `lens-all:"-"`
	Payload []byte `lens-all:"len,name=payload_bytes,omitempty"`
}

func main() {
	req := Request{ID: 7, Email: "alice@example.com", Token: "private-token"}
	data, err := req.Lens().JSON()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(data))
}
