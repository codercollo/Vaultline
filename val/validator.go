package val

import (
	"fmt"
	"net/mail"
	"regexp"
	"strconv"
	"strings"

	"github.com/codercollo/vaultline/util"
	"github.com/google/uuid"
)

var (
	isValidUsername = regexp.MustCompile(`^[a-z0-9_]+$`).MatchString
	isValidCurrency = regexp.MustCompile(`^[A-Z]{3}$`).MatchString
)

func ValidateString(value string, minLength int, maxLength int) error {
	n := len(value)
	if n < minLength || n > maxLength {
		return fmt.Errorf("must contain from %d-%d characters", minLength, maxLength)
	}
	return nil
}

func ValidateUsername(value string) error {
	if err := ValidateString(value, 3, 64); err != nil {
		return err
	}
	if !isValidUsername(value) {
		return fmt.Errorf("must contain only lowercase letters, digits, or underscores")
	}
	return nil
}

func ValidatePassword(value string) error {
	return ValidateString(value, 8, 128)
}

func ValidateEmail(value string) error {
	if err := ValidateString(value, 5, 254); err != nil {
		return err
	}
	if _, err := mail.ParseAddress(value); err != nil {
		return fmt.Errorf("is not a valid email address")
	}
	return nil
}

func ValidateRole(value string) error {
	switch value {
	case "", "depositor", "banker":
		return nil
	default:
		return fmt.Errorf("must be depositor or banker")
	}
}

func ValidateCurrency(value string) error {
	upper := strings.ToUpper(strings.TrimSpace(value))
	if !isValidCurrency(upper) {
		return fmt.Errorf("must be a 3-letter ISO 4217 currency code")
	}
	if _, err := util.CurrencyExponent(upper); err != nil {
		return fmt.Errorf("unsupported currency")
	}
	return nil
}

func ValidateAmountString(amountStr string, currency string) (int64, error) {
	minor, err := util.DecimalToMinorUnits(amountStr, currency)
	if err != nil {
		return 0, err
	}
	return minor, nil
}

func ValidateUUID(value string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(value))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, fmt.Errorf("must be a valid non-zero UUID")
	}
	return id, nil
}

func ValidateAccountID(value string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("must be a positive wallet ID")
	}
	return id, nil
}
