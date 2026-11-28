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
	BuyFeeRate      float64 // Fee Taker BUY Indodax: 0.2111%
	SellFeeRate     float64 // Fee Taker SELL Indodax: 0.4211%
	TakeProfitPct   float64 // Target profit (rekomendasi min 0.64%)
	PositionSizePct float64 // Persentase modal per trade
}

func NewBacktestEngine(pair string, daysBack int, initialCapital float64) *BacktestEngine {
	return &BacktestEngine{
		Pair:            pair,
		DaysBack:        daysBack,
		InitialCapital:  initialCapital,
		BuyFeeRate:      0.002111,
		SellFeeRate:     0.004211,
		TakeProfitPct:   0.03,     // Default TP 3%
		PositionSizePct: 0.25,     // 25% modal per trade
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
	if len(candles) < 51 { // Butuh min 51 agar bisa akses i+1
		return nil, fmt.Errorf("data candle tidak cukup (min 51), didapat: %d", len(candles))
	}

	cash := e.InitialCapital
	assetAmount := 0.0
	entryPrice := 0.0
	var trades []domain.Trade
	tradeID := 1

	// Loop berhenti di len(candles)-1 agar aman mengakses candles[i+1]
	for i := 50; i < len(candles)-1; i++ {
		historicalData := candles[:i+1]
		currentCandle := candles[i]
		nextCandle := candles[i+1] // Harga Open hari berikutnya untuk eksekusi

		if assetAmount == 0 {
			signal := strategy.EvaluateEMATrend(historicalData)
			if signal == strategy.SignalBuy {
				// EKSEKUSI BUY: Gunakan Open hari berikutnya
				execPrice := nextCandle.Open
				
				tradeCapital := cash * e.PositionSizePct
				fee := tradeCapital * e.BuyFeeRate
				netCapital := tradeCapital - fee
				amount := netCapital / execPrice

				trades = append(trades, domain.Trade{
					ID: tradeID, Side: domain.SideBuy, Date: nextCandle.Date,
					Price: execPrice, Amount: amount, Fee: fee, TotalValue: netCapital,
				})

				cash = cash - tradeCapital
				assetAmount = amount
				entryPrice = execPrice
				tradeID++
			}
		} else {
			// Cek Take Profit berdasarkan Close hari ini
			tpPrice := entryPrice * (1 + e.TakeProfitPct)

			// Jika Close hari ini sudah menembus TP, eksekusi jual di Open hari berikutnya
			if currentCandle.Close >= tpPrice {
				execPrice := nextCandle.Open
				
				grossCash := assetAmount * execPrice
				fee := grossCash * e.SellFeeRate
				netCash := grossCash - fee

				trades = append(trades, domain.Trade{
					ID: tradeID, Side: domain.SideSell, Date: nextCandle.Date,
					Price: execPrice, Amount: assetAmount, Fee: fee, TotalValue: grossCash,
				})

				cash = cash + netCash
				assetAmount = 0
				entryPrice = 0
				tradeID++
			}
		}
	}

	// ==========================================
	// EVALUASI AKHIR (Tanpa mencatat ke Trade Log)
	// ==========================================
	finalCandle := candles[len(candles)-1]
	finalCapital := cash
	
	// Jika masih pegang koin di hari terakhir, hitung nilainya untuk Modal Akhir
	if assetAmount > 0 {
		grossCash := assetAmount * finalCandle.Close
		fee := grossCash * e.SellFeeRate
		netCash := grossCash - fee
		finalCapital = cash + netCash
	}

	totalReturnPct := ((finalCapital - e.InitialCapital) / e.InitialCapital) * 100
	winningTrades, totalClosedTrades := 0, 0
	for i := 0; i < len(trades)-1; i += 2 {
		if trades[i].Side == domain.SideBuy && trades[i+1].Side == domain.SideSell {
			totalClosedTrades++
			buyNetValue := trades[i].TotalValue
			sellNetValue := trades[i+1].TotalValue - trades[i+1].Fee
			if sellNetValue > buyNetValue {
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
