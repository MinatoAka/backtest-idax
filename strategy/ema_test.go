package strategy

import (
	"fmt"
	"testing"

	chronoscalc "github.com/MinatoAka/chronos-calc/v2"
)

// generateSyntheticCandles membuat data candle sintetis.
// trend: "bullish" = harga naik stabil, "bearish" = turun stabil, "mixed" = naik lalu turun
func generateSyntheticCandles(pair string, count int, trend string) []chronoscalc.Candle {
	candles := make([]chronoscalc.Candle, count)
	basePrice := 1000.0

	for i := 0; i < count; i++ {
		var price float64
		switch trend {
		case "bullish":
			price = basePrice + float64(i)*20
		case "bearish":
			// Turun 8 poin per candle supaya harga tetap positif; candle
			// dengan harga negatif memang ditolak library v2.
			price = basePrice - float64(i)*8
		case "mixed":
			if i < count/2 {
				price = basePrice + float64(i)*20 // naik dulu
			} else {
				price = basePrice + float64(count/2)*20 - float64(i-count/2)*20 // lalu turun
			}
		default:
			price = basePrice
		}

		candles[i] = chronoscalc.Candle{
			Date:   fmt.Sprintf("2024-%02d-%02d", (i/28)+1, (i%28)+1),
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

func TestEvaluateEMATrend_DataTooShort(t *testing.T) {
	candles := generateSyntheticCandles("btc_idr", 30, "bullish")
	signal := EvaluateEMATrend(candles)
	if signal != SignalHold {
		t.Errorf("data < 50 candle harusnya HOLD, dapat: %v", signal)
	}
}

func TestEvaluateEMATrend_BullishTrend(t *testing.T) {
	candles := generateSyntheticCandles("btc_idr", 100, "bullish")
	signal := EvaluateEMATrend(candles)
	// Uptrend stabil: EMA20 harus > EMA50 -> BULLISH
	if signal != SignalBuy {
		t.Errorf("uptrend stabil harusnya BUY, dapat: %v", signal)
	}
}

func TestEvaluateEMATrend_BearishTrend(t *testing.T) {
	candles := generateSyntheticCandles("btc_idr", 100, "bearish")
	signal := EvaluateEMATrend(candles)
	// Downtrend stabil: EMA20 harus < EMA50 -> BEARISH
	if signal != SignalSell {
		t.Errorf("downtrend stabil harusnya SELL, dapat: %v", signal)
	}
}

func TestEvaluateEMATrend_FlatTrend(t *testing.T) {
	candles := generateSyntheticCandles("btc_idr", 100, "flat")
	signal := EvaluateEMATrend(candles)
	// Harga datar: EMA20 == EMA50 -> NEUTRAL/HOLD.
	if signal != SignalHold {
		t.Errorf("flat trend harusnya HOLD, dapat: %v", signal)
	}
}
