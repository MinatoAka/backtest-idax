package engine

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"backtest-idax/api"
	"backtest-idax/domain"
	"backtest-idax/strategy"
	"backtest-idax/utils"
	chronoscalc "github.com/MinatoAka/chronos-calc/v2"
)

// BacktestEngine menyimpan konfigurasi simulasi.
// StopLossPct = 0 berarti stop loss nonaktif (perilaku lama).
type BacktestEngine struct {
	Pair            string
	DaysBack        int
	InitialCapital  float64
	BuyFeeRate      float64
	SellFeeRate     float64
	TakeProfitPct   float64
	StopLossPct     float64
	PositionSizePct float64
}

func NewBacktestEngine(pair string, daysBack int, initialCapital float64) *BacktestEngine {
	return &BacktestEngine{
		Pair:            pair,
		DaysBack:        daysBack,
		InitialCapital:  initialCapital,
		BuyFeeRate:      0.002111,
		SellFeeRate:     0.004211,
		TakeProfitPct:   0.03,
		StopLossPct:     0,
		PositionSizePct: 0.25,
	}
}

func (e *BacktestEngine) validate() error {
	if e == nil {
		return fmt.Errorf("engine nil")
	}
	if strings.TrimSpace(e.Pair) == "" {
		return fmt.Errorf("pair tidak boleh kosong")
	}
	if e.DaysBack <= 0 {
		return fmt.Errorf("days back harus > 0, didapat: %d", e.DaysBack)
	}
	if !utils.IsFinitePositive(e.InitialCapital) {
		return fmt.Errorf("modal awal harus > 0 dan finite, didapat: %v", e.InitialCapital)
	}
	if !utils.IsFiniteNonNegative(e.BuyFeeRate) || e.BuyFeeRate >= 1 {
		return fmt.Errorf("buy fee rate harus 0 <= x < 1, didapat: %v", e.BuyFeeRate)
	}
	if !utils.IsFiniteNonNegative(e.SellFeeRate) || e.SellFeeRate >= 1 {
		return fmt.Errorf("sell fee rate harus 0 <= x < 1, didapat: %v", e.SellFeeRate)
	}
	if !utils.IsFinitePositive(e.TakeProfitPct) {
		return fmt.Errorf("take profit harus > 0 dan finite, didapat: %v", e.TakeProfitPct)
	}
	if !utils.IsFiniteNonNegative(e.StopLossPct) || e.StopLossPct >= 1 {
		return fmt.Errorf("stop loss harus 0 <= x < 1, didapat: %v", e.StopLossPct)
	}
	if !utils.IsFinitePositive(e.PositionSizePct) || e.PositionSizePct > 1 {
		return fmt.Errorf("position size harus 0 < x <= 1, didapat: %v", e.PositionSizePct)
	}
	return nil
}

func (e *BacktestEngine) Run() (*domain.BacktestResult, error) {
	if err := e.validate(); err != nil {
		return nil, err
	}
	candles, err := api.FetchOHLC(e.Pair, e.DaysBack)
	if err != nil {
		return nil, fmt.Errorf("gagal fetch OHLC: %w", err)
	}
	return e.RunWithCandles(candles)
}

