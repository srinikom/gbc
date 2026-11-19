// Package catalog builds the items (values of another package's types).
package catalog

import "example.com/inventory/shop"

func Load() map[string]shop.Item {
	return map[string]shop.Item{
		"A1": {SKU: "A1", Name: "apple", Price: 50, Tags: []string{"fruit", "red"}},
		"B2": {SKU: "B2", Name: "bread", Price: 325, Tags: []string{"bakery"}},
		"C3": {SKU: "C3", Name: "cherry", Price: 1299, Tags: []string{"fruit", "red", "seasonal"}},
	}
}
