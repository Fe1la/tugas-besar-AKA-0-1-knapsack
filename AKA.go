package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// 0/1 Knapsack - Optimasi Portofolio Saham dari folder "stocks"
//
// Kompleksitas:
//   - Membaca data : O(F * R)  (F = jumlah file, R = rata-rata baris per file)
//   - Knapsack DP  : O(n * W)  waktu dan ruang (n = saham kandidat, W = modal)
//
// Format file yang dibaca (Kaggle Stock Market Dataset), satu file per ticker:
//   Date,Open,High,Low,Close,Adj Close,Volume
//
// Cara menjalankan (dari folder yang berisi AKA.go dan folder stocks):
//   go run AKA.go                     -> folder "stocks", modal 10000
//   go run AKA.go stocks 25000        -> folder "stocks", modal 25000
//   go run AKA.go "C:\data\stocks" 25000  -> path lengkap folder
//
// Pemetaan ke knapsack:
//   Biaya  (weight) = harga Close terakhir x LembarPerPaket, dibulatkan (USD)
//   Return (value)  = estimasi keuntungan setahun per paket
//                   = Biaya x (rata-rata return harian x HariBursaSetahun)
//   Kapasitas       = modal
//
// Semua variabel dideklarasikan eksplisit dengan "var" (tanpa short declaration).

const (
	FolderDefault    = "stocks"
	ModalDefault     = 10000
	LembarPerPaket   = 10
	HariBursaSetahun = 252

	// Batas jumlah saham kandidat agar tabel DP tidak terlalu besar.
	// Isi 0 untuk memakai semua saham yang ada di folder.
	BatasKandidat = 50

	// Batas jumlah sel tabel DP (n x W) untuk melindungi memori.
	BatasSelDP = 100000000
)

// Saham merepresentasikan satu item pada knapsack.
type Saham struct {
	Kode   string
	Harga  float64 // harga Close terakhir per lembar
	Biaya  int     // weight : modal untuk 1 paket (LembarPerPaket lembar)
	Return int     // value  : estimasi keuntungan setahun dari 1 paket
}

// maks mengembalikan nilai terbesar dari a dan b.
func maks(a int, b int) int {
	if a > b {
		return a
	}
	return b
}

// cariKolom mencari indeks kolom bernama nama pada baris header.
// Mengembalikan -1 jika tidak ditemukan.
func cariKolom(header []string, nama string) int {
	var i int
	var bersih string

	for i = 0; i < len(header); i++ {
		bersih = strings.TrimSpace(strings.Trim(header[i], "\"\uFEFF"))
		if strings.EqualFold(bersih, nama) {
			return i
		}
	}
	return -1
}

// bacaSaham membaca satu file CSV dan menghitung Biaya serta Return.
// Mengembalikan false jika file tidak valid atau saham tidak layak
// (data kosong, return historis <= 0, atau biaya melebihi modal).
// Kompleksitas: O(R) untuk R baris data.
func bacaSaham(jalur string, kode string, modal int) (Saham, bool) {
	var hasil Saham
	var file *os.File
	var err error
	var scanner *bufio.Scanner
	var baris string
	var kolom []string
	var idxClose int
	var adaHeader bool
	var nilai float64
	var sebelumnya float64
	var adaSebelumnya bool
	var terakhir float64
	var totalReturn float64
	var jumlahReturn int
	var rataHarian float64
	var biayaFloat float64
	var untung float64

	file, err = os.Open(jalur)
	if err != nil {
		return hasil, false
	}
	defer file.Close()

	scanner = bufio.NewScanner(file)
	idxClose = -1

	for scanner.Scan() {
		baris = strings.TrimSpace(scanner.Text())
		if baris == "" {
			continue
		}
		kolom = strings.Split(baris, ",")

		// Baris pertama yang tidak kosong dianggap header
		if !adaHeader {
			adaHeader = true
			idxClose = cariKolom(kolom, "Close")
			if idxClose < 0 {
				return hasil, false
			}
			continue
		}

		if idxClose >= len(kolom) {
			continue
		}
		nilai, err = strconv.ParseFloat(strings.TrimSpace(kolom[idxClose]), 64)
		// Lewati baris rusak: gagal parse, NaN, atau harga <= 0
		if err != nil || nilai != nilai || nilai <= 0 {
			continue
		}

		if adaSebelumnya {
			totalReturn = totalReturn + (nilai/sebelumnya - 1)
			jumlahReturn++
		}
		sebelumnya = nilai
		adaSebelumnya = true
		terakhir = nilai
	}

	if scanner.Err() != nil || jumlahReturn == 0 {
		return hasil, false
	}

	rataHarian = totalReturn / float64(jumlahReturn)
	biayaFloat = terakhir * LembarPerPaket
	untung = biayaFloat * rataHarian * HariBursaSetahun

	hasil.Kode = kode
	hasil.Harga = terakhir
	hasil.Biaya = int(biayaFloat + 0.5)
	hasil.Return = int(untung + 0.5)

	// Saham yang tidak menguntungkan atau tidak muat di modal dilewati
	if hasil.Biaya <= 0 || hasil.Biaya > modal || hasil.Return <= 0 {
		return hasil, false
	}
	return hasil, true
}

// cariFolder menentukan lokasi folder data. Urutan pencarian:
//  1. relatif terhadap lokasi terminal (atau path lengkap jika diberikan)
//  2. relatif terhadap lokasi file AKA.go
//
// Jika keduanya tidak ada, folder aslinya dikembalikan agar pesan error jelas.
func cariFolder(folder string) string {
	var info os.FileInfo
	var err error
	var file string
	var ok bool
	var alternatif string

	info, err = os.Stat(folder)
	if err == nil && info.IsDir() {
		return folder
	}

	_, file, _, ok = runtime.Caller(0)
	if ok {
		alternatif = filepath.Join(filepath.Dir(file), folder)
		info, err = os.Stat(alternatif)
		if err == nil && info.IsDir() {
			return alternatif
		}
	}
	return folder
}

