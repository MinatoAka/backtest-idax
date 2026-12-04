package api

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	chronoscalc "github.com/MinatoAka/chronos-calc/v2"
)

func unixAt(y int, m time.Month, d int) int64 {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix()
}

func validRawCandle() rawCandle {
	return rawCandle{
		Time:   float64(unixAt(2026, 1, 1)),
		Open:   float64(100),
		High:   float64(110),
		Low:    float64(90),
		Close:  float64(105),
		Volume: float64(12),
	}
}

func TestToCandleValid(t *testing.T) {
	r := validRawCandle()
	now := unixAt(2026, 1, 10)

	c, ok := toCandle("btcidr", r, now)
	if !ok {
		t.Fatal("candle valid ditolak")
	}
	if c.Date != "2026-01-01" {
		t.Fatalf("Date = %q, want 2026-01-01", c.Date)
	}
	if c.Pair != "btcidr" || c.Open != 100 || c.High != 110 || c.Low != 90 || c.Close != 105 || c.Volume != 12 {
		t.Fatalf("candle tidak sesuai: %+v", c)
	}
}

func TestToCandleRejectsInvalid(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*rawCandle)
	}{
		{"open nol", func(r *rawCandle) { r.Open = float64(0) }},
		{"high negatif", func(r *rawCandle) { r.High = float64(-1) }},
		{"low negatif", func(r *rawCandle) { r.Low = float64(-1) }},
		{"close nol", func(r *rawCandle) { r.Close = float64(0) }},
		{"time nol", func(r *rawCandle) { r.Time = float64(0) }},
		{"time negatif", func(r *rawCandle) { r.Time = float64(-100) }},
		{"time string sampah", func(r *rawCandle) { r.Time = "bukan-angka" }},
		{"volume negatif", func(r *rawCandle) { r.Volume = float64(-1) }},
		{"high di bawah low", func(r *rawCandle) { r.High = float64(80) }},
		{"high di bawah open", func(r *rawCandle) { r.High = float64(99) }},
		{"low di atas close", func(r *rawCandle) { r.Low = float64(106) }},
		{"open NaN", func(r *rawCandle) { r.Open = math.NaN() }},
		{"close Inf", func(r *rawCandle) { r.Close = math.Inf(1) }},
		{"volume Inf", func(r *rawCandle) { r.Volume = math.Inf(1) }},
	}

	now := unixAt(2026, 1, 10)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := validRawCandle()
			tc.mutate(&r)
			if _, ok := toCandle("btcidr", r, now); ok {
				t.Fatalf("candle invalid diterima: %+v", r)
			}
		})
	}
}

func TestToCandleRequiresClosedCandle(t *testing.T) {
	r := validRawCandle()
	openTime := int64(r.Time.(float64))

	// Masih berjalan: window 24 jam belum lewat.
	if _, ok := toCandle("btcidr", r, openTime+candleWindowSeconds-1); ok {
		t.Fatal("candle yang belum tutup diterima")
	}
	// Tepat saat window selesai: candle sudah tutup, harus diterima.
	if _, ok := toCandle("btcidr", r, openTime+candleWindowSeconds); !ok {
		t.Fatal("candle yang sudah tutup ditolak")
	}
}

func TestToCandleAcceptsMillisecondTimestamp(t *testing.T) {
	r := validRawCandle()
	r.Time = float64(unixAt(2026, 1, 1) * 1000)
	now := unixAt(2026, 1, 10)

	c, ok := toCandle("btcidr", r, now)
	if !ok {
		t.Fatal("timestamp milidetik ditolak")
	}
	if c.Date != "2026-01-01" {
		t.Fatalf("Date = %q, want 2026-01-01", c.Date)
	}
}

func TestNormalizeCandlesSortsAndDedupes(t *testing.T) {
	mk := func(date string, close float64) chronoscalc.Candle {
		return chronoscalc.Candle{Date: date, Pair: "btcidr", Open: close, High: close, Low: close, Close: close, Volume: 1}
	}
	in := []chronoscalc.Candle{
		mk("2026-01-03", 300),
		mk("2026-01-01", 100),
		mk("2026-01-02", 200),
		mk("2026-01-02", 250), // duplikat, baris terakhir menang
	}

	out := normalizeCandles(in)
	if len(out) != 3 {
		t.Fatalf("len = %d, want 3", len(out))
	}
	if out[0].Date != "2026-01-01" || out[1].Date != "2026-01-02" || out[2].Date != "2026-01-03" {
		t.Fatalf("urutan salah: %+v", out)
	}
	if out[1].Close != 250 {
		t.Fatalf("duplikat tidak memakai baris terakhir: got %v", out[1].Close)
	}
}

