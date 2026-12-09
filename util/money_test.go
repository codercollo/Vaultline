package util

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDecimalMinorConversions(t *testing.T) {
	cents, err := DecimalToMinorUnits("12.50", "USD")
	require.NoError(t, err)
	require.Equal(t, int64(1250), cents)

	formatted, err := MinorUnitsToDecimal(1250, "USD")
	require.NoError(t, err)
	require.Equal(t, "12.50", formatted)

	jpy, err := DecimalToMinorUnits("500", "JPY")
	require.NoError(t, err)
	require.Equal(t, int64(500), jpy)

	bhd, err := DecimalToMinorUnits("1.250", "BHD")
	require.NoError(t, err)
	require.Equal(t, int64(1250), bhd)

	_, err = DecimalToMinorUnits("1.234", "USD")
	require.ErrorIs(t, err, ErrInvalidAmountFormat)

	_, err = DecimalToMinorUnits("1e2", "USD")
	require.ErrorIs(t, err, ErrInvalidAmountFormat)

	_, err = DecimalToMinorUnits("-10.00", "USD")
	require.ErrorIs(t, err, ErrInvalidAmountFormat)

	_, err = DecimalToMinorUnits("0.00", "USD")
	require.ErrorIs(t, err, ErrNonPositiveAmount)
}
