package util

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/shopspring/decimal"
)

var (
	ErrUnsupportedCurrency = errors.New("unsupported currency")
	ErrInvalidAmountFormat = errors.New("invalid decimal amount format")
	ErrNonPositiveAmount   = errors.New("amount must be greater than zero")
)

var currencyExponents = map[string]int32{
	"JPY": 0,
	"KRW": 0,
	"USD": 2,
	"EUR": 2,
	"GBP": 2,
	"KES": 2,
	"BHD": 3,
	"KWD": 3,
}

var amountPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

func CurrencyExponent(currency string) (int32, error) {
	code := strings.ToUpper(strings.TrimSpace(currency))
	exp, ok := currencyExponents[code]
	if !ok {
		return 0, fmt.Errorf("%w: %s", ErrUnsupportedCurrency, currency)
	}
	return exp, nil
}

func DecimalToMinorUnits(amountStr string, currency string) (int64, error) {
	exp, err := CurrencyExponent(currency)
	if err != nil {
		return 0, err
	}

	trimmed := strings.TrimSpace(amountStr)
	if !amountPattern.MatchString(trimmed) {
		return 0, ErrInvalidAmountFormat
	}

	if parts := strings.SplitN(trimmed, ".", 2); len(parts) == 2 {
		if int32(len(parts[1])) > exp {
			return 0, fmt.Errorf("%w: exceeds %d decimal places for %s", ErrInvalidAmountFormat, exp, currency)
		}
	}

	dec, err := decimal.NewFromString(trimmed)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInvalidAmountFormat, err)
	}

	if !dec.IsPositive() {
		return 0, ErrNonPositiveAmount
	}

	scaled := dec.Shift(exp)
	if !scaled.IsInteger() {
		return 0, ErrInvalidAmountFormat
	}

	return scaled.IntPart(), nil
}

func MinorUnitsToDecimal(minorUnits int64, currency string) (string, error) {
	exp, err := CurrencyExponent(currency)
	if err != nil {
		return "", err
	}
	return decimal.NewFromInt(minorUnits).Shift(-exp).StringFixed(exp), nil
}
