package engine

import (
	"fmt"
	"backtest-idax/api"
	"backtest-idax/domain"
	"backtest-idax/strategy"
	chronoscalc "github.com/MinatoAka/chronos-calc"
)

type BacktestEngine struct {
	Pair            string
	DaysBack        int
	InitialCapital  float64
	FeeRate         float64 // 0.01 = 1%
	TakeProfitPct   float64 // 0.05 = 5% TP dari harga beli
}

func NewBacktestEngine(pair string, daysBack int, initialCapital float64) *BacktestEngine {
	return &BacktestEngine{
		Pair:           pair,
		DaysBack:       daysBack,
		InitialCapital: initialCapital,
		FeeRate:        0.01, // Fee konservatif 1%
		TakeProfitPct:  0.05, // Default TP 5%
	}
}

func (e *BacktestEngine) Run() (*domain.BacktestResult, error) {
	candles, err := api.FetchOHLC(e.Pair, e.DaysBack)
	if err != nil {
		return nil, fmt.Errorf("gagal fetch OHLC: %w", err)
	}
	return e.RunWithCandles(candles)
}

func (e *BacktestEngine) RunWithCandles(candles []chronoscalc.Candle) (*domain.BacktestResult, error) {
	if len(candles) < 50 {
		return nil, fmt.Errorf("data candle tidak cukup (min 50 untuk EMA Trend), didapat: %d", len(candles))
	}

	cash := e.InitialCapital
	assetAmount := 0.0
	entryPrice := 0.0 // Harga saat BUY, untuk hitung TP
	var trades []domain.Trade
	tradeID := 1

	// Mulai dari index 50 karena ComputeEMATrend butuh min 50 candle
	for i := 50; i < len(candles); i++ {
		historicalData := candles[:i+1]
		currentCandle := historicalData[len(historicalData)-1]

		// === STATE 1: Belum punya aset -> cari sinyal BUY dari EMA Trend ===
		if assetAmount == 0 {
			signal := strategy.EvaluateEMATrend(historicalData)
			if signal == strategy.SignalBuy {
				fee := cash * e.FeeRate
				netCash := cash - fee
				amount := netCash / currentCandle.Close

				trades = append(trades, domain.Trade{
					ID: tradeID, Side: domain.SideBuy, Date: currentCandle.Date,
					Price: currentCandle.Close, Amount: amount, Fee: fee, TotalValue: netCash,
				})

				cash = 0
				assetAmount = amount
				entryPrice = currentCandle.Close // Simpan harga entry untuk hitung TP
				tradeID++
			}
		} else {
			// === STATE 2: Sudah punya aset -> cek Take Profit ===
			tpPrice := entryPrice * (1 + e.TakeProfitPct)
			
			// SELL jika harga close >= target TP
			if currentCandle.Close >= tpPrice {
				grossCash := assetAmount * currentCandle.Close
				fee := grossCash * e.FeeRate
				netCash := grossCash - fee

				trades = append(trades, domain.Trade{
					ID: tradeID, Side: domain.SideSell, Date: currentCandle.Date,
					Price: currentCandle.Close, Amount: assetAmount, Fee: fee, TotalValue: grossCash,
				})

				cash = netCash
				assetAmount = 0
				entryPrice = 0
				tradeID++
			}
			// Jika belum kena TP, HOLD (tidak ada sinyal SELL dari indikator)
		}
	}

	// Force Liquidation di akhir periode jika masih hold aset (belum kena TP)
	finalCandle := candles[len(candles)-1]
	finalCapital := cash
	if assetAmount > 0 {
		grossCash := assetAmount * finalCandle.Close
		fee := grossCash * e.FeeRate
		finalCapital = grossCash - fee
		trades = append(trades, domain.Trade{
			ID: tradeID, Side: domain.SideSell, Date: finalCandle.Date + " (Force Close)",
			Price: finalCandle.Close, Amount: assetAmount, Fee: fee, TotalValue: grossCash,
		})
	}

	totalReturnPct := ((finalCapital - e.InitialCapital) / e.InitialCapital) * 100
	winningTrades, totalClosedTrades := 0, 0
	for i := 0; i < len(trades)-1; i += 2 {
		if trades[i].Side == domain.SideBuy && trades[i+1].Side == domain.SideSell {
			totalClosedTrades++
			if trades[i+1].TotalValue > trades[i].TotalValue {
				winningTrades++
			}
		}
	}
	winRate := 0.0
	if totalClosedTrades > 0 {
		winRate = float64(winningTrades) / float64(totalClosedTrades) * 100
	}

	return &domain.BacktestResult{
		Pair: e.Pair, DaysBack: e.DaysBack, InitialCapital: e.InitialCapital,
		FinalCapital: finalCapital, TotalReturnPct: totalReturnPct,
		TotalTrades: len(trades), WinRate: winRate, Trades: trades,
	}, nil
}
