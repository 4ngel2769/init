package catalog

import "testing"

func TestCategoryDisplayOrder(t *testing.T) {
	want := []Category{
		CategoryWeb,
		CategoryComms,
		CategoryDev,
		CategoryAI,
		CategoryEditor,
		CategoryMedia,
		CategoryGaming,
		CategorySecurity,
		CategoryOSINT,
		CategoryStore,
		CategoryUtil,
	}
	got := Categories()
	if len(got) != len(want) {
		t.Fatalf("got %d categories, want %d", len(got), len(want))
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("category %d = %q, want %q", i, got[i].ID, id)
		}
		if got[i].Label == "" || got[i].Color == "" {
			t.Fatalf("category %q needs a label and colour", id)
		}
	}
}

func TestCategoryForFallsBackToUtilities(t *testing.T) {
	cases := map[string]Category{
		"":          CategoryUtil,
		"unknown":   CategoryUtil,
		"WEB":       CategoryWeb,
		"  Dev ":    CategoryDev,
		"gaming":    CategoryGaming,
		"security ": CategorySecurity,
	}
	for in, want := range cases {
		if got := CategoryFor(in); got != want {
			t.Fatalf("CategoryFor(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidCategory(t *testing.T) {
	if !ValidCategory("") {
		t.Fatal("empty category means default and must be valid")
	}
	for _, c := range CategoryOrder() {
		if !ValidCategory(string(c)) {
			t.Fatalf("%q should be valid", c)
		}
	}
	if ValidCategory("nope") {
		t.Fatal("unknown category should be rejected")
	}
}

func TestCategoryColoursAreDistinct(t *testing.T) {
	seen := map[string]Category{}
	for _, c := range Categories() {
		if prev, ok := seen[c.Color]; ok {
			t.Fatalf("%q and %q share colour %q", prev, c.ID, c.Color)
		}
		seen[c.Color] = c.ID
	}
}

func TestNativeForGroupsByCategoryThenName(t *testing.T) {
	cat := Catalog{Native: []NativeApp{
		{ID: "z", Name: "Zed", Category: "web", Packages: map[string]string{"apt": "z"}},
		{ID: "a", Name: "alpha", Category: "dev", Packages: map[string]string{"apt": "a"}},
		{ID: "b", Name: "Beta", Category: "web", Packages: map[string]string{"apt": "b"}},
		{ID: "u", Name: "Utility", Packages: map[string]string{"apt": "u"}},
	}}
	got := cat.NativeFor(Target{PM: "apt", Distro: "debian", Family: "debian"})
	want := []string{"b", "z", "a", "u"} // web (name order), dev, then default util
	if len(got) != len(want) {
		t.Fatalf("got %d apps, want %d", len(got), len(want))
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("position %d = %q, want %q", i, got[i].ID, id)
		}
	}
}

func TestThirdPartySortedGroupsByCategory(t *testing.T) {
	cat := Catalog{ThirdParty: []ThirdParty{
		{ID: "g", Name: "Game", Category: "gaming"},
		{ID: "w", Name: "Web", Category: "web"},
		{ID: "d", Name: "Dev", Category: "dev"},
	}}
	got := cat.ThirdPartySorted()
	want := []string{"w", "d", "g"}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("position %d = %q, want %q", i, got[i].ID, id)
		}
	}
}
