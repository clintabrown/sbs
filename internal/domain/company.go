package domain

import "fmt"

// companyIDLength is the number of characters in a canonical UUID.
const companyIDLength = 36

// CompanyID is the identifier of the Company that owns an Account.
type CompanyID string

// String returns the company ID as text.
func (id CompanyID) String() string {
	return string(id)
}

// Validate returns an error when the company ID is not a canonical UUID.
func (id CompanyID) Validate() error {
	raw := id.String()
	if len(raw) != companyIDLength {
		return fmt.Errorf("company ID %q: %w", id, ErrInvalidCompanyID)
	}

	for i, r := range raw {
		if isUUIDSeparator(i) {
			if r != '-' {
				return fmt.Errorf("company ID %q: %w", id, ErrInvalidCompanyID)
			}

			continue
		}

		if !isHexDigit(r) {
			return fmt.Errorf("company ID %q: %w", id, ErrInvalidCompanyID)
		}
	}

	return nil
}

// isHexDigit reports whether r is an ASCII hexadecimal digit.
func isHexDigit(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}

// isUUIDSeparator reports whether i is the position of a hyphen in a canonical UUID.
func isUUIDSeparator(i int) bool {
	switch i {
	case 8, 13, 18, 23:
		return true
	default:
		return false
	}
}
