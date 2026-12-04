package strategy

import (
	"math"

	chronoscalc "github.com/MinatoAka/chronos-calc/v2"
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

	result, err := chronoscalc.EMATrend(candles)
	if err != nil {
		return SignalHold
	}

	if result.ShortEMA != nil && result.LongEMA != nil {
		diff := math.Abs(*result.ShortEMA - *result.LongEMA)
		scale := math.Max(math.Abs(*result.ShortEMA), math.Abs(*result.LongEMA))
		if scale > 0 && diff/scale < emaEqualEpsilon {
			return SignalHold
		}
	}

	switch result.Trend {
	case chronoscalc.TrendBullish:
		return SignalBuy
	case chronoscalc.TrendBearish:
		return SignalSell
	default:
		return SignalHold
	}
}
