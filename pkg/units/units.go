// Package units converts the quantities printed by tc into numbers.
package units

import (
	"strconv"
	"strings"
)

// scale pairs a unit suffix with its factor.
type scale struct {
	suffix string
	factor float64
}

// Suffixes that end in another suffix of the same table come first.
var (
	sizeScales = []scale{
		{"Gb", 1 << 30},
		{"Mb", 1 << 20},
		{"Kb", 1 << 10},
		{"b", 1},
	}
	delayScales = []scale{
		{"us", 1e-3},
		{"ms", 1},
		{"s", 1e3},
	}
)

// Count parses a counter such as "42" or "42p". It returns 0 for any other
// input.
func Count(s string) uint64 {
	n, err := strconv.ParseUint(strings.TrimSuffix(s, "p"), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// Bytes parses a size such as "238656b" or "32Mb", in which the prefixes are
// powers of 1024. It returns 0 for any other input.
func Bytes(s string) uint64 {
	return uint64(convert(s, sizeScales))
}

// FormatBytes is the inverse of Bytes. It uses the largest unit that divides n
// exactly, so no precision is lost.
func FormatBytes(n uint64) string {
	for _, sc := range sizeScales {
		if unit := uint64(sc.factor); n >= unit && n%unit == 0 {
			return strconv.FormatUint(n/unit, 10) + sc.suffix
		}
	}
	return "0b"
}

// Milliseconds parses a delay such as "545us", "5.81ms" or "2s". It returns 0
// for any other input.
func Milliseconds(s string) float64 {
	return convert(s, delayScales)
}

func convert(s string, scales []scale) float64 {
	for _, sc := range scales {
		number, found := strings.CutSuffix(s, sc.suffix)
		if !found {
			continue
		}
		v, err := strconv.ParseFloat(number, 64)
		if err != nil || !(v >= 0 && v*sc.factor < 1<<63) {
			return 0
		}
		return v * sc.factor
	}
	return 0
}
