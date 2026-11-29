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
	psFlag := flag.Float64("ps", 0.20, "Position Size dalam desimal (0.20 = 20% dari kas)")
	
	// 2. Parse Flag
	flag.Parse()

	pair := strings.ToLower(*pairFlag)
	daysBack := *daysFlag
	initialCapital := *capitalFlag
	takeProfitPct := *tpFlag
	positionSizePct := *psFlag

	// Ekstrak nama aset untuk tampilan (ethidr -> ETH)
	assetName := strings.ToUpper(strings.Replace(pair, "idr", "", 1))

	// 3. Tampilan Awal
	fmt.Printf("🚀 Memulai Backtest EMA Trend + TP (Swing Mode) | Go 1.26\n")
	fmt.Printf("Pair: %s | Periode: %d hari | Modal: %s\n", 
		strings.ToUpper(pair), daysBack, currency.FormatRupiah(initialCapital))
	fmt.Printf("Fee BUY: 0.2111%% | Fee SELL: 0.4211%% (Indodax Taker)\n")
	fmt.Printf("TP: %.1f%% | Position Size: %.0f%% | Eksekusi: Open Hari Berikutnya\n\n", 
		takeProfitPct*100, positionSizePct*100)

	// 4. Inisialisasi Engine
	eng := engine.NewBacktestEngine(pair, daysBack, initialCapital)
	eng.TakeProfitPct = takeProfitPct
	eng.PositionSizePct = positionSizePct

	// 5. Jalankan Backtest
	result, err := eng.Run()
	if err != nil {
		log.Fatalf("❌ Backtest gagal: %v", err)
	}

	// 6. Tampilkan Hasil
	fmt.Println("==================================================")
	fmt.Println("📊 HASIL BACKTEST")
	fmt.Println("==================================================")
	fmt.Printf("Modal Awal    : %s\n", currency.FormatRupiah(result.InitialCapital))
	fmt.Printf("Modal Akhir   : %s\n", currency.FormatRupiah(result.FinalCapital))
	
	// Warna untuk Return (Hijau jika profit, Merah jika rugi)
	returnColor := "\033[32m" // Hijau
	if result.TotalReturnPct < 0 {
		returnColor = "\033[31m" // Merah
	}
	fmt.Printf("Total Return  : %s%.2f%%\033[0m\n", returnColor, result.TotalReturnPct)
	
	openTradeCount := 0
	if result.OpenPosition != nil {
		openTradeCount = 1
	}
	fmt.Printf("Total Trade   : %d kali (tertutup)\n", result.TotalTrades - openTradeCount)
	fmt.Printf("Win Rate      : %.2f%%\n", result.WinRate)

	// Tampilkan info Open Position
	if result.OpenPosition != nil {
		fmt.Println("\n📦 POSISI TERBUKA (OPEN POSITION)")
		fmt.Printf("Tanggal Beli    : %s\n", result.OpenPosition.Date)
		fmt.Printf("Jumlah Aset     : %.8f %s (Aset utuh, tidak berkurang)\n", result.OpenPosition.Amount, assetName)
		fmt.Printf("Harga Beli      : %s\n", currency.FormatRupiah(result.OpenPosition.EntryPrice))
		fmt.Printf("Harga Saat Ini  : %s\n", currency.FormatRupiah(result.OpenPosition.CurrentPrice))
		fmt.Printf("Valuasi Saat Ini: %s\n", currency.FormatRupiah(result.OpenPosition.CurrentValueIDR))
		fmt.Printf("Status          : Masih di-HOLD (Menunggu TP %.1f%%)\n", takeProfitPct*100)
	}

	// 7. Simpan Output JSON
	outputFile := fmt.Sprintf("backtest_%s_%dhari_tp%.1f_ps%.0f.json", 
		pair, daysBack, takeProfitPct*100, positionSizePct*100)
	
	err = utilsjson.WritePretty(outputFile, result)
	if err != nil {
		log.Fatalf("❌ Gagal menyimpan hasil ke JSON: %v", err)
	} else {
	    fmt.Printf("\n✅ Detail trade berhasil disimpan ke: %s\n", outputFile)
	}
}
