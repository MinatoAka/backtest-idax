package engine

import (
	"fmt"
	"math"
	"testing"

	"backtest-idax/domain"
	chronoscalc "github.com/MinatoAka/chronos-calc"
)

func generateTestCandles(count int, pattern string) []chronoscalc.Candle {
	candles := make([]chronoscalc.Candle, count)
	base := 1000000.0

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
			Date:   fmt.Sprintf("2024-%02d-%02d", (i/28)+1, (i%28)+1),
			Pair:   "test_idr",
			Open:   price, // Open = Close untuk simulasi sederhana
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
	candles := generateTestCandles(40, "uptrend")
	_, err := eng.RunWithCandles(candles)
	if err == nil {
		t.Error("seharusnya error karena data < 51 candle")
	}
}

func TestEngine_FeeCalculation(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	candles := generateTestCandles(100, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Trades) > 0 && result.Trades[0].Side == domain.SideBuy {
		tradeCapital := 1000000 * 0.25
		expectedFee := tradeCapital * eng.BuyFeeRate
		if math.Abs(result.Trades[0].Fee-expectedFee) > 0.01 {
			t.Errorf("fee BUY salah. Got: %.4f, Want: %.4f", result.Trades[0].Fee, expectedFee)
		}
	}
}

func TestEngine_HoldUntilTP(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.TakeProfitPct = 0.05 // TP 5%

	// Uptrend kuat, harusnya buy dan hold sampai kena TP
	candles := generateTestCandles(100, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Pastikan ada minimal 1 trade BUY
	hasBuy := false
	for _, trade := range result.Trades {
		if trade.Side == domain.SideBuy {
			hasBuy = true
			break
		}
	}
	if !hasBuy {
		t.Error("seharusnya ada trade BUY di uptrend")
	}
}

func TestEngine_FinalCapitalIncludesHeldAsset(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.TakeProfitPct = 0.50 // TP 50% agar tidak tercapai (posisi hold sampai akhir)

	candles := generateTestCandles(100, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Karena uptrend dan TP 50%, seharusnya tidak ada trade SELL di log
	sellCount := 0
	for _, trade := range result.Trades {
		if trade.Side == domain.SideSell {
			sellCount++
		}
	}
	if sellCount > 0 {
		t.Errorf("seharusnya tidak ada trade SELL di log karena TP 50%% tidak tercapai, dapat: %d", sellCount)
	}

	// FinalCapital HARUS lebih besar dari InitialCapital karena harga naik
	if result.FinalCapital <= result.InitialCapital {
		t.Errorf("FinalCapital (%.2f) harusnya > InitialCapital (%.2f) di uptrend", result.FinalCapital, result.InitialCapital)
	}
}

func TestEngine_ReturnPercentageCalculation(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	candles := generateTestCandles(100, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if math.IsNaN(result.TotalReturnPct) || math.IsInf(result.TotalReturnPct, 0) {
		t.Errorf("return pct tidak valid: %v", result.TotalReturnPct)
	}
}
