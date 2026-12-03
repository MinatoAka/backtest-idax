# backtest-idax

[![Go Test](https://github.com/MinatoAka/backtest-idax/actions/workflows/go.yml/badge.svg)](https://github.com/MinatoAka/backtest-idax/actions/workflows/go.yml)

Backtester sederhana untuk pair IDR di Indodax dengan strategi **EMA Trend + Take Profit / Stop Loss**. Data candle harian diambil dari endpoint TradingView History Indodax, lalu sinyal dieksekusi di **open hari berikutnya** (tanpa lookahead).

## Fitur

- Hanya memakai **candle yang sudah tutup** — candle hari berjalan tidak ikut dihitung.
- Data divalidasi (OHLC, volume, timestamp), diurutkan, dan dibebaskan dari duplikat.
- Sinyal dari `chronos-calc`: BUY saat EMA20 > EMA50, HOLD saat netral.
- Take profit dan stop loss opsional, dieksekusi di open hari berikutnya.
- Position sizing per entry (persentase dari kas), sisa kas tetap idle.
- Fee beli/jual bisa diatur lewat flag.
- Metrik kualitas entry: **MFE/MAE**, waktu sampai TP, dan detail per round trip.
- Hasil lengkap disimpan ke JSON: daftar order, round trips, open position, fee, drawdown, dan benchmark buy & hold.
- Validasi konfigurasi: modal, TP, SL, position size, dan fee ditolak kalau tidak masuk akal.

## Menjalankan

```bash
# Lihat semua flag
go run cmd/main.go -help

# Default: BNBIDR, 1825 hari, TP 5%, position size 20%
go run ./cmd

# Pair dan periode lain
go run ./cmd -pair ethidr -days 730

# Dengan stop loss 7%
go run ./cmd -pair bnbidr -days 1825 -tp 0.05 -sl 0.07 -ps 0.2

# Fee kustom (desimal)
go run ./cmd -buy-fee 0.002111 -sell-fee 0.004211
```

Flag yang tersedia:

| Flag | Default | Arti |
|---|---:|---|
| `-pair` | `bnbidr` | Pair Indodax |
| `-days` | `1825` | Jumlah hari ke belakang |
| `-capital` | `100000` | Modal awal (Rupiah) |
| `-tp` | `0.05` | Take profit (0.05 = 5%) |
| `-sl` | `0` | Stop loss (0 = nonaktif) |
| `-ps` | `0.20` | Position size dari kas per entry |
| `-buy-fee` | `0.002111` | Fee beli |
| `-sell-fee` | `0.004211` | Fee jual |

## Metodologi

1. Ambil candle harian, buang candle yang belum tutup.
2. Mulai evaluasi setelah 50 candle (kebutuhan EMA50).
3. Sinyal dibaca dari **close** candle ke-`i`.
4. Eksekusi dilakukan di **open** candle ke-`i+1`.
5. TP/SL dicek dari close; eksekusi tetap di open berikutnya (gap bisa membuat harga eksekusi lebih buruk).
6. Posisi yang masih terbuka di akhir periode dinilai **mark-to-market** (belum dikurangi fee jual). Nilai bersih dan PnL neto tersedia di `open_position`.
7. **MFE** (Maximum Favorable Excursion) = kenaikan maksimum dari harga entry memakai High harian selama posisi dipegang. **MAE** (Maximum Adverse Excursion) = penurunan maksimum memakai Low harian. Keduanya dihitung sampai candle sinyal exit, bukan sampai candle eksekusi.

## Membaca hasil

| Field | Arti |
|---|---|
| `total_trades` | Jumlah order (BUY + SELL) |
| `closed_trades` | Jumlah posisi yang sudah ditutup (jumlah SELL) |
| `winning_trades` | Posisi tertutup yang profit setelah fee |
| `win_rate` | `winning_trades / closed_trades` |
| `total_fees` | Total fee beli + jual |
| `max_drawdown_pct` | Drawdown maksimum mark-to-market |
| `buy_hold_return_pct` | Return beli-di-awal-hold-sampai-akhir |
| `final_capital` | Kas + nilai pasar posisi terbuka |
| `entries_count` | Jumlah entry BUY, termasuk yang masih open |
| `entry_capital_avg_idr` | Rata-rata nominal modal per entry (gross, sebelum fee) |
| `entry_capital_min_idr` | Nominal entry terkecil |
| `entry_capital_max_idr` | Nominal entry terbesar |
| `entry_capital_total_idr` | Total nominal yang pernah dialokasikan ke semua entry |
| `trades[].capital_idr` | Nominal modal order BUY (gross, sebelum fee) |
| `round_trips[].entry_capital_idr` | Nominal modal saat entry untuk round trip tersebut |
| `open_position.entry_capital_idr` | Nominal modal entry posisi yang masih terbuka |
| `avg_mfe_pct` | Rata-rata potensi naik maksimal setelah entry |
| `avg_mae_pct` | Rata-rata drawdown maksimal setelah entry |
| `avg_holding_days` | Rata-rata lama posisi tertutup |
| `avg_time_to_tp_days` | Rata-rata waktu sampai TP (hanya trade TP) |
| `round_trips` | Detail per entry: tanggal, modal, harga, MFE/MAE, return, lama hold, alasan exit |
| `open_position.mfe_pct` / `mae_pct` | MFE/MAE posisi yang masih terbuka sampai akhir data |

Nominal per entry berubah mengikuti kas yang tersedia: entry pertama = `position_size x modal awal`, entry berikutnya = `position_size x kas saat itu`. Karena profit/loss mempengaruhi kas, nominal entry bisa naik/turun antar trade. Nilai `capital_idr` adalah modal **gross** (sebelum fee); `total_value` di order BUY adalah modal **net** setelah fee.

MFE/MAE membantu menilai kualitas sinyal BUY tanpa mengubah aturan exit: sinyal bagus biasanya punya MFE besar dan MAE kecil. `avg_time_to_tp_days` menunjukkan berapa lama sinyal perlu waktu sampai TP.

## Keterbatasan

- Strategi hanya memakai tren EMA20 vs EMA50; belum ada volume, ATR, atau filter regime.
- **Exit sengaja hanya lewat TP** (dan SL opsional). Sinyal BEARISH tidak dipakai sebagai exit karena fokus backtest ini adalah menguji kualitas sinyal BUY, bukan strategi exit.
- Belum ada slippage, antrean order, atau batas likuiditas.
- Backtest ini alat bantu, bukan jaminan hasil.

## Development

```bash
gofmt -l .
go build ./...
go vet ./...
go test -count=1 ./...
```

CI menjalankan test, vet, dan pengecekan format.
