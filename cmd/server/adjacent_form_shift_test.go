package main

import "testing"

func TestAdjacentFormShiftCategoryLabels(t *testing.T) {
	for _, lang := range []string{"en", "id"} {
		if categoryDisplayLabel("adjacent_form_shift", lang) == "adjacent_form_shift" || categoryDescription("adjacent_form_shift", lang) == "" {
			t.Fatalf("missing category label or description for %s", lang)
		}
	}
}
