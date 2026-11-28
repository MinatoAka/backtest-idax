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

func EvaluateEMACross(candles []chronoscalc.Candle) Signal {
	if len(candles) < 21 {
		return SignalHold
	}

	result := chronoscalc.ComputeEMACross(candles)
	if result.Error != "" {
		return SignalHold
	}

	switch result.CrossType {
	case "BULLISH_CROSS":
		return SignalBuy
	case "BEARISH_CROSS":
		return SignalSell
	default:
		return SignalHold
	}
}