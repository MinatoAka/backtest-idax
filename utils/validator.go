package utils

import "math"

// IsFinite memeriksa apakah nilai float64 valid (bukan NaN dan bukan Inf).
func IsFinite(val float64) bool {
	return !math.IsNaN(val) && !math.IsInf(val, 0)
}

// IsFinitePositive memeriksa apakah nilai float64 valid dan > 0.
func IsFinitePositive(val float64) bool {
	return IsFinite(val) && val > 0
}

// IsFiniteNonNegative memeriksa apakah nilai float64 valid dan >= 0.
func IsFiniteNonNegative(val float64) bool {
	return IsFinite(val) && val >= 0
}
