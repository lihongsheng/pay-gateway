package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Theme has no client-provided CSS, HTML or remote resource URLs.
type Theme struct {
	Brand   string `json:"brand,omitempty"`
	Palette string `json:"palette"`
}

func (t Theme) Normalize() Theme {
	t.Brand = strings.TrimSpace(t.Brand)
	if utf8.RuneCountInString(t.Brand) > 24 || strings.IndexFunc(t.Brand, unicode.IsControl) >= 0 {
		t.Brand = ""
	}
	switch t.Palette {
	case "teal", "plum":
	default:
		t.Palette = "indigo"
	}
	return t
}
