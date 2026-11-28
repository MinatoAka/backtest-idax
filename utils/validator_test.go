package utils

import (
	"math"
	"testing"
)

func TestIsFinitePositive(t *testing.T) {
	tests := []struct {
		name     string
		input    float64
		expected bool
	}{
		{"positive integer", 100.0, true},
		{"positive float", 0.0001, true},
		{"large number", 1e15, true},
		{"zero", 0.0, false},
		{"negative", -5.5, false},
		{"NaN", math.NaN(), false},
		{"positive Inf", math.Inf(1), false},
		{"negative Inf", math.Inf(-1), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsFinitePositive(tt.input)
			if got != tt.expected {
				t.Errorf("IsFinitePositive(%v) = %v, want %v", tt.input, got, tt.expected)
			}
		})
	}
}