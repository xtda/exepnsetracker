package repository

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestNormalizePackage(t *testing.T) {
	tests := []struct {
		quantity              string
		unit, canonical, want string
	}{{"1", "kg", "g", "1000"}, {"1.5", "l", "ml", "1500"}, {"12", "unit", "unit", "12"}}
	for _, test := range tests {
		quantity, _ := decimal.NewFromString(test.quantity)
		got, err := NormalizePackage(quantity, test.unit, test.canonical)
		if err != nil {
			t.Fatal(err)
		}
		if got.String() != test.want {
			t.Errorf("%s %s -> %s = %s", test.quantity, test.unit, test.canonical, got)
		}
	}
	if _, err := NormalizePackage(decimal.NewFromInt(1), "kg", "ml"); err == nil {
		t.Fatal("expected incompatible-unit error")
	}
}
