package partners

import (
	"math/big"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFormatCents(t *testing.T) {
	require.Equal(t, "0.00", formatCents(0))
	require.Equal(t, "12.05", formatCents(1205))
	require.Equal(t, "-0.50", formatCents(-50))
	require.Equal(t, "-27.50", formatCents(-2750))
	require.Equal(t, "-500.00", formatCents(-50000))
}

func TestRoundHalfUpCents(t *testing.T) {
	parse := func(s string) int64 {
		r, ok := new(big.Rat).SetString(s)
		require.True(t, ok)
		return roundHalfUpCents(r)
	}
	require.Equal(t, int64(0), parse("0.00"))
	require.Equal(t, int64(101), parse("1.005"))
	require.Equal(t, int64(-50), parse("-0.50"))
	require.Equal(t, int64(-2750), parse("-27.50"))
	require.Equal(t, int64(-50000), parse("-500.00"))
	require.Equal(t, int64(-101), parse("-1.005"))
}
