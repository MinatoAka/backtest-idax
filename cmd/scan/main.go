package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"

	"backtest-idax/api"
	"backtest-idax/domain"
	"backtest-idax/engine"
	chronoscalc "github.com/MinatoAka/chronos-calc/v2"
)

type scanConfig struct {
	Days         int
	Capital      float64
	TakeProfit   float64
	StopLoss     float64
	PositionSize float64
	MinDays      int
	MinEntries   int
	MinClosed    int
	MinTurnover  float64
	SplitRatio   float64
}

type scanResult struct {
	Pair               string
	Status             string // "ok" | "skip" | "error"
	Error              string
	DataRows           int
	Years              float64
	StartDate          string
	EndDate            string
	TotalReturnPct     float64
	ClosedReturnPct    float64
	ISReturnPct        float64
	OOSReturnPct       float64
	SplitOK            bool
	BuyHoldPct         float64
	MaxDrawdownPct     float64
	EntriesCount       int
	ClosedTrades       int
	WinRate            float64
	TotalFees          float64
	AvgMFEPct          float64
	AvgMAEPct          float64
	AvgHoldingDays     float64
	AvgTimeToTPDays    float64
	AvgRoundTripRetPct float64
	MedianRTPct        float64
	OpenPnlPct         float64
	AvgEntryCapitalIDR float64
	AvgTurnoverIDR     float64
}

func main() {
	daysFlag := flag.Int("days", 1825, "Jumlah hari ke belakang")
	capitalFlag := flag.Float64("capital", 100000.0, "Modal awal per pair")
	tpFlag := flag.Float64("tp", 0.05, "Take Profit (0.05 = 5%)")
	slFlag := flag.Float64("sl", 0, "Stop Loss (0 = nonaktif)")
	psFlag := flag.Float64("ps", 0.20, "Position Size (0.20 = 20% dari kas)")
	minDaysFlag := flag.Int("min-days", 365, "Minimal jumlah candle agar pair dihitung")
	minEntriesFlag := flag.Int("min-entries", 1, "Minimal jumlah entry BUY agar pair dihitung")
	minClosedFlag := flag.Int("min-closed", 0, "Minimal posisi tertutup agar pair dihitung")
	minTurnoverFlag := flag.Float64("min-turnover", 10_000_000, "Minimal rata-rata turnover harian (IDR, 0 = tanpa filter)")
	splitFlag := flag.Float64("split", 0.6, "Rasio data untuk in-sample (0 = nonaktif, 0.6 = 60% awal)")
	rankFlag := flag.String("rank", "return", "Urutkan: return | closed | oos | robust")
	workersFlag := flag.Int("workers", 6, "Jumlah worker fetch paralel")
	topFlag := flag.Int("top", 20, "Jumlah baris yang ditampilkan (0 = semua)")
	pairsFlag := flag.String("pairs", "", "Daftar pair dipisah koma; kosong = semua pair IDR aktif")
	csvFlag := flag.String("csv", "", "Path CSV hasil scan (kosong = tidak menulis CSV)")
	flag.Parse()

	cfg := scanConfig{
		Days:         *daysFlag,
		Capital:      *capitalFlag,
		TakeProfit:   *tpFlag,
		StopLoss:     *slFlag,
		PositionSize: *psFlag,
		MinDays:      *minDaysFlag,
		MinEntries:   *minEntriesFlag,
		MinClosed:    *minClosedFlag,
		MinTurnover:  *minTurnoverFlag,
		SplitRatio:   *splitFlag,
	}

	targets, err := resolveTargets(*pairsFlag)
	if err != nil {
		log.Fatalf("❌ Gagal mengambil daftar pair: %v", err)
	}
	if len(targets) == 0 {
		log.Fatal("❌ Tidak ada pair untuk dipindai")
	}

	workers := *workersFlag
	if workers < 1 {
		workers = 1
	}

	fmt.Printf("🔎 SCAN %d pair | %d hari | TP %.1f%% | SL %s | PS %.0f%% | min %d candle | min turnover %s\n",
		len(targets), cfg.Days, cfg.TakeProfit*100, formatSL(cfg.StopLoss),
		cfg.PositionSize*100, cfg.MinDays, formatIDR(cfg.MinTurnover))
	if cfg.SplitRatio > 0 && cfg.SplitRatio < 1 {
		fmt.Printf("   Split-sample: %.0f%% in-sample / %.0f%% out-of-sample | rank: %s\n",
			cfg.SplitRatio*100, (1-cfg.SplitRatio)*100, *rankFlag)
	}

	results := runScan(targets, cfg, workers)
	valid, skipped, failed := splitResults(results)

	sortResults(valid, *rankFlag)

	printTable(valid, *topFlag)
	fmt.Printf("\nSelesai: %d pair valid, %d di-skip, %d error.\n", len(valid), len(skipped), len(failed))
	if len(failed) > 0 {
		fmt.Println("\nContoh error:")
		limit := len(failed)
		if limit > 5 {
			limit = 5
		}
		for _, r := range failed[:limit] {
			fmt.Printf("  • %s: %s\n", strings.ToUpper(r.Pair), r.Error)
		}
	}

	if *csvFlag != "" {
		if err := writeCSV(*csvFlag, valid); err != nil {
			log.Fatalf("❌ Gagal menulis CSV: %v", err)
		}
		fmt.Printf("\n✅ CSV disimpan: %s\n", *csvFlag)
	}
}

