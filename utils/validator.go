package utils

import "math"

// IsFinitePositive memeriksa apakah nilai float64 valid, bukan NaN, bukan Inf, dan > 0
func IsFinitePositive(val float64) bool {
	return !math.IsNaN(val) && !math.IsInf(val, 0) && val > 0
}