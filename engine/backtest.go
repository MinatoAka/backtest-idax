package engine

import (
	"fmt"
	"backtest-idax/api"
	"backtest-idax/domain"
	"backtest-idax/strategy"
)

type BacktestEngine struct {
	Pair           string
	DaysBack       int
	InitialCapital float64
	FeeRate        float64 // 0.01 = 1%
}

func NewBacktestEngine(pair string, daysBack int, initialCapital float64) *BacktestEngine {
	return &BacktestEngine{
		Pair:           pair,
		DaysBack:       daysBack,
		InitialCapital: initialCapital,
		FeeRate:        0.01, // Fee konservatif 1%
	}
}

func (e *BacktestEngine) Run() (*domain.BacktestResult, error) {
	candles, err := api.FetchOHLC(e.Pair, e.DaysBack)
	if err != nil {
		return nil, fmt.Errorf("gagal fetch OHLC: %w", err)
	}

	if len(candles) < 21 {
		return nil, fmt.Errorf("data candle tidak cukup (min 21 untuk EMA Cross), didapat: %d", len(candles))
	}

	cash := e.InitialCapital
	assetAmount := 0.0
	var trades []domain.Trade
	tradeID := 1

	for i := 21; i < len(candles); i++ {
		historicalData := candles[:i+1]
		currentCandle := historicalData[len(historicalData)-1]
		
		signal := strategy.EvaluateEMACross(historicalData)

		if signal == strategy.SignalBuy && assetAmount == 0 {
			fee := cash * e.FeeRate
			netCash := cash - fee
			amount := netCash / currentCandle.Close

			trades = append(trades, domain.Trade{
				ID:         tradeID,
				Side:       domain.SideBuy,
				Date:       currentCandle.Date,
				Price:      currentCandle.Close,
				Amount:     amount,
				Fee:        fee,
				TotalValue: netCash,
			})

			cash = 0
			assetAmount = amount
			tradeID++
		} else if signal == strategy.SignalSell && assetAmount > 0 {
			grossCash := assetAmount * currentCandle.Close
			fee := grossCash * e.FeeRate
			netCash := grossCash - fee

			trades = append(trades, domain.Trade{
				ID:         tradeID,
				Side:       domain.SideSell,
				Date:       currentCandle.Date,
				Price:      currentCandle.Close,
				Amount:     assetAmount,
				Fee:        fee,
				TotalValue: grossCash,
			})

			cash = netCash
			assetAmount = 0
			tradeID++
		}
	}

	// Force Liquidation di akhir periode jika masih hold aset
	finalCandle := candles[len(candles)-1]
	finalCapital := cash
	
	if assetAmount > 0 {
		grossCash := assetAmount * finalCandle.Close
		fee := grossCash * e.FeeRate
		finalCapital = grossCash - fee
		
		trades = append(trades, domain.Trade{
			ID:         tradeID,
			Side:       domain.SideSell,
			Date:       finalCandle.Date + " (Force Close)",
			Price:      finalCandle.Close,
			Amount:     assetAmount,
			Fee:        fee,
			TotalValue: grossCash,
		})
	}

	totalReturnPct := ((finalCapital - e.InitialCapital) / e.InitialCapital) * 100
	
	winningTrades := 0
	totalClosedTrades := 0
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
		Pair:           e.Pair,
		DaysBack:       e.DaysBack,
		InitialCapital: e.InitialCapital,
		FinalCapital:   finalCapital,
		TotalReturnPct: totalReturnPct,
		TotalTrades:    len(trades),
		WinRate:        winRate,
		Trades:         trades,
	}, nil
}