func resolveTargets(pairsFlag string) ([]string, error) {
	if strings.TrimSpace(pairsFlag) != "" {
		var targets []string
		for _, p := range strings.Split(pairsFlag, ",") {
			p = strings.ToLower(strings.TrimSpace(p))
			if p != "" {
				targets = append(targets, p)
			}
		}
		sort.Strings(targets)
		return targets, nil
	}

	pairs, err := api.FetchPairs()
	if err != nil {
		return nil, err
	}

	var targets []string
	for _, p := range pairs {
		if p.BaseCurrency != "idr" || !p.Active() {
			continue
		}
		targets = append(targets, p.ID)
	}
	sort.Strings(targets)
	return targets, nil
}

func runScan(targets []string, cfg scanConfig, workers int) []scanResult {
	jobs := make(chan string)
	out := make(chan scanResult)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for pair := range jobs {
				out <- scanPair(pair, cfg)
			}
		}()
	}

	go func() {
		for _, pair := range targets {
			jobs <- pair
		}
		close(jobs)
		wg.Wait()
		close(out)
	}()

	results := make([]scanResult, 0, len(targets))
	for r := range out {
		results = append(results, r)
	}
	return results
}

func newEngine(cfg scanConfig, pair string) *engine.BacktestEngine {
	eng := engine.NewBacktestEngine(pair, cfg.Days, cfg.Capital)
	eng.TakeProfitPct = cfg.TakeProfit
	eng.StopLossPct = cfg.StopLoss
	eng.PositionSizePct = cfg.PositionSize
	return eng
}

func scanPair(pair string, cfg scanConfig) scanResult {
	candles, err := api.FetchOHLC(pair, cfg.Days)
	if err != nil {
		return scanResult{Pair: pair, Status: "error", Error: err.Error()}
	}
	if len(candles) < cfg.MinDays {
		return scanResult{
			Pair: pair, Status: "skip", DataRows: len(candles),
			Error: fmt.Sprintf("data %d candle < min %d", len(candles), cfg.MinDays),
		}
	}

	turnover := avgTurnoverIDR(candles, 30)
	if cfg.MinTurnover > 0 && turnover < cfg.MinTurnover {
		return scanResult{
			Pair: pair, Status: "skip", DataRows: len(candles), AvgTurnoverIDR: turnover,
			Error: fmt.Sprintf("turnover %.0f < min %.0f", turnover, cfg.MinTurnover),
		}
	}

	res, err := newEngine(cfg, pair).RunWithCandles(candles)
	if err != nil {
		return scanResult{Pair: pair, Status: "error", Error: err.Error()}
	}
	if res.EntriesCount < cfg.MinEntries {
		return scanResult{
			Pair: pair, Status: "skip", DataRows: len(candles), AvgTurnoverIDR: turnover,
			Error: fmt.Sprintf("entry %d < min %d", res.EntriesCount, cfg.MinEntries),
		}
	}
	if res.ClosedTrades < cfg.MinClosed {
		return scanResult{
			Pair: pair, Status: "skip", DataRows: len(candles), AvgTurnoverIDR: turnover,
			Error: fmt.Sprintf("closed trade %d < min %d", res.ClosedTrades, cfg.MinClosed),
		}
	}

	openPnl := 0.0
	if res.OpenPosition != nil {
		openPnl = res.OpenPosition.UnrealizedPct
	}

	r := scanResult{
		Pair:               pair,
		Status:             "ok",
		DataRows:           res.DataRows,
		Years:              float64(res.DataRows) / 365,
		StartDate:          res.StartDate,
		EndDate:            res.EndDate,
		TotalReturnPct:     res.TotalReturnPct,
		ClosedReturnPct:    closedOnlyReturnPct(res),
		BuyHoldPct:         res.BuyHoldReturnPct,
		MaxDrawdownPct:     res.MaxDrawdownPct,
		EntriesCount:       res.EntriesCount,
		ClosedTrades:       res.ClosedTrades,
		WinRate:            res.WinRate,
		TotalFees:          res.TotalFees,
		AvgMFEPct:          res.AvgMFEPct,
		AvgMAEPct:          res.AvgMAEPct,
		AvgHoldingDays:     res.AvgHoldingDays,
		AvgTimeToTPDays:    res.AvgTimeToTPDays,
		AvgRoundTripRetPct: avgRoundTripPct(res.RoundTrips),
		MedianRTPct:        medianRoundTripPct(res.RoundTrips),
		OpenPnlPct:         openPnl,
		AvgEntryCapitalIDR: res.EntryCapitalAvgIDR,
		AvgTurnoverIDR:     turnover,
	}

	// Validasi out-of-sample: jalankan periode awal dan akhir secara terpisah.
	// Pair yang hanya cuan di satu rezim pasar ditandai SplitOK=false.
	if cfg.SplitRatio > 0 && cfg.SplitRatio < 1 {
		cut := int(float64(len(candles)) * cfg.SplitRatio)
		if cut >= 60 && len(candles)-cut >= 60 {
			isRes, isErr := newEngine(cfg, pair).RunWithCandles(candles[:cut])
			oosRes, oosErr := newEngine(cfg, pair).RunWithCandles(candles[cut:])
			if isErr == nil && oosErr == nil {
				r.ISReturnPct = isRes.TotalReturnPct
				r.OOSReturnPct = oosRes.TotalReturnPct
				r.SplitOK = true
			}
		}
	}

	return r
}

