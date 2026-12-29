package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Theme 只提供品牌名和预设配色，不接受客户端传入的样式、页面片段或外部资源地址。
type Theme struct {
	Brand   string `json:"brand,omitempty"`
	Palette string `json:"palette"`
}

func (t Theme) Normalize() Theme {
	t.Brand = strings.TrimSpace(t.Brand)
	// 品牌名按字符数限制长度，含控制字符或超长时仅清空名称，配色单独校验。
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
