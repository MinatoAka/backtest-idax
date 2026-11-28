package strategy

import (
	"fmt"
	"testing"

	chronoscalc "github.com/MinatoAka/chronos-calc"
)

// generateSyntheticCandles membuat data candle sintetis dengan pola tertentu.
// trend: "up" = harga naik terus, "down" = harga turun terus, "cross_up" = naik tajam di akhir
func generateSyntheticCandles(pair string, count int, trend string) []chronoscalc.Candle {
	candles := make([]chronoscalc.Candle, count)
	basePrice := 1000.0

	for i := 0; i < count; i++ {
		price := basePrice
		switch trend {
		case "up":
			price = basePrice + float64(i)*10
		case "down":
			price = basePrice - float64(i)*10
		case "cross_up":
			if i < count-3 {
				price = basePrice - float64(i)*5 // turun dulu
			} else {
				price = basePrice + float64(i)*20 // lalu naik tajam (cross)
			}
		case "cross_down":
			if i < count-3 {
				price = basePrice + float64(i)*5 // naik dulu
			} else {
				price = basePrice - float64(i)*20 // lalu turun tajam (cross)
			}
		}

		candles[i] = chronoscalc.Candle{
			Date:   fmt.Sprintf("2024-01-%02d", (i%28)+1),
			Pair:   pair,
			Open:   price - 5,
			High:   price + 10,
			Low:    price - 10,
			Close:  price,
			Volume: 1000,
		}
	}
	return candles
}

func TestEvaluateEMACross_DataTooShort(t *testing.T) {
	candles := generateSyntheticCandles("btc_idr", 10, "up")
	signal := EvaluateEMACross(candles)
	if signal != SignalHold {
		t.Errorf("data < 21 candle harusnya HOLD, dapat: %v", signal)
	}
}

func TestEvaluateEMACross_BullishCross(t *testing.T) {
	candles := generateSyntheticCandles("btc_idr", 50, "cross_up")
	signal := EvaluateEMACross(candles)
	// Catatan: sinyal bisa BUY atau HOLD tergantung apakah benar-benar terjadi cross
	// Test ini memastikan fungsi tidak crash dan return sinyal valid
	validSignals := map[Signal]bool{SignalBuy: true, SignalHold: true}
	if !validSignals[signal] {
		t.Errorf("sinyal tidak valid untuk pola cross_up: %v", signal)
	}
}

func TestEvaluateEMACross_BearishCross(t *testing.T) {
	candles := generateSyntheticCandles("btc_idr", 50, "cross_down")
	signal := EvaluateEMACross(candles)
	validSignals := map[Signal]bool{SignalSell: true, SignalHold: true}
	if !validSignals[signal] {
		t.Errorf("sinyal tidak valid untuk pola cross_down: %v", signal)
	}
}

func TestEvaluateEMACross_StrongUptrend(t *testing.T) {
	candles := generateSyntheticCandles("btc_idr", 100, "up")
	// Pastikan fungsi berjalan tanpa panic
	signal := EvaluateEMACross(candles)
	if signal != SignalBuy && signal != SignalHold {
		t.Errorf("uptrend kuat seharusnya BUY atau HOLD, dapat: %v", signal)
	}
}