// closedOnlyReturnPct menghitung return dari posisi yang sudah terealisasi
// saja. Posisi terbuka dikembalikan ke harga pokok, jadi tidak ikut
// mark-to-market yang bisa membuat hasil terlihat bagus/jelek sesaat.
func closedOnlyReturnPct(res *domain.BacktestResult) float64 {
	equity := res.FinalCapital
	if res.OpenPosition != nil {
		equity -= res.OpenPosition.CurrentValueIDR
		equity += res.OpenPosition.Amount * res.OpenPosition.EntryPrice
	}
	if res.InitialCapital <= 0 {
		return 0
	}
	return (equity/res.InitialCapital - 1) * 100
}

func avgRoundTripPct(rts []domain.RoundTrip) float64 {
	if len(rts) == 0 {
		return 0
	}
	sum := 0.0
	for _, rt := range rts {
		sum += rt.ReturnPct
	}
	return sum / float64(len(rts))
}

func medianRoundTripPct(rts []domain.RoundTrip) float64 {
	if len(rts) == 0 {
		return 0
	}
	vals := make([]float64, len(rts))
	for i, rt := range rts {
		vals[i] = rt.ReturnPct
	}
	sort.Float64s(vals)
	mid := len(vals) / 2
	if len(vals)%2 == 1 {
		return vals[mid]
	}
	return (vals[mid-1] + vals[mid]) / 2
}

func sortResults(valid []scanResult, rank string) {
	score := func(r scanResult) float64 {
		switch rank {
		case "closed":
			return r.ClosedReturnPct
		case "oos":
			if !r.SplitOK {
				return math.Inf(-1)
			}
			return r.OOSReturnPct
		case "robust":
			if !r.SplitOK {
				return math.Inf(-1)
			}
			return math.Min(r.ISReturnPct, r.OOSReturnPct)
		default:
			return r.TotalReturnPct
		}
	}
	sort.SliceStable(valid, func(i, j int) bool {
		return score(valid[i]) > score(valid[j])
	})
}

func splitResults(results []scanResult) (valid, skipped, failed []scanResult) {
	for _, r := range results {
		switch r.Status {
		case "ok":
			valid = append(valid, r)
		case "skip":
			skipped = append(skipped, r)
		default:
			failed = append(failed, r)
		}
	}
	return valid, skipped, failed
}

