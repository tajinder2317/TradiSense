package paper

import (
	"fmt"
	"math/big"
	"strings"

	"tradisense/engine/internal/market"
)

var (
	zeroDecimal = market.Decimal("0")
	oneDecimal  = market.Decimal("1")
)

func parseDecimal(value market.Decimal) *big.Rat {
	rat, ok := new(big.Rat).SetString(string(value))
	if !ok {
		panic(fmt.Sprintf("invalid decimal: %q", value))
	}
	return rat
}

func decimalString(value *big.Rat) market.Decimal {
	formatted := value.FloatString(18)
	formatted = strings.TrimRight(formatted, "0")
	formatted = strings.TrimRight(formatted, ".")
	if formatted == "" || formatted == "-" {
		return zeroDecimal
	}
	return market.Decimal(formatted)
}

func add(left, right market.Decimal) market.Decimal {
	return decimalString(new(big.Rat).Add(parseDecimal(left), parseDecimal(right)))
}

func subtract(left, right market.Decimal) market.Decimal {
	return decimalString(new(big.Rat).Sub(parseDecimal(left), parseDecimal(right)))
}

func multiply(left, right market.Decimal) market.Decimal {
	return decimalString(new(big.Rat).Mul(parseDecimal(left), parseDecimal(right)))
}

func divide(left, right market.Decimal) (market.Decimal, bool) {
	denominator := parseDecimal(right)
	if denominator.Sign() == 0 {
		return zeroDecimal, false
	}
	return decimalString(new(big.Rat).Quo(parseDecimal(left), denominator)), true
}

func greater(left, right market.Decimal) bool { return parseDecimal(left).Cmp(parseDecimal(right)) > 0 }
func greaterOrEqual(left, right market.Decimal) bool {
	return parseDecimal(left).Cmp(parseDecimal(right)) >= 0
}
func less(left, right market.Decimal) bool  { return parseDecimal(left).Cmp(parseDecimal(right)) < 0 }
func equal(left, right market.Decimal) bool { return parseDecimal(left).Cmp(parseDecimal(right)) == 0 }
