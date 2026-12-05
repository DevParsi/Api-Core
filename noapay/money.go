package noapay

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// tomanUnitsPerToman is the fixed-point scale used by [Toman]: one millionth of
// a Toman, far finer than any value NoaPay returns ("150000.00").
const tomanUnitsPerToman int64 = 1_000_000

// ErrInvalidToman is returned when a value cannot be parsed as a Toman amount.
var ErrInvalidToman = errors.New("noapay: invalid Toman amount")

// Toman is an exact Toman amount. NoaPay sends Toman as a JSON number on
// invoice creation (150000) and as a decimal string on GET and in webhooks
// ("150000.00"), so comparing float64 values or strings across the two shapes
// silently fails. Toman parses both into one exact fixed-point value and
// compares them with [Toman.Equal].
//
// The zero value is 0 Toman and is safe to use.
type Toman struct {
	units int64 // 1/1_000_000 Toman
}

// TomanOf returns a Toman for a whole number of Toman.
func TomanOf(toman int64) Toman {
	return Toman{units: toman * tomanUnitsPerToman}
}

// ParseToman parses a Toman amount from a decimal string (as returned by GET
// and webhooks) or from a plain integer. It accepts up to six decimal places;
// further digits are rounded half away from zero.
func ParseToman(s string) (Toman, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return Toman{}, ErrInvalidToman
	}
	raw = strings.ReplaceAll(raw, "_", "")
	if strings.ContainsAny(raw, " ,") {
		return Toman{}, fmt.Errorf("%w: %q", ErrInvalidToman, s)
	}
	neg := false
	switch raw[0] {
	case '-':
		neg = true
		raw = raw[1:]
	case '+':
		raw = raw[1:]
	}
	if raw == "" {
		return Toman{}, fmt.Errorf("%w: %q", ErrInvalidToman, s)
	}
	intPart, fracPart, hasDot := strings.Cut(raw, ".")
	if !hasDot {
		fracPart = ""
	}
	intPart = strings.TrimSpace(intPart)
	fracPart = strings.TrimSpace(fracPart)
	if intPart == "" && fracPart == "" {
		return Toman{}, fmt.Errorf("%w: %q", ErrInvalidToman, s)
	}
	if !isDigits(intPart) || !isDigits(fracPart) {
		return Toman{}, fmt.Errorf("%w: %q", ErrInvalidToman, s)
	}
	if intPart == "" {
		intPart = "0"
	}
	whole, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil || whole < 0 {
		return Toman{}, fmt.Errorf("%w: %q", ErrInvalidToman, s)
	}
	if whole > (1<<62)/tomanUnitsPerToman {
		return Toman{}, fmt.Errorf("%w: %q overflows", ErrInvalidToman, s)
	}
	units := whole * tomanUnitsPerToman

	roundUp := len(fracPart) > 6 && fracPart[6] >= '5'
	if len(fracPart) > 6 {
		fracPart = fracPart[:6]
	}
	fracPart += strings.Repeat("0", 6-len(fracPart))
	frac, err := strconv.ParseInt(fracPart, 10, 64)
	if err != nil {
		return Toman{}, fmt.Errorf("%w: %q", ErrInvalidToman, s)
	}
	units += frac
	if roundUp {
		units++
	}
	if neg {
		units = -units
	}
	return Toman{units: units}, nil
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Whole returns the amount truncated to whole Toman.
func (t Toman) Whole() int64 { return t.units / tomanUnitsPerToman }

// Float64 returns the amount as a float64. Use it only for display or for
// interoperating with APIs that require a float; compare with [Toman.Equal].
func (t Toman) Float64() float64 { return float64(t.units) / float64(tomanUnitsPerToman) }

// IsZero reports whether the amount is exactly zero.
func (t Toman) IsZero() bool { return t.units == 0 }

// Equal reports whether two amounts are exactly equal.
func (t Toman) Equal(other Toman) bool { return t.units == other.units }

// Cmp compares two amounts and returns -1, 0 or +1.
func (t Toman) Cmp(other Toman) int {
	switch {
	case t.units < other.units:
		return -1
	case t.units > other.units:
		return 1
	default:
		return 0
	}
}

// Add returns t + other.
func (t Toman) Add(other Toman) Toman { return Toman{units: t.units + other.units} }

// Sub returns t - other.
func (t Toman) Sub(other Toman) Toman { return Toman{units: t.units - other.units} }

// String returns the exact amount with no unnecessary trailing zeros.
func (t Toman) String() string {
	if t.units == 0 {
		return "0"
	}
	sign := ""
	units := t.units
	if units < 0 {
		sign = "-"
		units = -units
	}
	whole := units / tomanUnitsPerToman
	frac := units % tomanUnitsPerToman
	if frac == 0 {
		return sign + strconv.FormatInt(whole, 10)
	}
	digits := strconv.FormatInt(frac+tomanUnitsPerToman, 10)[1:] // zero-padded to 6
	digits = strings.TrimRight(digits, "0")
	return sign + strconv.FormatInt(whole, 10) + "." + digits
}

// StringFixed renders the amount with exactly decimals places (0 to 6).
func (t Toman) StringFixed(decimals int) string {
	if decimals < 0 {
		decimals = 0
	}
	if decimals > 6 {
		decimals = 6
	}
	units := t.units
	sign := ""
	if units < 0 {
		sign = "-"
		units = -units
	}
	scale := int64(1)
	for i := 0; i < 6-decimals; i++ {
		scale *= 10
	}
	rounded := (units + scale/2) / scale
	whole := rounded / int64Pow10(decimals)
	if decimals == 0 {
		return sign + strconv.FormatInt(whole, 10)
	}
	frac := rounded % int64Pow10(decimals)
	fracStr := strconv.FormatInt(frac+int64Pow10(decimals), 10)[1:]
	return sign + strconv.FormatInt(whole, 10) + "." + fracStr
}

func int64Pow10(n int) int64 {
	out := int64(1)
	for i := 0; i < n; i++ {
		out *= 10
	}
	return out
}

// Rial returns the amount in Rial (1 Toman = 10 Rial), truncated.
func (t Toman) Rial() int64 { return t.Whole() * 10 }

// MarshalJSON encodes the amount as a JSON number, preserving decimals.
func (t Toman) MarshalJSON() ([]byte, error) {
	return []byte(t.String()), nil
}

// UnmarshalJSON accepts a JSON number, a decimal string or null.
func (t *Toman) UnmarshalJSON(b []byte) error {
	raw := bytes.TrimSpace(b)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		*t = Toman{}
		return nil
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidToman, err)
		}
		if strings.TrimSpace(s) == "" {
			*t = Toman{}
			return nil
		}
		v, err := ParseToman(s)
		if err != nil {
			return err
		}
		*t = v
		return nil
	}
	v, err := ParseToman(string(raw))
	if err != nil {
		return err
	}
	*t = v
	return nil
}