func (e *BacktestEngine) RunWithCandles(candles []chronoscalc.Candle) (*domain.BacktestResult, error) {
	if err := e.validate(); err != nil {
		return nil, err
	}

	clean, err := normalizeCandles(candles)
	if err != nil {
		return nil, err
	}
	if len(clean) < 51 {
		return nil, fmt.Errorf("data candle tidak cukup (min 51), didapat: %d", len(clean))
	}

	cash := e.InitialCapital
	assetAmount := 0.0
	entryPrice := 0.0
	entryNetCost := 0.0
	entryCapital := 0.0
	entryDate := ""
	entryFee := 0.0
	tradeMaxHigh := 0.0
	tradeMinLow := 0.0

	trades := make([]domain.Trade, 0)
	roundTrips := make([]domain.RoundTrip, 0)
	tradeID := 1
	roundTripID := 1
	closedTrades, winningTrades := 0, 0
	totalFees := 0.0

	entryCapitalSum := 0.0
	entryCapitalMin := 0.0
	entryCapitalMax := 0.0

	peakEquity := e.InitialCapital
	maxDrawdownPct := 0.0

	for i := 50; i < len(clean)-1; i++ {
		currentCandle := clean[i]
		nextCandle := clean[i+1]

		// Mark-to-market di close hari ini (state sudah termasuk eksekusi
		// keputusan hari sebelumnya di open hari ini).
		equity := cash + assetAmount*currentCandle.Close
		if equity > peakEquity {
			peakEquity = equity
		}
		if peakEquity > 0 {
			dd := (peakEquity - equity) / peakEquity * 100
			if dd > maxDrawdownPct {
				maxDrawdownPct = dd
			}
		}

		// Selama posisi dipegang, catat ekstrem harga untuk MFE/MAE.
		if assetAmount > 0 {
			if currentCandle.High > tradeMaxHigh {
				tradeMaxHigh = currentCandle.High
			}
			if currentCandle.Low < tradeMinLow {
				tradeMinLow = currentCandle.Low
			}
		}

		if assetAmount == 0 {
			signal := strategy.EvaluateEMATrend(clean[:i+1])
			if signal == strategy.SignalBuy {
				if !utils.IsFinitePositive(nextCandle.Open) {
					return nil, fmt.Errorf("harga open tidak valid di %s: %v", nextCandle.Date, nextCandle.Open)
				}

				tradeCapital := cash * e.PositionSizePct
				fee := tradeCapital * e.BuyFeeRate
				netCapital := tradeCapital - fee
				amount := netCapital / nextCandle.Open

				trades = append(trades, domain.Trade{
					ID: tradeID, Side: domain.SideBuy, Date: nextCandle.Date,
					Price: nextCandle.Open, Amount: amount, Fee: fee,
					TotalValue: netCapital, CapitalIDR: tradeCapital, Reason: "EMA_BULLISH",
				})

				cash -= tradeCapital
				assetAmount = amount
				entryPrice = nextCandle.Open
				entryNetCost = netCapital
				entryCapital = tradeCapital
				entryDate = nextCandle.Date
				entryFee = fee
				tradeMaxHigh = nextCandle.High
				tradeMinLow = nextCandle.Low
				totalFees += fee

				entryCapitalSum += tradeCapital
				if entryCapitalMin == 0 || tradeCapital < entryCapitalMin {
					entryCapitalMin = tradeCapital
				}
				if tradeCapital > entryCapitalMax {
					entryCapitalMax = tradeCapital
				}
				tradeID++
			}
		} else {
			reason := e.exitReason(currentCandle.Close, entryPrice)
			if reason != "" {
				if !utils.IsFinitePositive(nextCandle.Open) {
					return nil, fmt.Errorf("harga open tidak valid di %s: %v", nextCandle.Date, nextCandle.Open)
				}

				grossCash := assetAmount * nextCandle.Open
				fee := grossCash * e.SellFeeRate
				netCash := grossCash - fee

				trades = append(trades, domain.Trade{
					ID: tradeID, Side: domain.SideSell, Date: nextCandle.Date,
					Price: nextCandle.Open, Amount: assetAmount, Fee: fee,
					TotalValue: grossCash, Reason: reason,
				})

				closedTrades++
				if netCash > entryNetCost {
					winningTrades++
				}

				holdingDays := daysBetween(entryDate, nextCandle.Date)
				returnPct := 0.0
				if entryNetCost > 0 {
					returnPct = (netCash - entryNetCost) / entryNetCost * 100
				}
				roundTrips = append(roundTrips, domain.RoundTrip{
					ID:              roundTripID,
					EntryDate:       entryDate,
					ExitDate:        nextCandle.Date,
					EntryPrice:      entryPrice,
					ExitPrice:       nextCandle.Open,
					Amount:          assetAmount,
					EntryCapitalIDR: entryCapital,
					HoldingDays:     holdingDays,
					ReturnPct:       returnPct,
					MFEPct:          pctChange(tradeMaxHigh, entryPrice),
					MAEPct:          pctChange(tradeMinLow, entryPrice),
					TotalFee:        entryFee + fee,
					ExitReason:      reason,
				})
				roundTripID++

				cash += netCash
				totalFees += fee
				assetAmount = 0
				entryPrice = 0
				entryNetCost = 0
				entryCapital = 0
				entryDate = ""
				entryFee = 0
				tradeMaxHigh = 0
				tradeMinLow = 0
				tradeID++
			}
		}
	}

	// ==========================================
	// EVALUASI AKHIR & OPEN POSITION
	// ==========================================
	finalCandle := clean[len(clean)-1]
	equity := cash + assetAmount*finalCandle.Close
	if equity > peakEquity {
		peakEquity = equity
	}
	if peakEquity > 0 {
		dd := (peakEquity - equity) / peakEquity * 100
		if dd > maxDrawdownPct {
			maxDrawdownPct = dd
		}
	}

	finalCapital := cash
	var openPos *domain.OpenPosition

	if assetAmount > 0 {
		// Posisi masih dipegang sampai candle terakhir, jadi high/low candle
		// terakhir ikut dihitung untuk MFE/MAE.
		if finalCandle.High > tradeMaxHigh {
			tradeMaxHigh = finalCandle.High
		}
		if finalCandle.Low < tradeMinLow {
			tradeMinLow = finalCandle.Low
		}

		// FinalCapital memakai valuasi gross (belum dikurangi fee jual),
		// karena posisi memang belum dijual. Nilai bersihnya tersedia di
		// OpenPosition.NetValueIDR.
		currentValueIDR := assetAmount * finalCandle.Close
		exitFee := currentValueIDR * e.SellFeeRate
		netValueIDR := currentValueIDR - exitFee
		unrealizedPnl := netValueIDR - entryNetCost
		unrealizedPct := 0.0
		if entryNetCost > 0 {
			unrealizedPct = unrealizedPnl / entryNetCost * 100
		}

		finalCapital = cash + currentValueIDR

		openPos = &domain.OpenPosition{
			Side:             "HOLD",
			Date:             entryDate,
			EntryPrice:       entryPrice,
			Amount:           assetAmount,
			EntryCapitalIDR:  entryCapital,
			EntryFee:         entryFee,
			CurrentPrice:     finalCandle.Close,
			CurrentValueIDR:  currentValueIDR,
			EstimatedExitFee: exitFee,
			NetValueIDR:      netValueIDR,
			UnrealizedPnlIDR: unrealizedPnl,
			UnrealizedPct:    unrealizedPct,
			HoldingDays:      daysBetween(entryDate, finalCandle.Date),
			MFEPct:           pctChange(tradeMaxHigh, entryPrice),
			MAEPct:           pctChange(tradeMinLow, entryPrice),
		}
	}

	// ==========================================
	// AGREGAT KUALITAS ENTRY (MFE / MAE / WAKTU)
	// ==========================================
	entriesCount := len(roundTrips)
	sumMFE, sumMAE := 0.0, 0.0
	sumHolding, sumTPDays := 0, 0
	tpCount := 0

	for _, rt := range roundTrips {
		sumMFE += rt.MFEPct
		sumMAE += rt.MAEPct
		sumHolding += rt.HoldingDays
		if rt.ExitReason == "TAKE_PROFIT" {
			sumTPDays += rt.HoldingDays
			tpCount++
		}
	}
	if openPos != nil {
		entriesCount++
		sumMFE += openPos.MFEPct
		sumMAE += openPos.MAEPct
	}

	avgMFE, avgMAE := 0.0, 0.0
	if entriesCount > 0 {
		avgMFE = sumMFE / float64(entriesCount)
		avgMAE = sumMAE / float64(entriesCount)
	}
	avgHoldingDays := 0.0
	if len(roundTrips) > 0 {
		avgHoldingDays = float64(sumHolding) / float64(len(roundTrips))
	}
	avgTimeToTPDays := 0.0
	if tpCount > 0 {
		avgTimeToTPDays = float64(sumTPDays) / float64(tpCount)
	}
	avgEntryCapital := 0.0
	if entriesCount > 0 {
		avgEntryCapital = entryCapitalSum / float64(entriesCount)
	}

	totalReturnPct := ((finalCapital - e.InitialCapital) / e.InitialCapital) * 100
	winRate := 0.0
	if closedTrades > 0 {
		winRate = float64(winningTrades) / float64(closedTrades) * 100
	}

	buyHoldReturnPct := 0.0
	if utils.IsFinitePositive(clean[0].Close) {
		buyHoldReturnPct = (finalCandle.Close - clean[0].Close) / clean[0].Close * 100
	}

	return &domain.BacktestResult{
		Pair:                 e.Pair,
		DaysBack:             e.DaysBack,
		StartDate:            clean[0].Date,
		EndDate:              finalCandle.Date,
		DataRows:             len(clean),
		InitialCapital:       e.InitialCapital,
		FinalCapital:         finalCapital,
		TotalReturnPct:       totalReturnPct,
		BuyHoldReturnPct:     buyHoldReturnPct,
		TotalTrades:          len(trades),
		ClosedTrades:         closedTrades,
		WinningTrades:        winningTrades,
		WinRate:              winRate,
		TotalFees:            totalFees,
		MaxDrawdownPct:       maxDrawdownPct,
		EntriesCount:         entriesCount,
		AvgMFEPct:            avgMFE,
		AvgMAEPct:            avgMAE,
		AvgHoldingDays:       avgHoldingDays,
		AvgTimeToTPDays:      avgTimeToTPDays,
		EntryCapitalAvgIDR:   avgEntryCapital,
		EntryCapitalMinIDR:   entryCapitalMin,
		EntryCapitalMaxIDR:   entryCapitalMax,
		EntryCapitalTotalIDR: entryCapitalSum,
		TakeProfitPct:        e.TakeProfitPct,
		StopLossPct:          e.StopLossPct,
		PositionSizePct:      e.PositionSizePct,
		BuyFeeRate:           e.BuyFeeRate,
		SellFeeRate:          e.SellFeeRate,
		Trades:               trades,
		RoundTrips:           roundTrips,
		OpenPosition:         openPos,
	}, nil
}

