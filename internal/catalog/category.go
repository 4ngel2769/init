package catalog

import "strings"

// Category groups applications in the picker. The picker draws one header per
// category and colours every app name by its group, so a colour always means
// the same thing.
type Category string

const (
	CategoryWeb      Category = "web"
	CategoryComms    Category = "comms"
	CategoryDev      Category = "dev"
	CategoryAI       Category = "ai"
	CategoryEditor   Category = "editor"
	CategoryMedia    Category = "media"
	CategoryGaming   Category = "gaming"
	CategorySecurity Category = "security"
	CategoryOSINT    Category = "osint"
	CategoryStore    Category = "store"
	CategoryUtil     Category = "util"
)

// CategoryInfo is how one category is presented.
type CategoryInfo struct {
	ID    Category
	Label string
	Color string // palette name from internal/theme
}

// categoryList is the display order. Utilities come last because they are the
// fallback for entries that do not name a category.
var categoryList = []CategoryInfo{
	{CategoryWeb, "Browsers & web", "orange"},
	{CategoryComms, "Communication", "peach"},
	{CategoryDev, "Development", "lime"},
	{CategoryAI, "Artificial intelligence", "blurple"},
	{CategoryEditor, "Code editors", "lightblue"},
	{CategoryMedia, "Media", "purple"},
	{CategoryGaming, "Gaming", "pink"},
	{CategorySecurity, "Security", "yellow"},
	{CategoryOSINT, "OSINT / Labs", "red"},
	{CategoryStore, "App stores", "notice"},
	{CategoryUtil, "Utilities", "blue"},
}

// Categories returns the display order as a copy.
func Categories() []CategoryInfo {
	out := make([]CategoryInfo, len(categoryList))
	copy(out, categoryList)
	return out
}

// CategoryOrder returns just the category ids in display order.
func CategoryOrder() []Category {
	out := make([]Category, len(categoryList))
	for i, c := range categoryList {
		out[i] = c.ID
	}
	return out
}

// ValidCategory reports whether name is a known category. An empty name is
// valid: it means "use the default", which is utilities.
func ValidCategory(name string) bool {
	if name == "" {
		return true
	}
	for _, c := range categoryList {
		if string(c.ID) == name {
			return true
		}
	}
	return false
}

// CategoryFor normalizes a catalog value. Unknown or empty names fall back to
// utilities so a user catalog entry can never make the picker unrenderable.
func CategoryFor(name string) Category {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, c := range categoryList {
		if string(c.ID) == name {
			return c.ID
		}
	}
	return CategoryUtil
}

// CategoryRank is the sort position of a category.
func CategoryRank(c Category) int {
	for i, info := range categoryList {
		if info.ID == c {
			return i
		}
	}
	return len(categoryList) - 1
}

// CategoryInfoFor returns the presentation for a category, defaulting to
// utilities.
func CategoryInfoFor(c Category) CategoryInfo {
	for _, info := range categoryList {
		if info.ID == c {
			return info
		}
	}
	return categoryList[len(categoryList)-1]
}

// CategoryColor returns the palette colour name for a category.
func CategoryColor(c Category) string {
	return CategoryInfoFor(c).Color
}
