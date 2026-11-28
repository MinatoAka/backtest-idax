package strategy

import (
	chronoscalc "github.com/MinatoAka/chronos-calc"
)

type Signal string

const (
	SignalBuy  Signal = "BUY"
	SignalSell Signal = "SELL"
	SignalHold Signal = "HOLD"
)

// EvaluateEMATrend mengevaluasi sinyal berdasarkan tren EMA20 vs EMA50.
// Membutuhkan minimal 50 candle sesuai requirement chronos-calc.
// BUY saat trend BULLISH, SELL saat trend BEARISH, HOLD saat NEUTRAL.
func EvaluateEMATrend(candles []chronoscalc.Candle) Signal {
	if len(candles) < 50 {
		return SignalHold
	}

	result := chronoscalc.ComputeEMATrend(candles)
	if result.Error != "" {
		return SignalHold
	}

	switch result.Trend {
	case "BULLISH":
		return SignalBuy
	case "BEARISH":
		return SignalSell
	default:
		return SignalHold
	}
}
