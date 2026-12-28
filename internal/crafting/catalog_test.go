package crafting

import "testing"

func TestExcludeBlueExtract(t *testing.T) {
	inventory := map[string]int64{"blue_extract": 1}
	base, err := Calculate("purple_potion", 1, inventory)
	if err != nil {
		t.Fatal(err)
	}
	excluded, err := CalculateWithExclusions("purple_potion", 1, inventory, map[string]bool{"/blue_extract": true})
	if err != nil {
		t.Fatal(err)
	}
	missing := func(c Calculation, item string) int64 {
		for _, r := range c.BaseMaterials {
			if r.Item == item {
				return r.Missing
			}
		}
		return 0
	}
	if missing(excluded, "blue_extract") != 2 || missing(base, "blueberry")-missing(excluded, "blueberry") != 100 || missing(base, "royal_jelly")-missing(excluded, "royal_jelly") != 20 || missing(excluded, "royal_jelly") == 0 {
		t.Fatalf("unexpected breakdown: %+v", excluded.BaseMaterials)
	}
	if inventory["blue_extract"] != 1 {
		t.Fatal("inventory changed")
	}
}
func TestExcludeOnlyOneBranch(t *testing.T) {
	c, err := CalculateWithExclusions("tide_popper", 1, map[string]int64{"blue_extract": 1500}, map[string]bool{"/super_smoothie/purple_potion/blue_extract": true})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range c.BaseMaterials {
		if r.Item == "blue_extract" && r.Missing == r.Required && r.Missing > 0 {
			return
		}
	}
	t.Fatalf("previously consumed extracts must not be used twice: %+v", c.BaseMaterials)
}
