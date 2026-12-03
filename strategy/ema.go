package strategy

import (
	"math"

	chronoscalc "github.com/MinatoAka/chronos-calc"
)

type Signal string

const (
	SignalBuy  Signal = "BUY"
	SignalSell Signal = "SELL"
	SignalHold Signal = "HOLD"
)

// emaEqualEpsilon — selisih relatif EMA20 vs EMA50 di bawah ini dianggap
// datar. Library memakai perbandingan float ketat, sehingga pasar sideway
// bisa terklasifikasi BULLISH/BEARISH hanya karena noise pembulatan.
const emaEqualEpsilon = 1e-9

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

	if result.EMA20 != nil && result.EMA50 != nil {
		diff := math.Abs(*result.EMA20 - *result.EMA50)
		scale := math.Max(math.Abs(*result.EMA20), math.Abs(*result.EMA50))
		if scale > 0 && diff/scale < emaEqualEpsilon {
			return SignalHold
		}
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
