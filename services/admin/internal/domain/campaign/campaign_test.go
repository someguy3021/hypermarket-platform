// Unit tests for the campaigns domain: input validation, the activity
// window and the half-up rounding of DiscountedPrice.
package campaign

import (
	"errors"
	"testing"
	"time"
)

func TestValidate(t *testing.T) {
	now := time.Now()
	start := now.Add(-time.Hour)
	end := now.Add(time.Hour)

	if err := Validate("Скидка", 15, []string{"SKU-A"}, &start, &end); err != nil {
		t.Fatalf("valid campaign rejected: %v", err)
	}
	// Open windows (nils) are allowed.
	if err := Validate("Скидка", 15, []string{"SKU-A"}, nil, nil); err != nil {
		t.Fatalf("open window rejected: %v", err)
	}

	cases := []struct {
		name  string
		check func() error
	}{
		{"empty name", func() error { return Validate("   ", 15, []string{"SKU-A"}, nil, nil) }},
		{"name over 100 runes", func() error { return Validate(string(make([]rune, 101)), 15, []string{"SKU-A"}, nil, nil) }},
		{"discount 0", func() error { return Validate("N", 0, []string{"SKU-A"}, nil, nil) }},
		{"discount 100", func() error { return Validate("N", 100, []string{"SKU-A"}, nil, nil) }},
		{"no skus", func() error { return Validate("N", 15, nil, nil, nil) }},
		{"empty sku in list", func() error { return Validate("N", 15, []string{"SKU-A", " "}, nil, nil) }},
		{"ends before starts", func() error { return Validate("N", 15, []string{"SKU-A"}, &end, &start) }},
	}
	for _, tc := range cases {
		if err := tc.check(); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: want ErrInvalid, got %v", tc.name, err)
		}
	}
}

func TestIsActiveNow(t *testing.T) {
	now := time.Now()
	start := now.Add(-time.Hour)
	end := now.Add(time.Hour)

	inactive := Campaign{Active: false, StartsAt: &start, EndsAt: &end}
	if inactive.IsActiveNow(now) {
		t.Fatal("inactive campaign must not be active")
	}
	active := Campaign{Active: true, StartsAt: &start, EndsAt: &end}
	if !active.IsActiveNow(now) {
		t.Fatal("active campaign inside the window must be active")
	}
	if active.IsActiveNow(start.Add(-time.Second)) || active.IsActiveNow(end.Add(time.Second)) {
		t.Fatal("window bounds must be exclusive")
	}
	open := Campaign{Active: true}
	if !open.IsActiveNow(now.Add(-24 * time.Hour)) {
		t.Fatal("nil windows mean always active")
	}
}

func TestDiscountedPriceRounding(t *testing.T) {
	c := Campaign{DiscountPercent: 10}

	if got := c.DiscountedPrice(1990); got != 1791 { // 199 discount, exact
		t.Fatalf("10%% of 1990: want 1791, got %d", got)
	}
	// 1995 * 10% = 199.5 → round half up (in the customer's favour): 200 off.
	if got := c.DiscountedPrice(1995); got != 1795 {
		t.Fatalf("10%% of 1995: want 1795 (half up), got %d", got)
	}

	half := Campaign{DiscountPercent: 50}
	// 101 * 50% = 50.5 → 51 off → 50.
	if got := half.DiscountedPrice(101); got != 50 {
		t.Fatalf("50%% of 101: want 50 (half up), got %d", got)
	}
	// 100 * 50% = 50 off exactly.
	if got := half.DiscountedPrice(100); got != 50 {
		t.Fatalf("50%% of 100: want 50, got %d", got)
	}
}