// pctChange menghitung perubahan persen dari base ke value.
func pctChange(value, base float64) float64 {
	if base == 0 || !utils.IsFinite(value) || !utils.IsFinite(base) {
		return 0
	}
	return (value - base) / base * 100
}

// exitReason mengembalikan "TAKE_PROFIT", "STOP_LOSS", atau "".
// TP dicek lebih dulu supaya perilaku lama (TP-only) tetap sama.
func (e *BacktestEngine) exitReason(close, entryPrice float64) string {
	if close >= entryPrice*(1+e.TakeProfitPct) {
		return "TAKE_PROFIT"
	}
	if e.StopLossPct > 0 && close <= entryPrice*(1-e.StopLossPct) {
		return "STOP_LOSS"
	}
	return ""
}

// normalizeCandles memvalidasi, mengurutkan, dan membuang duplikat candle.
// Untuk tanggal yang sama, baris terakhir dianggap paling baru.
func normalizeCandles(candles []chronoscalc.Candle) ([]chronoscalc.Candle, error) {
	sorted := make([]chronoscalc.Candle, len(candles))
	copy(sorted, candles)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Date < sorted[j].Date })

	out := sorted[:0]
	for _, c := range sorted {
		if c.Date == "" {
			return nil, fmt.Errorf("candle punya tanggal kosong")
		}
		if !utils.IsFinitePositive(c.Open) || !utils.IsFinitePositive(c.High) ||
			!utils.IsFinitePositive(c.Low) || !utils.IsFinitePositive(c.Close) {
			return nil, fmt.Errorf("candle %s punya OHLC tidak valid: O=%v H=%v L=%v C=%v",
				c.Date, c.Open, c.High, c.Low, c.Close)
		}
		if !utils.IsFiniteNonNegative(c.Volume) {
			return nil, fmt.Errorf("candle %s punya volume tidak valid: %v", c.Date, c.Volume)
		}
		if c.High < math.Max(c.Open, c.Close) || c.Low > math.Min(c.Open, c.Close) || c.High < c.Low {
			return nil, fmt.Errorf("candle %s punya relasi OHLC tidak valid: O=%v H=%v L=%v C=%v",
				c.Date, c.Open, c.High, c.Low, c.Close)
		}

		if len(out) > 0 && out[len(out)-1].Date == c.Date {
			out[len(out)-1] = c
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

// daysBetween menghitung selisih hari kalender antara dua tanggal YYYY-MM-DD.
func daysBetween(start, end string) int {
	t1, err1 := time.Parse("2006-01-02", start)
	t2, err2 := time.Parse("2006-01-02", end)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(t2.Sub(t1).Hours() / 24)
}
