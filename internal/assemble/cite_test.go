package assemble

import (
	"slices"
	"testing"
)

func TestCitations(t *testing.T) {
	v, inv := Citations("Rotate keys every 90 days [2]. Use the vault CLI [1, 3][2] and see [7]. Not a cite: [x], [ 1 ].", 3)
	if !slices.Equal(v, []int{2, 1, 3}) || !slices.Equal(inv, []int{7}) {
		t.Fatalf("valid %v invalid %v", v, inv)
	}
	if v, inv := Citations("no citations here", 3); v != nil || inv != nil {
		t.Fatalf("%v %v", v, inv)
	}
	if _, inv := Citations("[0]", 3); !slices.Equal(inv, []int{0}) {
		t.Fatalf("[0] must be invalid: %v", inv)
	}
}
