package agentkit

import (
	"context"
	"fmt"
	"strings"
)

// Order is what place_order hands to your database code.
type Order struct {
	ChatID   string
	Product  string
	Quantity int
	Name     string
	Phone    string
	Address  string
	Note     string
}

// OrderStore is the only part you write for your own database.
type OrderStore interface {
	CreateOrder(ctx context.Context, o Order) (orderID string, err error)
}

// PlaceOrderTool is a ready tool: the AI collects the fields, the customer
// confirms with YES, then plain code calls your OrderStore. Use it as a pattern
// for other tools (check_stock, track_order...).
func PlaceOrderTool(store OrderStore) Tool {
	return Tool{
		Name:        "place_order",
		Description: "Place an order once the customer has clearly said what they want and given name, phone and address.",
		Confirm:     true,
		Params: []Param{
			{Name: "product", Type: String, Description: "product name", Required: true},
			{Name: "quantity", Type: Integer, Description: "how many", Required: true},
			{Name: "name", Type: String, Description: "customer name", Required: true},
			{Name: "phone", Type: String, Description: "customer phone", Required: true},
			{Name: "address", Type: String, Description: "delivery address", Required: true},
			{Name: "note", Type: String, Description: "extra request"},
		},
		Summary: func(c Call) string {
			return fmt.Sprintf("Order: %v x %v for %v, phone %v, deliver to %v.", c.Args["quantity"], c.Args["product"], c.Args["name"], c.Args["phone"], c.Args["address"])
		},
		Run: func(ctx context.Context, c Call) (string, error) {
			q, _ := c.Args["quantity"].(int)
			if q < 1 || q > 100 {
				return "", fmt.Errorf("quantity must be between 1 and 100")
			}
			s := func(k string) string { v, _ := c.Args[k].(string); return strings.TrimSpace(v) }
			id, err := store.CreateOrder(ctx, Order{ChatID: c.ChatID, Product: s("product"), Quantity: q,
				Name: s("name"), Phone: s("phone"), Address: s("address"), Note: s("note")})
			if err != nil {
				return "", err
			}
			return "Your order is placed. Order number: " + id + ". Thank you!", nil
		},
	}
}
