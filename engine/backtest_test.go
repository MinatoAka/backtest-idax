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

func TestEngine_FeeCalculation(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	// Kita biarkan default fee (BuyFeeRate: 0.002111)

	candles := generateTestCandles(100, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Trades) > 0 && result.Trades[0].Side == domain.SideBuy {
		// Modal per trade = 25% dari 1.000.000 = 250.000
		tradeCapital := 1000000 * 0.25
		// Fee BUY = 250.000 * 0.002111 = 527.75
		expectedFee := tradeCapital * eng.BuyFeeRate
		
		if math.Abs(result.Trades[0].Fee-expectedFee) > 0.01 {
			t.Errorf("fee BUY salah. Got: %.4f, Want: %.4f", result.Trades[0].Fee, expectedFee)
		}
	}
}

func TestEngine_PositionSizing(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.PositionSizePct = 0.50 // Ubah jadi 50% untuk test

	candles := generateTestCandles(100, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Trades) > 0 && result.Trades[0].Side == domain.SideBuy {
		// Modal per trade = 50% dari 1.000.000 = 500.000
		tradeCapital := 1000000 * 0.50
		expectedFee := tradeCapital * eng.BuyFeeRate
		
		if math.Abs(result.Trades[0].Fee-expectedFee) > 0.01 {
			t.Errorf("fee BUY dengan position size 50%% salah. Got: %.4f, Want: %.4f", result.Trades[0].Fee, expectedFee)
		}
	}
}

func TestEngine_TakeProfitTriggered(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.TakeProfitPct = 0.015 // 1.5%

	candles := generateTestCandles(100, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var buyTrade *domain.Trade
	for i := range result.Trades {
		if result.Trades[i].Side == domain.SideBuy {
			buyTrade = &result.Trades[i]
			break
		}
	}

	if buyTrade == nil {
		t.Skip("tidak ada trade BUY, skip test TP")
	}

	for i := range result.Trades {
		if result.Trades[i].Side == domain.SideSell && result.Trades[i].ID > buyTrade.ID {
			sellTrade := &result.Trades[i]
			expectedMinPrice := buyTrade.Price * (1 + eng.TakeProfitPct)
			
			// Cek apakah harga sell >= harga TP (kecuali force close)
			isForceClose := len(sellTrade.Date) > 12 && sellTrade.Date[len(sellTrade.Date)-1] == ')'
			if !isForceClose && sellTrade.Price < expectedMinPrice*0.99 {
				t.Errorf("SELL price %.2f harusnya >= TP price %.2f", sellTrade.Price, expectedMinPrice)
			}
			break
		}
	}
}

func TestEngine_ForceCloseAtEnd(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.TakeProfitPct = 0.50 // TP 50% agar tidak tercapai di uptrend biasa

	candles := generateTestCandles(100, "uptrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Trades) > 0 {
		lastTrade := result.Trades[len(result.Trades)-1]
		if lastTrade.Side != domain.SideSell {
			t.Errorf("trade terakhir harusnya SELL (force close), dapat: %s", lastTrade.Side)
		}
	}
}

func TestEngine_NoSellWithoutTP(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.TakeProfitPct = 0.50 // TP 50%

	// Downtrend - harga turun terus, tidak boleh ada sell kecuali force close
	candles := generateTestCandles(100, "downtrend")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	regularSells := 0
	for _, trade := range result.Trades {
		isForceClose := len(trade.Date) > 12 && trade.Date[len(trade.Date)-1] == ')'
		if trade.Side == domain.SideSell && !isForceClose {
			regularSells++
		}
	}

	if regularSells > 0 {
		t.Errorf("seharusnya tidak ada regular sell di downtrend dengan TP 50%%, dapat: %d", regularSells)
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

func TestEngine_WinRateCalculation(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	candles := generateTestCandles(150, "volatile")
	result, err := eng.RunWithCandles(candles)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.WinRate < 0 || result.WinRate > 100 {
		t.Errorf("win rate di luar range: %.2f", result.WinRate)
	}
}
