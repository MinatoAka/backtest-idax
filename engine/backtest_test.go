package engine

import (
	"math"
	"testing"
	"time"

	"backtest-idax/domain"
	chronoscalc "github.com/MinatoAka/chronos-calc/v2"
)

func makeCandle(date string, price float64) chronoscalc.Candle {
	return chronoscalc.Candle{
		Date:   date,
		Pair:   "test_idr",
		Open:   price,
		High:   price * 1.01,
		Low:    price * 0.99,
		Close:  price,
		Volume: 100,
	}
}

func generateTestCandles(count int, pattern string) []chronoscalc.Candle {
	candles := make([]chronoscalc.Candle, count)
	base := 1000000.0
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	for i := 0; i < count; i++ {
		var price float64
		switch pattern {
		case "uptrend":
			price = base + float64(i)*5000
		case "downtrend":
			price = base - float64(i)*5000
		case "volatile":
			// Fluktuasi terbatas di sekitar base supaya harga tetap positif
			// untuk dataset panjang (mis. benchmark 1825 candle).
			price = base + 50000*math.Sin(float64(i)/10)
		default:
			price = base
		}

		candles[i] = makeCandle(start.AddDate(0, 0, i).Format("2006-01-02"), price)
	}
	return candles
}

// generateDropCandles membuat tren naik (memicu BUY) lalu crash tajam,
// supaya stop loss pasti tersentuh.
func generateDropCandles(count int) []chronoscalc.Candle {
	base := 1000000.0
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	candles := make([]chronoscalc.Candle, count)

	for i := 0; i < count; i++ {
		price := base + float64(i)*5000
		if i >= 70 {
			price = base + 70*5000 - float64(i-70)*10000
		}
		candles[i] = makeCandle(start.AddDate(0, 0, i).Format("2006-01-02"), price)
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
	if result.OpenPosition == nil {
		t.Fatal("seharusnya ada open position")
	}
	if result.OpenPosition.UnrealizedPnlIDR <= 0 {
		t.Errorf("unrealized PnL harusnya positif, got %.2f", result.OpenPosition.UnrealizedPnlIDR)
	}
	if result.OpenPosition.MFEPct < 0 {
		t.Errorf("MFE open position harus >= 0, got %.2f", result.OpenPosition.MFEPct)
	}
	if result.OpenPosition.MAEPct > 0 {
		t.Errorf("MAE open position harus <= 0, got %.2f", result.OpenPosition.MAEPct)
	}
	if result.OpenPosition.HoldingDays <= 0 {
		t.Errorf("holding days open position harus > 0, got %d", result.OpenPosition.HoldingDays)
	}
	if result.OpenPosition.EntryCapitalIDR <= 0 {
		t.Errorf("EntryCapitalIDR open position harus > 0, got %.2f", result.OpenPosition.EntryCapitalIDR)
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
	if math.IsNaN(result.MaxDrawdownPct) || math.IsInf(result.MaxDrawdownPct, 0) {
		t.Errorf("max drawdown tidak valid: %v", result.MaxDrawdownPct)
	}
}

func TestEngine_ValidatesConfig(t *testing.T) {
	candles := generateTestCandles(100, "uptrend")

	cases := []struct {
		name   string
		mutate func(*BacktestEngine)
	}{
		{"modal nol", func(e *BacktestEngine) { e.InitialCapital = 0 }},
		{"modal negatif", func(e *BacktestEngine) { e.InitialCapital = -1 }},
		{"modal NaN", func(e *BacktestEngine) { e.InitialCapital = math.NaN() }},
		{"TP nol", func(e *BacktestEngine) { e.TakeProfitPct = 0 }},
		{"TP negatif", func(e *BacktestEngine) { e.TakeProfitPct = -0.05 }},
		{"TP Inf", func(e *BacktestEngine) { e.TakeProfitPct = math.Inf(1) }},
		{"SL negatif", func(e *BacktestEngine) { e.StopLossPct = -0.1 }},
		{"SL 100%", func(e *BacktestEngine) { e.StopLossPct = 1 }},
		{"PS nol", func(e *BacktestEngine) { e.PositionSizePct = 0 }},
		{"PS lebih dari 1", func(e *BacktestEngine) { e.PositionSizePct = 1.5 }},
		{"fee negatif", func(e *BacktestEngine) { e.BuyFeeRate = -0.1 }},
		{"fee 100%", func(e *BacktestEngine) { e.SellFeeRate = 1 }},
		{"pair kosong", func(e *BacktestEngine) { e.Pair = "  " }},
		{"days nol", func(e *BacktestEngine) { e.DaysBack = 0 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			eng := NewBacktestEngine("test_idr", 100, 1000000)
			tc.mutate(eng)
			if _, err := eng.RunWithCandles(candles); err == nil {
				t.Fatalf("config invalid seharusnya ditolak")
			}
		})
	}
}

func TestEngine_StopLoss(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.TakeProfitPct = 0.50 // jangan sampai TP yang keluar duluan
	eng.StopLossPct = 0.10

	result, err := eng.RunWithCandles(generateDropCandles(100))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	stopLossSells := 0
	for _, trade := range result.Trades {
		if trade.Side == domain.SideSell && trade.Reason == "STOP_LOSS" {
			stopLossSells++
		}
	}
	if stopLossSells == 0 {
		t.Fatal("stop loss 10% seharusnya tersentuh saat harga crash")
	}
	if result.MaxDrawdownPct <= 0 {
		t.Errorf("max drawdown harusnya > 0 saat crash, got %.2f", result.MaxDrawdownPct)
	}
	if result.ClosedTrades < stopLossSells {
		t.Errorf("ClosedTrades (%d) < jumlah SELL stop loss (%d)", result.ClosedTrades, stopLossSells)
	}
	for _, rt := range result.RoundTrips {
		if rt.ExitReason != "STOP_LOSS" {
			continue
		}
		// MAE memakai Low harian, jadi minimal sebesar trigger SL (bisa lebih
		// dalam kalau candle-nya bergerak turun melewati level SL).
		if rt.MAEPct > -10.0 {
			t.Errorf("MAE stop loss = %.2f%%, want <= -10%%", rt.MAEPct)
		}
		if rt.HoldingDays < 1 {
			t.Errorf("holding days stop loss = %d, want >= 1", rt.HoldingDays)
		}
	}
}

func TestEngine_ClosedTradeStats(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	eng.TakeProfitPct = 0.05

	result, err := eng.RunWithCandles(generateTestCandles(100, "uptrend"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	sellCount := 0
	for _, trade := range result.Trades {
		if trade.Side == domain.SideSell {
			sellCount++
		}
	}
	if result.ClosedTrades != sellCount {
		t.Fatalf("ClosedTrades = %d, want %d (jumlah SELL)", result.ClosedTrades, sellCount)
	}
	if result.TotalTrades != len(result.Trades) {
		t.Fatalf("TotalTrades = %d, want %d", result.TotalTrades, len(result.Trades))
	}
	if result.WinningTrades > result.ClosedTrades {
		t.Fatalf("WinningTrades (%d) > ClosedTrades (%d)", result.WinningTrades, result.ClosedTrades)
	}
	if result.ClosedTrades > 0 {
		wantWinRate := float64(result.WinningTrades) / float64(result.ClosedTrades) * 100
		if math.Abs(result.WinRate-wantWinRate) > 1e-9 {
			t.Fatalf("WinRate = %.4f, want %.4f", result.WinRate, wantWinRate)
		}
	}
	if len(result.RoundTrips) != result.ClosedTrades {
		t.Fatalf("RoundTrips = %d, want %d", len(result.RoundTrips), result.ClosedTrades)
	}
	if result.EntriesCount < result.ClosedTrades {
		t.Fatalf("EntriesCount (%d) < ClosedTrades (%d)", result.EntriesCount, result.ClosedTrades)
	}
	if result.ClosedTrades > 0 && result.AvgTimeToTPDays <= 0 {
		t.Fatalf("AvgTimeToTPDays = %.2f, want > 0", result.AvgTimeToTPDays)
	}
	for _, rt := range result.RoundTrips {
		if rt.MFEPct < 0 {
			t.Errorf("MFE negatif: %+v", rt)
		}
		if rt.MAEPct > 0 {
			t.Errorf("MAE positif: %+v", rt)
		}
		if rt.EntryCapitalIDR <= 0 {
			t.Errorf("EntryCapitalIDR round trip harus > 0: %+v", rt)
		}
		if rt.ExitReason == "TAKE_PROFIT" {
			if rt.HoldingDays < 1 {
				t.Errorf("holding days TP = %d, want >= 1", rt.HoldingDays)
			}
			if rt.MFEPct < result.TakeProfitPct*100 {
				t.Errorf("MFE TP = %.2f%%, want >= %.2f%%", rt.MFEPct, result.TakeProfitPct*100)
			}
		}
	}

	// Nominal modal per entry: BUY harus menyimpan gross capital (net + fee),
	// dan agregatnya konsisten dengan daftar order.
	buyCapitalSum := 0.0
	for _, trade := range result.Trades {
		if trade.Side != domain.SideBuy {
			if trade.CapitalIDR != 0 {
				t.Errorf("SELL tidak boleh punya CapitalIDR: %+v", trade)
			}
			continue
		}
		if trade.CapitalIDR <= 0 {
			t.Errorf("BUY CapitalIDR harus > 0: %+v", trade)
		}
		if math.Abs(trade.CapitalIDR-(trade.TotalValue+trade.Fee)) > 1e-6 {
			t.Errorf("CapitalIDR = %v, want TotalValue+Fee = %v", trade.CapitalIDR, trade.TotalValue+trade.Fee)
		}
		buyCapitalSum += trade.CapitalIDR
	}
	if math.Abs(result.EntryCapitalTotalIDR-buyCapitalSum) > 1e-6 {
		t.Errorf("EntryCapitalTotalIDR = %v, want %v", result.EntryCapitalTotalIDR, buyCapitalSum)
	}
	if result.EntryCapitalMinIDR <= 0 || result.EntryCapitalMaxIDR < result.EntryCapitalMinIDR {
		t.Errorf("agregat modal entry tidak valid: min=%v max=%v",
			result.EntryCapitalMinIDR, result.EntryCapitalMaxIDR)
	}
	if result.EntryCapitalAvgIDR < result.EntryCapitalMinIDR || result.EntryCapitalAvgIDR > result.EntryCapitalMaxIDR {
		t.Errorf("EntryCapitalAvgIDR (%v) di luar [min %v, max %v]",
			result.EntryCapitalAvgIDR, result.EntryCapitalMinIDR, result.EntryCapitalMaxIDR)
	}
	if result.OpenPosition != nil && result.OpenPosition.EntryCapitalIDR <= 0 {
		t.Errorf("OpenPosition.EntryCapitalIDR harus > 0")
	}
}

func TestEngine_SortsUnsortedCandles(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)

	sortedCandles := generateTestCandles(100, "uptrend")
	reversed := make([]chronoscalc.Candle, len(sortedCandles))
	for i := range sortedCandles {
		reversed[i] = sortedCandles[len(sortedCandles)-1-i]
	}

	want, err := eng.RunWithCandles(sortedCandles)
	if err != nil {
		t.Fatalf("sorted run error: %v", err)
	}
	got, err := eng.RunWithCandles(reversed)
	if err != nil {
		t.Fatalf("reversed run error: %v", err)
	}

	if math.Abs(got.FinalCapital-want.FinalCapital) > 0.01 {
		t.Fatalf("FinalCapital beda: got %.4f, want %.4f", got.FinalCapital, want.FinalCapital)
	}
	if got.TotalTrades != want.TotalTrades || got.ClosedTrades != want.ClosedTrades {
		t.Fatalf("statistik trade beda: got %d/%d, want %d/%d",
			got.TotalTrades, got.ClosedTrades, want.TotalTrades, want.ClosedTrades)
	}
}

func TestEngine_DedupesSameDate(t *testing.T) {
	eng := NewBacktestEngine("test_idr", 100, 1000000)
	candles := generateTestCandles(100, "uptrend")

	// Duplikat tanggal terakhir dengan close yang jauh lebih tinggi.
	// Baris terakhir harus menang, jadi hasilnya tetap konsisten.
	dup := candles[len(candles)-1]
	dup.Close *= 1.5
	dup.Open = dup.Close
	dup.High = dup.Close * 1.01
	dup.Low = dup.Close * 0.99
	withDup := append(append([]chronoscalc.Candle{}, candles...), dup)

	result, err := eng.RunWithCandles(withDup)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.DataRows > 100 {
		t.Fatalf("DataRows = %d, duplikat tidak dibuang", result.DataRows)
	}
}

func TestEngine_RejectsInvalidCandles(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*chronoscalc.Candle)
	}{
		{"close nol", func(c *chronoscalc.Candle) { c.Close = 0 }},
		{"open negatif", func(c *chronoscalc.Candle) { c.Open = -1 }},
		{"high di bawah low", func(c *chronoscalc.Candle) { c.High = c.Low - 1 }},
		{"volume negatif", func(c *chronoscalc.Candle) { c.Volume = -1 }},
		{"tanggal kosong", func(c *chronoscalc.Candle) { c.Date = "" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			eng := NewBacktestEngine("test_idr", 100, 1000000)
			candles := generateTestCandles(60, "uptrend")
			tc.mutate(&candles[0])
			if _, err := eng.RunWithCandles(candles); err == nil {
				t.Fatalf("candle invalid seharusnya ditolak")
			}
		})
	}
}

func TestNormalizeCandles(t *testing.T) {
	in := []chronoscalc.Candle{
		makeCandle("2024-01-03", 300),
		makeCandle("2024-01-01", 100),
		makeCandle("2024-01-02", 200),
		makeCandle("2024-01-02", 250), // duplikat, harus menang
	}
	out, err := normalizeCandles(in)
	if err != nil {
		t.Fatalf("normalizeCandles: %v", err)
	}
	if len(out) != 3 {
		t.Fatalf("len = %d, want 3", len(out))
	}
	if out[0].Date != "2024-01-01" || out[1].Date != "2024-01-02" || out[2].Date != "2024-01-03" {
		t.Fatalf("urutan salah: %+v", out)
	}
	if out[1].Close != 250 {
		t.Fatalf("duplikat tidak memakai baris terakhir: got %v", out[1].Close)
	}
}

func TestDaysBetween(t *testing.T) {
	if got := daysBetween("2024-01-01", "2024-01-31"); got != 30 {
		t.Fatalf("daysBetween = %d, want 30", got)
	}
	if got := daysBetween("invalid", "2024-01-31"); got != 0 {
		t.Fatalf("tanggal invalid harus 0, got %d", got)
	}
}

func TestPctChange(t *testing.T) {
	cases := []struct {
		value, base, want float64
	}{
		{110, 100, 10},
		{90, 100, -10},
		{100, 100, 0},
		{0, 0, 0},
		{math.NaN(), 100, 0},
		{110, math.Inf(1), 0},
	}
	for _, c := range cases {
		if got := pctChange(c.value, c.base); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("pctChange(%v, %v) = %v, want %v", c.value, c.base, got, c.want)
		}
	}
}

func BenchmarkRunWithCandles(b *testing.B) {
	eng := NewBacktestEngine("test_idr", 1825, 1000000)
	candles := generateTestCandles(1825, "volatile")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := eng.RunWithCandles(candles); err != nil {
			b.Fatal(err)
		}
	}
}
