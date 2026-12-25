package fixtures

// Order uses show for scalars, pointers and slices. The parent selects the
// branch and each child selects its fields for the same projection.
type Order struct {
	ID       int64    `json:"id" lens-all:"show"`
	Shipping *Address `lens-all:"show,name=ship_to,omitempty" lens-debug:"-"`
	Items    []Item   `lens:"len,name=item_count" lens-audit:"show,name=items"`
}

type Address struct {
	Country string `json:"country" lens-all:"show"`
	City    string `json:"city" lens:"-" lens-audit:"show" lens-debug:"-"`
	Street  string `lens-all:"-"`
}

type Item struct {
	SKU      string `json:"sku" lens-audit:"show"`
	UnitCost int64
}

// Shipment uses the configured output layout for embedded fields.
type Shipment struct {
	ID      int64 `json:"id" lens:"show"`
	Address `lens:"show"`
}

// DeliveryBatch projects a dynamic destination. The map contributes only a
// count, so its keys and values stay private.
type DeliveryBatch struct {
	Destination any                `lens-all:"show,name=destination"`
	ByEmail     map[string]Address `lens-all:"len,name=recipient_count"`
}

// PickupPoint has its own projection in both dynamic examples. Only normal
// mode selects it for DeliveryBatch.Destination in these configurations.
type PickupPoint struct {
	Code       string `json:"code" lens-all:"show"`
	AccessCode string `lens-all:"-"`
}

// Employee has a recursive source type. The projection stops at Manager.
type Employee struct {
	ID      int64     `json:"id" lens:"show"`
	Manager *Employee `lens:"present,name=has_manager"`
}
