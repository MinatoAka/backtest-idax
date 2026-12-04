package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"backtest-idax/utils"
	chronoscalc "github.com/MinatoAka/chronos-calc/v2"
	"github.com/MinatoAka/myhttp"
)

const (
	dateLayout          = "2006-01-02"
	candleWindowSeconds = int64(24 * 60 * 60)
	millisThreshold     = int64(1e11) // timestamp > ini dianggap milidetik
)

// rawCandle adalah bentuk mentah satu baris respons TradingView History.
type rawCandle struct {
	Time   interface{} `json:"Time"`
	Open   interface{} `json:"Open"`
	High   interface{} `json:"High"`
	Low    interface{} `json:"Low"`
	Close  interface{} `json:"Close"`
	Volume interface{} `json:"Volume"`
}

// ohlcClient adalah shared client khusus untuk fetch data OHLC (TradingView History).
var ohlcClient = myhttp.New(
	myhttp.WithRetry(3, 1*time.Second),
	myhttp.WithRateLimit(5),
	myhttp.WithTimeout(15*time.Second),
	myhttp.WithDNS(""),
	myhttp.WithUserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"),
)

// FetchOHLC mengambil data candle harian dari endpoint TradingView History Indodax.
//
// Hanya candle yang sudah tutup yang dikembalikan. Candle hari berjalan masih
// bergerak, jadi tidak boleh ikut dihitung sebagai data final backtest.
// Hasil selalu terurut naik berdasarkan tanggal dan bebas duplikat.
func FetchOHLC(pair string, daysBack int) ([]chronoscalc.Candle, error) {
	pair = strings.ToLower(strings.TrimSpace(pair))
	if pair == "" {
		return nil, errors.New("pair tidak boleh kosong")
	}
	if daysBack <= 0 {
		return nil, fmt.Errorf("daysBack harus > 0, didapat: %d", daysBack)
	}

	now := time.Now().UTC()
	// Bulatkan ke awal hari agar rentang konsisten dan candle hari ini
	// (yang belum tutup) bisa dikenali lalu dibuang.
	to := now.Truncate(24 * time.Hour)
	from := to.AddDate(0, 0, -daysBack)

	query := url.Values{}
	query.Set("symbol", pair)
	query.Set("tf", "1D")
	query.Set("from", strconv.FormatInt(from.Unix(), 10))
	query.Set("to", strconv.FormatInt(to.Unix(), 10))
	endpoint := "https://indodax.com/tradingview/history_v2?" + query.Encode()

	req, err := http.NewRequest("GET", endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")

	resp, err := ohlcClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		limit := len(body)
		if limit > 100 {
			limit = 100
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body[:limit]))
	}

	var rawCandles []rawCandle
	decoder := json.NewDecoder(resp.Body)
	decoder.UseNumber()
	if err := decoder.Decode(&rawCandles); err != nil {
		return nil, err
	}

	candles := make([]chronoscalc.Candle, 0, len(rawCandles))
	for _, r := range rawCandles {
		if c, ok := toCandle(pair, r, now.Unix()); ok {
			candles = append(candles, c)
		}
	}

	candles = normalizeCandles(candles)
	candles = sanitizeCandles(candles)
	if len(candles) == 0 {
		return nil, fmt.Errorf("tidak ada candle valid untuk %s", strings.ToUpper(pair))
	}
	return candles, nil
}

// toCandle memvalidasi satu baris API dan mengubahnya menjadi Candle.
// Baris ditolak kalau timestamp tidak valid, OHLC tidak positif, volume negatif,
// relasi OHLC tidak konsisten, atau candle-nya belum tutup.
func toCandle(pair string, r rawCandle, now int64) (chronoscalc.Candle, bool) {
	o := toFloat64(r.Open)
	h := toFloat64(r.High)
	l := toFloat64(r.Low)
	c := toFloat64(r.Close)
	v := toFloat64(r.Volume)
	t := toFloat64(r.Time)

	if !utils.IsFinitePositive(o) || !utils.IsFinitePositive(h) ||
		!utils.IsFinitePositive(l) || !utils.IsFinitePositive(c) {
		return chronoscalc.Candle{}, false
	}
	if !utils.IsFiniteNonNegative(v) {
		return chronoscalc.Candle{}, false
	}
	if !utils.IsFinite(t) || t <= 0 {
		return chronoscalc.Candle{}, false
	}

	ts := int64(t)
	if ts > millisThreshold {
		ts /= 1000
	}
	if ts <= 0 {
		return chronoscalc.Candle{}, false
	}

	if h < l || h < math.Max(o, c) || l > math.Min(o, c) {
		return chronoscalc.Candle{}, false
	}
	// Candle yang window 24 jamnya belum lewat masih berjalan (partial).
	if ts+candleWindowSeconds > now {
		return chronoscalc.Candle{}, false
	}

	return chronoscalc.Candle{
		Date:   time.Unix(ts, 0).UTC().Format(dateLayout),
		Pair:   pair,
		Open:   o,
		High:   h,
		Low:    l,
		Close:  c,
		Volume: v,
	}, true
}

