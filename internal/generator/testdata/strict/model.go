package fixture

type Shipment struct {
	Stop any `lens-all:"show,name=stop"`
}

type Address struct {
	City    string `lens:"-" lens-audit:"show"`
	Country string `lens-all:"show"`
	Street  string `lens-all:"-"`
}

type Pickup struct {
	Code string `lens-all:"show"`
}

func (Pickup) String() string               { panic("unknown value") }
func (Pickup) MarshalJSON() ([]byte, error) { panic("unknown value") }
func (Pickup) Lens() string                 { panic("source method") }
