package domain

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestThemeNormalize(t *testing.T) {
	name := strings.Repeat("商", 24)
	for _, tc := range []struct{ input, want Theme }{
		{Theme{" " + name + " ", "plum"}, Theme{name, "plum"}},
		{Theme{name + "家", "teal"}, Theme{"", "teal"}},
		{Theme{"a\nb", "invalid"}, Theme{"", "indigo"}},
	} {
		require.Equal(t, tc.want, tc.input.Normalize())
	}
}