// normalizeCandles mengurutkan candle naik berdasarkan tanggal dan membuang
// duplikat. Untuk tanggal yang sama, data terakhir di slice dianggap paling baru.
func normalizeCandles(candles []chronoscalc.Candle) []chronoscalc.Candle {
	if len(candles) < 2 {
		return candles
	}

	sorted := make([]chronoscalc.Candle, len(candles))
	copy(sorted, candles)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Date < sorted[j].Date })

	out := sorted[:0]
	for _, c := range sorted {
		if len(out) > 0 && out[len(out)-1].Date == c.Date {
			out[len(out)-1] = c // duplikat: pakai baris terakhir
			continue
		}
		out = append(out, c)
	}
	return out
}

// sanitizeCandles membersihkan candle yang harganya mustahil dibanding tetangganya.
//
// Endpoint Indodax sesekali mengembalikan baris rusak, misalnya Open/Low = 1
// saat harga asli puluhan juta, atau High = 1 miliar saat harga 44 juta. Kalau
// dipakai apa adanya, backtest bisa mengeksekusi order di harga palsu dan
// MFE/MAE jadi tidak masuk akal.
//
// Aturannya:
//   - Kalau Open/Close keluar dari band wajar, harga eksekusi tidak bisa
//     dipercaya, jadi candle dibuang.
//   - Kalau hanya High/Low yang ekstrem, candle tetap dipakai tapi wick-nya
//     dipotong ke batas band. Ini mempertahankan pergerakan close yang asli
//     tanpa menghitung wick tipis yang tidak realistis.
//
// Kalau kedua tetangga tersedia, band-nya 2x dari close terdekat/terjauh.
// Untuk candle di ujung data (hanya punya satu tetangga), band-nya 5x supaya
// pergerakan besar terakhir yang asli tidak ikut dibuang.
func sanitizeCandles(candles []chronoscalc.Candle) []chronoscalc.Candle {
	if len(candles) < 2 {
		return candles
	}

	out := make([]chronoscalc.Candle, 0, len(candles))
	for i, c := range candles {
		hasPrev := i > 0
		hasNext := i < len(candles)-1

		var prev, next float64
		if hasPrev {
			prev = candles[i-1].Close
		}
		if hasNext {
			next = candles[i+1].Close
		}

		var lo, hi, factor float64
		switch {
		case hasPrev && hasNext:
			lo = math.Min(prev, next)
			hi = math.Max(prev, next)
			factor = 2
		case hasPrev:
			lo, hi, factor = prev, prev, 5
		case hasNext:
			lo, hi, factor = next, next, 5
		default:
			out = append(out, c)
			continue
		}

		if lo <= 0 || hi <= 0 {
			continue
		}
		minAllowed := lo / factor
		maxAllowed := hi * factor

		// Body (Open/Close) menentukan harga eksekusi. Kalau salah satu
		// kelihatan mustahil, seluruh candle tidak layak dipakai.
		if c.Open < minAllowed || c.Open > maxAllowed ||
			c.Close < minAllowed || c.Close > maxAllowed {
			continue
		}

		// Wick boleh lebih ekstrem, tapi kalau melewati band tetangga itu
		// lebih mungkin bad tick daripada harga yang bisa ditradingkan.
		if c.High > maxAllowed {
			c.High = maxAllowed
		}
		if c.High < math.Max(c.Open, c.Close) {
			c.High = math.Max(c.Open, c.Close)
		}
		if c.Low < minAllowed {
			c.Low = minAllowed
		}
		if c.Low > math.Min(c.Open, c.Close) {
			c.Low = math.Min(c.Open, c.Close)
		}

		out = append(out, c)
	}
	return out
}

// CheckEMABullish memvalidasi apakah tren EMA saat ini Bullish.
func CheckEMABullish(candles []chronoscalc.Candle) bool {
	if len(candles) < 50 {
		return false
	}
	result, err := chronoscalc.EMATrend(candles)
	if err != nil {
		return false
	}
	return result.Trend == chronoscalc.TrendBullish
}

// toFloat64 mengonversi berbagai tipe data JSON ke float64.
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

	if resp.StatusCode != http.StatusOK {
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
