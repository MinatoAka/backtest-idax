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
	candles := generateTestCandles(40, "uptrend")
	_, err := eng.RunWithCandles(candles)
	if err == nil {
		t.Error("seharusnya error karena data < 50 candle")
	}
}

func TestEngine_PositionSizing(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.PositionSizePct = 0.25 // 25% dari modal

	candles := generateTestCandles(100, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Trades) > 0 && result.Trades[0].Side == "BUY" {
		// Fee harus dihitung dari 25% modal, bukan 100%
		expectedTradeCapital := 1000000 * 0.25
		expectedFee := expectedTradeCapital * 0.01
		if math.Abs(result.Trades[0].Fee-expectedFee) > 0.01 {
			t.Errorf("fee BUY salah. Got: %.2f, Want: %.2f", result.Trades[0].Fee, expectedFee)
		}
	}
}

func TestEngine_TakeProfitTriggered(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.TakeProfitPct = 0.05
	eng.PositionSizePct = 0.25

	candles := generateTestCandles(100, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Cari trade BUY pertama
	var buyTrade *domain.Trade
	for i := range result.Trades {
		if result.Trades[i].Side == "BUY" {
			buyTrade = &result.Trades[i]
			break
		}
	}

	if buyTrade == nil {
		t.Skip("tidak ada trade BUY, skip test TP")
	}

	// Cari trade SELL berikutnya
	for i := range result.Trades {
		if result.Trades[i].Side == "SELL" && result.Trades[i].ID > buyTrade.ID {
			sellTrade := &result.Trades[i]
			expectedMinPrice := buyTrade.Price * 1.05
			if sellTrade.Price < expectedMinPrice*0.99 && sellTrade.Date[len(sellTrade.Date)-1] != ')' {
				t.Errorf("SELL price %.2f harusnya >= TP price %.2f", sellTrade.Price, expectedMinPrice)
			}
			break
		}
	}
}

func TestEngine_ForceCloseAtEnd(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.TakeProfitPct = 0.50 // TP tinggi agar tidak tercapai
	eng.PositionSizePct = 0.25

	candles := generateTestCandles(100, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Trades) > 0 {
		lastTrade := result.Trades[len(result.Trades)-1]
		if lastTrade.Side != "SELL" {
			t.Errorf("trade terakhir harusnya SELL (force close), dapat: %s", lastTrade.Side)
		}
	}
}

func TestEngine_NoStopLoss(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.TakeProfitPct = 0.50 // TP tinggi
	eng.PositionSizePct = 0.25

	// Downtrend - harga turun terus, tidak boleh ada sell kecuali force close
	candles := generateTestCandles(100, "downtrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Hitung regular sells (bukan force close)
	regularSells := 0
	for _, trade := range result.Trades {
		if trade.Side == "SELL" && len(trade.Date) > 0 && trade.Date[len(trade.Date)-1] != ')' {
			regularSells++
		}
	}

	// Dengan downtrend dan TP tinggi, seharusnya tidak ada regular sell
	if regularSells > 0 {
		t.Errorf("seharusnya tidak ada regular sell di downtrend, dapat: %d", regularSells)
	}
}

func TestEngine_ReturnPercentageCalculation(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.PositionSizePct = 0.25

	candles := generateTestCandles(100, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if math.IsNaN(result.TotalReturnPct) || math.IsInf(result.TotalReturnPct, 0) {
		t.Errorf("return pct tidak valid: %v", result.TotalReturnPct)
	}
}

func TestEngine_WinRateCalculation(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.PositionSizePct = 0.25

	candles := generateTestCandles(150, "volatile")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.WinRate < 0 || result.WinRate > 100 {
		t.Errorf("win rate di luar range: %.2f", result.WinRate)
	}
}
