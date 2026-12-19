package units

import "testing"

func TestCount(t *testing.T) {
	for in, want := range map[string]uint64{
		"0": 0, "42": 42, "42p": 42, "18446744073709551615": 18446744073709551615,
		"18446744073709551616": 0, "": 0, "p": 0, "abc": 0, "-1": 0, "93,132": 0,
	} {
		if got := Count(in); got != want {
			t.Errorf("Count(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestBytes(t *testing.T) {
	for in, want := range map[string]uint64{
		"0b": 0, "238656b": 238656, "4097Kb": 4097 << 10, "32Mb": 32 << 20, "1Gb": 1 << 30,
		"1.5Mb": 3 << 19, "": 0, "b": 0, "12": 0, "-5b": 0, "NaNb": 0, "Infb": 0, "1e300Gb": 0,
	} {
		if got := Bytes(in); got != want {
			t.Errorf("Bytes(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestMilliseconds(t *testing.T) {
	for in, want := range map[string]float64{
		"0us": 0, "500us": 0.5, "1ms": 1, "5.81ms": 5.81, "2s": 2000, "": 0, "0": 0, "us": 0, "5 ms": 0,
	} {
		if got := Milliseconds(in); got != want {
			t.Errorf("Milliseconds(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestFormatBytes(t *testing.T) {
	for n, want := range map[uint64]string{
		0: "0b", 1: "1b", 1000: "1000b", 1024: "1Kb", 220000: "220000b", 64 << 20: "64Mb", 3 << 30: "3Gb",
	} {
		if got := FormatBytes(n); got != want {
			t.Errorf("FormatBytes(%d) = %q, want %q", n, got, want)
		}
		if back := Bytes(want); back != n {
			t.Errorf("Bytes(%q) = %d, want %d", want, back, n)
		}
	}
}
