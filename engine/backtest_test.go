package engine

import (
	"fmt"
	"math"
	"testing"

	chronoscalc "github.com/MinatoAka/chronos-calc"
)

// generateTestCandles membuat data candle deterministik untuk testing engine
func generateTestCandles(count int, pattern string) []chronoscalc.Candle {
	candles := make([]chronoscalc.Candle, count)
	base := 1000000.0 // 1 juta sebagai harga dasar

	for i := 0; i < count; i++ {
		var price float64
		switch pattern {
		case "uptrend":
			price = base + float64(i)*5000
		case "downtrend":
			price = base - float64(i)*5000
		case "volatile":
			if i%2 == 0 {
				price = base + float64(i)*10000
			} else {
				price = base - float64(i)*10000
			}
		default:
			price = base
		}

		candles[i] = chronoscalc.Candle{
			Date:   fmt.Sprintf("2024-01-%02d", (i%28)+1),
			Pair:   "test_idr",
			Open:   price,
			High:   price + 1000,
			Low:    price - 1000,
			Close:  price,
			Volume: 100,
		}
	}
	return candles
}

func TestEngine_DataTooShort(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 10, 1000000)
	candles := generateTestCandles(15, "uptrend")
	_, err := eng.RunWithCandles(candles)
	if err == nil {
		t.Error("seharusnya error karena data < 21 candle")
	}
}

func TestEngine_InitialCapitalPreservedWhenNoTrade(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	// Data datar (flat) -> tidak ada cross -> tidak ada trade -> modal tetap
	candles := generateTestCandles(50, "flat")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.FinalCapital != result.InitialCapital {
		t.Errorf("modal akhir harusnya sama dengan modal awal jika tidak ada trade. Got: %.2f, Want: %.2f",
			result.FinalCapital, result.InitialCapital)
	}
	if result.TotalTrades != 0 {
		t.Errorf("total trade harusnya 0, dapat: %d", result.TotalTrades)
	}
}

func TestEngine_FeeCalculation(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.FeeRate = 0.01 // 1%

	// Buat candle uptrend yang pasti menghasilkan BUY di awal
	candles := generateTestCandles(50, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Jika ada trade BUY, fee harus = 1% dari modal
	if len(result.Trades) > 0 && result.Trades[0].Side == "BUY" {
		expectedFee := 1000000 * 0.01
		if math.Abs(result.Trades[0].Fee-expectedFee) > 0.01 {
			t.Errorf("fee BUY salah. Got: %.2f, Want: %.2f", result.Trades[0].Fee, expectedFee)
		}
	}
}

func TestEngine_ForceCloseAtEnd(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	// Uptrend kuat -> akan BUY, dan karena tidak ada sinyal SELL, harusnya force close di akhir
	candles := generateTestCandles(50, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Cek apakah trade terakhir adalah Force Close
	if len(result.Trades) > 0 {
		lastTrade := result.Trades[len(result.Trades)-1]
		if lastTrade.Side != "SELL" {
			t.Errorf("trade terakhir harusnya SELL (force close), dapat: %s", lastTrade.Side)
		}
	}
}

func TestEngine_ReturnPercentageCalculation(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	candles := generateTestCandles(50, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Return harus terhitung (tidak NaN, tidak Inf)
	if math.IsNaN(result.TotalReturnPct) || math.IsInf(result.TotalReturnPct, 0) {
		t.Errorf("return pct tidak valid: %v", result.TotalReturnPct)
	}
}

func TestEngine_WinRateCalculation(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	candles := generateTestCandles(100, "volatile")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Win rate harus antara 0 - 100
	if result.WinRate < 0 || result.WinRate > 100 {
		t.Errorf("win rate di luar range: %.2f", result.WinRate)
	}
}