func TestSanitizeCandlesDropsBrokenBody(t *testing.T) {
	mk := func(date string, o, h, l, c float64) chronoscalc.Candle {
		return chronoscalc.Candle{Date: date, Pair: "paxgidr", Open: o, High: h, Low: l, Close: c, Volume: 1}
	}

	in := []chronoscalc.Candle{
		mk("2022-09-03", 25_000_000, 25_500_000, 24_800_000, 25_200_000),
		mk("2022-09-04", 25_200_000, 25_600_000, 25_000_000, 25_400_000),
		// Baris rusak: open/low = 1 padahal harga puluhan juta.
		mk("2022-09-05", 1, 25_556_999, 1, 25_556_999),
		mk("2022-09-06", 25_400_000, 25_700_000, 25_300_000, 25_500_000),
		mk("2022-09-07", 25_500_000, 25_800_000, 25_400_000, 25_600_000),
	}

	out := sanitizeCandles(in)
	if len(out) != 4 {
		t.Fatalf("len = %d, want 4 (candle rusak harus dibuang): %+v", len(out), out)
	}
	for _, c := range out {
		if c.Date == "2022-09-05" {
			t.Fatal("candle dengan open/low = 1 masih lolos")
		}
	}
}

func TestSanitizeCandlesClampsHugeWick(t *testing.T) {
	mk := func(date string, o, h, l, c float64) chronoscalc.Candle {
		return chronoscalc.Candle{Date: date, Pair: "xautidr", Open: o, High: h, Low: l, Close: c, Volume: 1}
	}

	in := []chronoscalc.Candle{
		mk("2024-12-11", 44_000_000, 44_500_000, 43_500_000, 44_100_000),
		mk("2024-12-12", 44_100_000, 44_300_000, 43_800_000, 44_000_000),
		// High 1 miliar: jelas salah, bukan pergerakan pasar. Body tetap wajar,
		// jadi candle dipertahankan tapi wick-nya dipotong.
		mk("2024-12-13", 44_000_000, 1_000_000_000, 41_800_000, 41_883_000),
		mk("2024-12-14", 41_883_000, 42_200_000, 41_500_000, 42_000_000),
		mk("2024-12-15", 42_000_000, 42_300_000, 41_700_000, 42_100_000),
	}

	out := sanitizeCandles(in)
	if len(out) != len(in) {
		t.Fatalf("len = %d, want %d; candle dengan body wajar jangan dibuang", len(out), len(in))
	}
	for _, c := range out {
		if c.Date != "2024-12-13" {
			continue
		}
		if c.High >= 1_000_000_000 {
			t.Fatalf("High tidak dipotong: %v", c.High)
		}
		if c.High < math.Max(c.Open, c.Close) {
			t.Fatalf("High (%v) < body (%v)", c.High, math.Max(c.Open, c.Close))
		}
	}
}

func TestSanitizeCandlesKeepsSustainedMove(t *testing.T) {
	mk := func(date string, o, h, l, c float64) chronoscalc.Candle {
		return chronoscalc.Candle{Date: date, Pair: "dfgidr", Open: o, High: h, Low: l, Close: c, Volume: 1}
	}

	// Kenaikan besar tapi dikonfirmasi candle berikutnya: harus dipertahankan.
	in := []chronoscalc.Candle{
		mk("2026-01-01", 100, 110, 95, 100),
		mk("2026-01-02", 100, 180, 100, 175),
		mk("2026-01-03", 175, 200, 170, 195),
		mk("2026-01-04", 195, 210, 190, 205),
	}

	out := sanitizeCandles(in)
	if len(out) != len(in) {
		t.Fatalf("len = %d, want %d; pergerakan asli jangan dibuang", len(out), len(in))
	}
	for i := range in {
		if out[i] != in[i] {
			t.Fatalf("candle %d berubah: got %+v, want %+v", i, out[i], in[i])
		}
	}
}

func TestFetchOHLCRejectsBadInput(t *testing.T) {
	if _, err := FetchOHLC("", 100); err == nil {
		t.Fatal("pair kosong seharusnya error")
	}
	if _, err := FetchOHLC("btcidr", 0); err == nil {
		t.Fatal("daysBack 0 seharusnya error")
	}
	if _, err := FetchOHLC("btcidr", -5); err == nil {
		t.Fatal("daysBack negatif seharusnya error")
	}
}

func TestToFloat64(t *testing.T) {
	cases := []struct {
		in   interface{}
		want float64
	}{
		{float64(1.5), 1.5},
		{"2.5", 2.5},
		{json.Number("3.5"), 3.5},
		{nil, 0},
		{true, 0},
	}
	for _, c := range cases {
		if got := toFloat64(c.in); got != c.want {
			t.Errorf("toFloat64(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
