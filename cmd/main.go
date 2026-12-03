package main

import (
	"flag"
	"fmt"
	"log"
	"strings"

	"backtest-idax/engine"
	"github.com/MinatoAka/go-utils/currency"
	utilsjson "github.com/MinatoAka/go-utils/json"
)

func main() {
	// 1. Definisi Flag (Parameter CLI)
	pairFlag := flag.String("pair", "bnbidr", "Pair yang akan di-backtest (contoh: bnbidr, ethidr)")
	daysFlag := flag.Int("days", 1825, "Jumlah hari ke belakang (default 5 tahun)")
	capitalFlag := flag.Float64("capital", 100000.0, "Modal awal dalam Rupiah")
	tpFlag := flag.Float64("tp", 0.05, "Take Profit dalam desimal (0.05 = 5%)")
	slFlag := flag.Float64("sl", 0, "Stop Loss dalam desimal (0 = nonaktif, 0.07 = 7%)")
	psFlag := flag.Float64("ps", 0.20, "Position Size dalam desimal (0.20 = 20% dari kas)")
	buyFeeFlag := flag.Float64("buy-fee", 0.002111, "Fee BUY dalam desimal (0.002111 = 0.2111%)")
	sellFeeFlag := flag.Float64("sell-fee", 0.004211, "Fee SELL dalam desimal (0.004211 = 0.4211%)")

	// 2. Parse Flag
	flag.Parse()

	pair := strings.ToLower(strings.TrimSpace(*pairFlag))
	daysBack := *daysFlag
	initialCapital := *capitalFlag
	takeProfitPct := *tpFlag
	stopLossPct := *slFlag
	positionSizePct := *psFlag

	// Ekstrak nama aset untuk tampilan (ethidr -> ETH)
	assetName := strings.ToUpper(strings.TrimSuffix(pair, "idr"))

	// 3. Tampilan Awal
	fmt.Printf("🚀 Memulai Backtest EMA Trend + TP/SL (Swing Mode)\n")
	fmt.Printf("Pair: %s | Periode: %d hari | Modal: %s\n",
		strings.ToUpper(pair), daysBack, currency.FormatRupiah(initialCapital))
	fmt.Printf("Fee BUY: %.4f%% | Fee SELL: %.4f%%\n",
		*buyFeeFlag*100, *sellFeeFlag*100)

	slText := "nonaktif"
	if stopLossPct > 0 {
		slText = fmt.Sprintf("%.1f%%", stopLossPct*100)
	}
	fmt.Printf("TP: %.1f%% | SL: %s | Position Size: %.0f%% | Eksekusi: Open Hari Berikutnya\n\n",
		takeProfitPct*100, slText, positionSizePct*100)

	// 4. Inisialisasi Engine
	eng := engine.NewBacktestEngine(pair, daysBack, initialCapital)
	eng.TakeProfitPct = takeProfitPct
	eng.StopLossPct = stopLossPct
	eng.PositionSizePct = positionSizePct
	eng.BuyFeeRate = *buyFeeFlag
	eng.SellFeeRate = *sellFeeFlag

	// 5. Jalankan Backtest
	result, err := eng.Run()
	if err != nil {
		log.Fatalf("❌ Backtest gagal: %v", err)
	}

	// 6. Tampilkan Hasil
	fmt.Println("==================================================")
	fmt.Println("📊 HASIL BACKTEST")
	fmt.Println("==================================================")
	fmt.Printf("Periode Data  : %s s/d %s (%d candle)\n",
		result.StartDate, result.EndDate, result.DataRows)
	fmt.Printf("Modal Awal    : %s\n", currency.FormatRupiah(result.InitialCapital))
	if result.EntriesCount > 0 {
		fmt.Printf("Modal/Entry   : %s rata-rata (min %s, max %s)\n",
			currency.FormatRupiah(result.EntryCapitalAvgIDR),
			currency.FormatRupiah(result.EntryCapitalMinIDR),
			currency.FormatRupiah(result.EntryCapitalMaxIDR))
	}
	fmt.Printf("Modal Akhir   : %s (mark-to-market)\n", currency.FormatRupiah(result.FinalCapital))

	// Warna untuk Return (Hijau jika profit, Merah jika rugi)
	returnColor := "\033[32m" // Hijau
	if result.TotalReturnPct < 0 {
		returnColor = "\033[31m" // Merah
	}
	fmt.Printf("Total Return  : %s%.2f%%\033[0m\n", returnColor, result.TotalReturnPct)
	fmt.Printf("Buy & Hold    : %.2f%%\n", result.BuyHoldReturnPct)
	fmt.Printf("Max Drawdown  : %.2f%%\n", result.MaxDrawdownPct)
	fmt.Printf("Total Fee     : %s\n", currency.FormatRupiah(result.TotalFees))

	fmt.Printf("Total Order   : %d (BUY+SELL)\n", result.TotalTrades)
	fmt.Printf("Posisi Tutup  : %d\n", result.ClosedTrades)
	if result.ClosedTrades > 0 {
		fmt.Printf("Win Rate      : %.2f%% (%d/%d)\n",
			result.WinRate, result.WinningTrades, result.ClosedTrades)
	} else {
		fmt.Printf("Win Rate      : 0.00%% (belum ada posisi tertutup)\n")
	}

	// Kualitas sinyal BUY: seberapa jauh harga sempat naik/turun setelah entry.
	if result.EntriesCount > 0 {
		fmt.Println("\n🎯 KUALITAS ENTRY (BUY)")
		fmt.Printf("Entri BUY     : %d (termasuk posisi open)\n", result.EntriesCount)
		fmt.Printf("Avg MFE       : %+.2f%% (potensi naik maksimal)\n", result.AvgMFEPct)
		fmt.Printf("Avg MAE       : %+.2f%% (drawdown entry)\n", result.AvgMAEPct)
		if result.ClosedTrades > 0 {
			fmt.Printf("Avg Holding   : %.1f hari (posisi tertutup)\n", result.AvgHoldingDays)
		}
		if result.AvgTimeToTPDays > 0 {
			fmt.Printf("Avg Time to TP: %.1f hari\n", result.AvgTimeToTPDays)
		}
	}

	// Tampilkan info Open Position
	if result.OpenPosition != nil {
		op := result.OpenPosition
		fmt.Println("\n📦 POSISI TERBUKA (OPEN POSITION)")
		fmt.Printf("Tanggal Beli    : %s (%d hari)\n", op.Date, op.HoldingDays)
		fmt.Printf("Modal Entry     : %s (gross, sebelum fee)\n", currency.FormatRupiah(op.EntryCapitalIDR))
		fmt.Printf("Jumlah Aset     : %.8f %s (Aset utuh, tidak berkurang)\n", op.Amount, assetName)
		fmt.Printf("Harga Beli      : %s\n", currency.FormatRupiah(op.EntryPrice))
		fmt.Printf("Harga Saat Ini  : %s\n", currency.FormatRupiah(op.CurrentPrice))
		fmt.Printf("Valuasi Saat Ini: %s (belum fee jual)\n", currency.FormatRupiah(op.CurrentValueIDR))
		fmt.Printf("Nilai Bersih    : %s (setelah estimasi fee jual)\n", currency.FormatRupiah(op.NetValueIDR))

		pnlColor := "\033[32m"
		if op.UnrealizedPnlIDR < 0 {
			pnlColor = "\033[31m"
		}
		fmt.Printf("PnL (net)       : %s%s (%+.2f%%)\033[0m\n",
			pnlColor, currency.FormatRupiah(op.UnrealizedPnlIDR), op.UnrealizedPct)
		fmt.Printf("MFE / MAE       : %+.2f%% / %+.2f%%\n", op.MFEPct, op.MAEPct)
		fmt.Printf("Status          : Masih di-HOLD (Menunggu TP %.1f%%)\n", result.TakeProfitPct*100)
	}

	// 7. Simpan Output JSON
	outputFile := fmt.Sprintf("backtest_%s_%dhari_tp%.1f_ps%.0f",
		pair, daysBack, takeProfitPct*100, positionSizePct*100)
	if stopLossPct > 0 {
		outputFile += fmt.Sprintf("_sl%.1f", stopLossPct*100)
	}
	outputFile += ".json"

	if err := utilsjson.WritePretty(outputFile, result); err != nil {
		log.Fatalf("❌ Gagal menyimpan hasil ke JSON: %v", err)
	} else {
		fmt.Printf("\n✅ Detail trade berhasil disimpan ke: %s\n", outputFile)
	}
}