func printTable(valid []scanResult, top int) {
	if len(valid) == 0 {
		fmt.Println("Tidak ada pair yang lolos filter.")
		return
	}
	if top <= 0 || top > len(valid) {
		top = len(valid)
	}

	fmt.Printf("%-4s %-10s %8s %8s %8s %8s %7s %4s %4s %7s %7s %7s %7s %8s %6s\n",
		"Rank", "Pair", "Ret%", "Closed%", "IS%", "OOS%", "MDD%", "Ent", "Cls", "AvgRT", "MedRT", "MFE%", "MAE%", "EntryRp", "TP(d)")
	fmt.Println(strings.Repeat("-", 130))
	for i := 0; i < top; i++ {
		r := valid[i]
		isStr, oosStr := "-", "-"
		if r.SplitOK {
			isStr = fmt.Sprintf("%.2f", r.ISReturnPct)
			oosStr = fmt.Sprintf("%.2f", r.OOSReturnPct)
		}
		fmt.Printf("%-4d %-10s %8.2f %8.2f %8s %8s %7.2f %4d %4d %7.2f %7.2f %7.2f %7.2f %8s %6.1f\n",
			i+1, strings.ToUpper(r.Pair), r.TotalReturnPct, r.ClosedReturnPct, isStr, oosStr,
			r.MaxDrawdownPct, r.EntriesCount, r.ClosedTrades, r.AvgRoundTripRetPct,
			r.MedianRTPct, r.AvgMFEPct, r.AvgMAEPct, formatIDRShort(r.AvgEntryCapitalIDR), r.AvgTimeToTPDays)
	}
}

func writeCSV(path string, results []scanResult) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	header := []string{
		"rank", "pair", "status", "data_rows", "years", "start_date", "end_date",
		"total_return_pct", "closed_return_pct", "is_return_pct", "oos_return_pct", "split_ok",
		"buy_hold_pct", "max_drawdown_pct",
		"entries", "closed_trades", "win_rate", "total_fees",
		"avg_mfe_pct", "avg_mae_pct", "avg_holding_days", "avg_time_to_tp_days",
		"avg_round_trip_return_pct", "median_round_trip_return_pct", "open_pnl_pct",
		"avg_entry_capital_idr", "avg_turnover_idr",
	}
	if err := w.Write(header); err != nil {
		return err
	}

	for i, r := range results {
		row := []string{
			strconv.Itoa(i + 1),
			r.Pair,
			r.Status,
			strconv.Itoa(r.DataRows),
			formatFloat(r.Years),
			r.StartDate,
			r.EndDate,
			formatFloat(r.TotalReturnPct),
			formatFloat(r.ClosedReturnPct),
			formatFloat(r.ISReturnPct),
			formatFloat(r.OOSReturnPct),
			strconv.FormatBool(r.SplitOK),
			formatFloat(r.BuyHoldPct),
			formatFloat(r.MaxDrawdownPct),
			strconv.Itoa(r.EntriesCount),
			strconv.Itoa(r.ClosedTrades),
			formatFloat(r.WinRate),
			formatFloat(r.TotalFees),
			formatFloat(r.AvgMFEPct),
			formatFloat(r.AvgMAEPct),
			formatFloat(r.AvgHoldingDays),
			formatFloat(r.AvgTimeToTPDays),
			formatFloat(r.AvgRoundTripRetPct),
			formatFloat(r.MedianRTPct),
			formatFloat(r.OpenPnlPct),
			formatFloat(r.AvgEntryCapitalIDR),
			formatFloat(r.AvgTurnoverIDR),
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	return w.Error()
}

func avgTurnoverIDR(candles []chronoscalc.Candle, n int) float64 {
	if len(candles) == 0 {
		return 0
	}
	start := len(candles) - n
	if start < 0 {
		start = 0
	}
	sum := 0.0
	for _, c := range candles[start:] {
		sum += c.Close * c.Volume
	}
	return sum / float64(len(candles)-start)
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', 4, 64)
}

// formatIDRShort memampatkan nominal Rupiah agar muat di tabel scan.
func formatIDRShort(v float64) string {
	if v <= 0 {
		return "-"
	}
	switch {
	case v >= 1_000_000_000:
		return fmt.Sprintf("%.1fM", v/1_000_000_000)
	case v >= 1_000_000:
		return fmt.Sprintf("%.1fjt", v/1_000_000)
	case v >= 1_000:
		return fmt.Sprintf("%.0frb", v/1_000)
	default:
		return fmt.Sprintf("%.0f", v)
	}
}

func formatSL(v float64) string {
	if v <= 0 {
		return "nonaktif"
	}
	return fmt.Sprintf("%.1f%%", v*100)
}

func formatIDR(v float64) string {
	if v <= 0 {
		return "tanpa filter"
	}
	if v >= 1_000_000_000 {
		return fmt.Sprintf("Rp %.1f miliar", v/1_000_000_000)
	}
	if v >= 1_000_000 {
		return fmt.Sprintf("Rp %.1f jt", v/1_000_000)
	}
	return fmt.Sprintf("Rp %.0f", v)
}
