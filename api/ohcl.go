package api

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"backtest-idax/utils" // <-- DIPERBAIKI: Menyesuaikan dengan nama modul baru
	chronoscalc "github.com/MinatoAka/chronos-calc"
	"github.com/MinatoAka/myhttp"
)

// ohlcClient adalah shared client khusus untuk fetch data OHLC (TradingView History).
var ohlcClient = myhttp.New(
	myhttp.WithRetry(3, 1*time.Second),
	myhttp.WithRateLimit(5),
	myhttp.WithTimeout(15*time.Second),
	myhttp.WithDNS(""),
	myhttp.WithUserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"),
)

// FetchOHLC mengambil data candle harian dari endpoint TradingView History Indodax.
func FetchOHLC(pair string, daysBack int) ([]chronoscalc.Candle, error) {
	now := time.Now().Unix()
	from := now - (int64(daysBack) * 86400)
	url := fmt.Sprintf("https://indodax.com/tradingview/history_v2?symbol=%s&tf=1D&from=%d&to=%d", pair, from, now)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")

	resp, err := ohlcClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		limit := len(body)
		if limit > 100 {
			limit = 100
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body[:limit]))
	}

	type RawCandle struct {
		Time   interface{} `json:"Time"`
		Open   interface{} `json:"Open"`
		High   interface{} `json:"High"`
		Low    interface{} `json:"Low"`
		Close  interface{} `json:"Close"`
		Volume interface{} `json:"Volume"`
	}

	var rawCandles []RawCandle
	decoder := json.NewDecoder(resp.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&rawCandles); err != nil {
		return nil, err
	}

	var candles []chronoscalc.Candle
	for _, r := range rawCandles {
		o := toFloat64(r.Open)
		h := toFloat64(r.High)
		l := toFloat64(r.Low)
		c := toFloat64(r.Close)
		v := toFloat64(r.Volume)
		t := toFloat64(r.Time)

		// Validasi ketat menggunakan utils yang sudah ada
		if !utils.IsFinitePositive(o) || !utils.IsFinitePositive(h) || !utils.IsFinitePositive(l) || !utils.IsFinitePositive(c) || !utils.IsFinitePositive(v) {
			continue
		}

		// Validasi logika OHLC
		if h < l || h < math.Max(o, c) || l > math.Min(o, c) || v < 0 {
			continue
		}

		candles = append(candles, chronoscalc.Candle{
			Date:   time.Unix(int64(t), 0).UTC().Format("2006-01-02"),
			Pair:   pair,
			Open:   o,
			High:   h,
			Low:    l,
			Close:  c,
			Volume: v,
		})
	}

	return candles, nil
}

// CheckEMABullish memvalidasi apakah tren EMA saat ini Bullish.
func CheckEMABullish(candles []chronoscalc.Candle) bool {
	if len(candles) < 50 {
		return false
	}
	result := chronoscalc.ComputeEMATrend(candles)
	return result.Error == "" && result.Trend == "BULLISH"
}

// toFloat64 mengonversi berbagai tipe data JSON ke float64
func toFloat64(val interface{}) float64 {
	switch v := val.(type) {
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	case json.Number:
		f, _ := v.Float64()
		return f
	default:
		return 0
	}
}

// GetServerTime mengambil jam server Indodax untuk update log live.
func GetServerTime() (time.Time, error) {
	req, err := http.NewRequest("GET", "https://indodax.com/api/server_time", nil)
	if err != nil {
		return time.Time{}, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")

	resp, err := ohlcClient.Do(req)
	if err != nil {
		return time.Time{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		limit := len(body)
		if limit > 100 {
			limit = 100
		}
		return time.Time{}, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body[:limit]))
	}

	var raw struct {
		Timezone   string `json:"timezone"`
		ServerTime int64  `json:"server_time"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return time.Time{}, err
	}

	var sec int64
	var nsec int64
	if raw.ServerTime > 1000000000000 {
		sec = raw.ServerTime / 1000
		nsec = (raw.ServerTime % 1000) * 1000000
	} else {
		sec = raw.ServerTime
		nsec = 0
	}

	return time.Unix(sec, nsec).UTC(), nil
}

func LiveServerTime() (string, error) {
	t, err := GetServerTime()
	if err != nil {
		return "", err
	}
	return t.Format("2006/01/02 15:04:05 UTC"), nil
}