// bacaFolder membaca semua file .csv di folder dan mengembalikan
// daftar saham kandidat beserta statistik pembacaan.
func bacaFolder(folder string, modal int) ([]Saham, int, int) {
	var daftar []Saham
	var entri []os.DirEntry
	var e os.DirEntry
	var err error
	var nama string
	var kode string
	var s Saham
	var ok bool
	var jumlahFile int
	var dilewati int
	var mutlak string
	var lokasi string

	entri, err = os.ReadDir(folder)
	if err != nil {
		mutlak, _ = filepath.Abs(folder)
		lokasi, _ = os.Getwd()
		fmt.Println("Gagal membuka folder :", mutlak)
		fmt.Println("Terminal berada di   :", lokasi)
		fmt.Println("Jalankan dengan path lengkap, contoh:")
		fmt.Println("  go run AKA.go \"C:\\lokasi\\folder\\stocks\" 10000")
		return daftar, 0, 0
	}

	for _, e = range entri {
		if e.IsDir() {
			continue
		}
		nama = e.Name()
		if strings.ToLower(filepath.Ext(nama)) != ".csv" {
			continue
		}
		jumlahFile++

		kode = strings.TrimSuffix(nama, filepath.Ext(nama))
		s, ok = bacaSaham(filepath.Join(folder, nama), kode, modal)
		if !ok {
			dilewati++
			continue
		}
		daftar = append(daftar, s)

		if BatasKandidat > 0 && len(daftar) >= BatasKandidat {
			break
		}
	}
	return daftar, jumlahFile, dilewati
}

// knapsack menyelesaikan 0/1 knapsack dengan Dynamic Programming
// bottom-up dan mengembalikan total return maksimum serta indeks
// saham yang terpilih.
func knapsack(daftar []Saham, modal int) (int, []int) {
	var n int
	var i int
	var w int
	var biaya int
	var nilai int
	var dp [][]int
	var terpilih []int
	var l int
	var r int

	n = len(daftar)

	// dp[i][w] = return maksimum memakai i saham pertama dengan modal w
	// Alokasi tabel: O(n * W)
	dp = make([][]int, n+1)
	for i = 0; i <= n; i++ {
		dp[i] = make([]int, modal+1)
	}

	// Pengisian tabel: dua loop bersarang -> n * W iterasi => O(n * W)
	for i = 1; i <= n; i++ {
		biaya = daftar[i-1].Biaya
		nilai = daftar[i-1].Return
		for w = 0; w <= modal; w++ {
			// Opsi 1: saham ke-i tidak dibeli
			dp[i][w] = dp[i-1][w]
			// Opsi 2: saham ke-i dibeli (jika modal cukup)
			if biaya <= w {
				dp[i][w] = maks(dp[i][w], dp[i-1][w-biaya]+nilai)
			}
		}
	}

	// Backtracking untuk mencari saham terpilih: O(n)
	terpilih = []int{}
	w = modal
	for i = n; i >= 1; i-- {
		if dp[i][w] != dp[i-1][w] {
			terpilih = append(terpilih, i-1)
			w = w - daftar[i-1].Biaya
		}
	}

	// Balik urutan agar sesuai urutan data awal: O(n)
	l = 0
	r = len(terpilih) - 1
	for l < r {
		terpilih[l], terpilih[r] = terpilih[r], terpilih[l]
		l++
		r--
	}

	return dp[n][modal], terpilih
}

func main() {
	var folder string
	var modal int
	var err error
	var daftar []Saham
	var jumlahFile int
	var dilewati int
	var totalReturn int
	var terpilih []int
	var totalBiaya int
	var idx int
	var s Saham

	folder = FolderDefault
	modal = ModalDefault

	if len(os.Args) > 1 {
		folder = os.Args[1]
	}
	if len(os.Args) > 2 {
		modal, err = strconv.Atoi(os.Args[2])
		if err != nil || modal <= 0 {
			fmt.Println("Modal harus berupa bilangan bulat positif")
			return
		}
	}

	folder = cariFolder(folder)

	fmt.Println("=== Optimasi Portofolio Saham (0/1 Knapsack) ===")
	fmt.Println("Folder data    :", folder)
	fmt.Println("Modal tersedia :", modal)

	daftar, jumlahFile, dilewati = bacaFolder(folder, modal)

	fmt.Println("File CSV dibaca:", jumlahFile)
	fmt.Println("Saham dilewati :", dilewati, "(data tidak valid / return <= 0 / biaya > modal)")
	fmt.Println("Kandidat saham :", len(daftar))
	fmt.Println()

	if len(daftar) == 0 {
		fmt.Println("Tidak ada saham yang layak diproses.")
		return
	}
	if (len(daftar)+1)*(modal+1) > BatasSelDP {
		fmt.Println("Ukuran tabel DP terlalu besar. Kecilkan modal atau BatasKandidat.")
		return
	}

	totalReturn, terpilih = knapsack(daftar, modal)

	totalBiaya = 0
	fmt.Println("Saham terpilih:")
	for _, idx = range terpilih {
		s = daftar[idx]
		totalBiaya = totalBiaya + s.Biaya
		fmt.Printf(" - %-8s | harga: %9.2f | biaya: %6d | return/tahun: %6d\n",
			s.Kode, s.Harga, s.Biaya, s.Return)
	}

	fmt.Println()
	fmt.Println("Total biaya        :", totalBiaya)
	fmt.Println("Sisa modal         :", modal-totalBiaya)
	fmt.Println("Total return maks. :", totalReturn)
}
