// dbf2csv — converter file DBF (dBase III) menjadi CSV.
//
// Cara pakai:
//
//	# Satu file, output di folder yang sama (nama ikut file DBF):
//	dbf2csv file.dbf
//	dbf2csv -file=CONTOH.DBF
//
//	# Satu file, output ke folder (nama ikut file DBF):
//	dbf2csv -file=CONTOH.DBF -o=d:\file\
//
//	# Satu file, output dengan nama yang ditentukan:
//	dbf2csv -file=CONTOH.DBF -o=d:\file\RESULT.csv
//
//	# Satu folder: semua file .dbf di folder itu dikonversi,
//	# nama CSV ikut nama file DBF-nya:
//	dbf2csv -dir=e:\filedbf\ -o=d:\fileresult\
//
//	# Output ke layar (stdout):
//	dbf2csv file.dbf -
//
// Aturan menentukan -o:
//   - Diakhiri \ atau /  -> dianggap folder; nama file CSV ikut nama DBF.
//   - Sudah ada dan berupa folder -> dianggap folder.
//   - Selain itu -> dianggap path file .csv.
//   - Mode folder: -o selalu dianggap folder (dibuatkan bila belum ada);
//     tanpa -o, CSV ditulis di samping file DBF-nya.
//
// Aturan konversi (disamakan dengan contoh MST2611F00E.csv):
//   - Baris pertama = nama kolom dari header DBF.
//   - Record yang terhapus (tanda '*') dilewati.
//   - Field Character (C): spasi di kiri-kanan dibuang.
//   - Field Numeric (N) & Float (F): spasi dibuang, isi apa adanya
//     (nol di depan dipertahankan, mis. 0735296; jumlah desimal ikut data).
//   - Field Date (D): YYYYMMDD -> MM/DD/YYYY (contoh: 20261101 -> 11/01/2026).
//     Tanggal kosong (00000000 / spasi) -> kosong.
//   - Field Logical (L): isi apa adanya (T/F/Y/N).
//   - Field Memo (M): tidak ikut terbawa -> kosong.
//   - Pemisah baris CRLF (\r\n), tanpa CRLF di akhir file.
//   - Field yang berisi koma / petik / baris baru otomatis diberi tanda petik
//     sesuai standar CSV.
//
// Program ini hanya memakai package standar Go, tanpa library luar,
// jadi bisa di-build offline:  go build -o dbf2csv .
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// field adalah satu kolom di header DBF.
type field struct {
	name     string
	typ      byte // 'C', 'N', 'D', 'L', 'F', 'M', ...
	length   int
	decimals int
}

// dbfHeader adalah isi header file DBF yang kita perlukan.
type dbfHeader struct {
	numRecords uint32
	headerLen  uint16
	recordLen  uint16
	fields     []field
}

// bacaHeader membaca 32 byte header utama + deskriptor field (32 byte
// per field, diakhiri byte 0x0D) dari r.
func bacaHeader(r io.Reader) (*dbfHeader, error) {
	utama := make([]byte, 32)
	if _, err := io.ReadFull(r, utama); err != nil {
		return nil, fmt.Errorf("gagal membaca header DBF: %w", err)
	}

	h := &dbfHeader{
		numRecords: binary.LittleEndian.Uint32(utama[4:8]),
		headerLen:  binary.LittleEndian.Uint16(utama[8:10]),
		recordLen:  binary.LittleEndian.Uint16(utama[10:12]),
	}
	if h.headerLen < 32 || h.recordLen == 0 {
		return nil, fmt.Errorf("header DBF tidak valid (headerLen=%d recordLen=%d)", h.headerLen, h.recordLen)
	}

	// Sisa header berisi deskriptor field + 1 byte penutup 0x0D.
	sisa := make([]byte, int(h.headerLen)-32)
	if _, err := io.ReadFull(r, sisa); err != nil {
		return nil, fmt.Errorf("gagal membaca deskriptor field: %w", err)
	}
	for off := 0; off+32 <= len(sisa); off += 32 {
		if sisa[off] == 0x0D { // penutup daftar field
			break
		}
		nama := strings.Trim(string(sisa[off:off+11]), " \x00")
		h.fields = append(h.fields, field{
			name:     nama,
			typ:      sisa[off+11],
			length:   int(sisa[off+16]),
			decimals: int(sisa[off+17]),
		})
	}
	if len(h.fields) == 0 {
		return nil, fmt.Errorf("tidak ada field di header DBF")
	}
	return h, nil
}

// rapikan membuang spasi dan byte NUL di kiri-kanan isi field.
// Sengaja hanya spasi/NUL (bukan semua whitespace) supaya isi field
// yang memakai karakter lain tidak berubah.
func rapikan(s string) string {
	return strings.Trim(s, " \x00")
}

// formatField mengubah isi mentah satu field DBF menjadi teks untuk CSV.
func formatField(f field, raw []byte) string {
	isi := rapikan(string(raw))
	switch f.typ {
	case 'D': // tanggal: YYYYMMDD -> MM/DD/YYYY
		if isi == "" || isi == "00000000" || len(isi) != 8 {
			return ""
		}
		return isi[4:6] + "/" + isi[6:8] + "/" + isi[0:4]
	case 'M': // memo tidak terbawa di file .DBF
		return ""
	default: // 'C', 'N', 'F', 'L', dan lainnya: isi apa adanya
		return isi
	}
}

// barisCSV mengubah satu record menjadi satu baris teks CSV.
// encoding/csv dipakai supaya field berisi koma/petik/baris baru
// otomatis diberi tanda petik sesuai standar CSV.
func barisCSV(record []string) (string, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = true // pemisah baris \r\n
	if err := w.Write(record); err != nil {
		return "", err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\r\n"), nil
}

// namaCSV mengambil nama file DBF lalu mengganti ekstensinya jadi .csv.
// Contoh: e:\filedbf\CONTOH.DBF -> CONTOH.csv
func namaCSV(pathDBF string) string {
	dasar := filepath.Base(pathDBF)
	return strings.TrimSuffix(dasar, filepath.Ext(dasar)) + ".csv"
}

// apakahFolder mengecek apakah path yang diberikan dimaksudkan sebagai
// folder: diakhiri pemisah (\ atau /), atau sudah ada dan berupa folder.
func apakahFolder(path string) bool {
	if strings.HasSuffix(path, "/") || strings.HasSuffix(path, "\\") {
		return true
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// tentukanOutput menghitung path file CSV tujuan untuk satu file DBF.
//   - out == ""  -> CSV di samping file DBF (nama ikut DBF).
//   - out == "-" -> stdout (dikembalikan apa adanya).
//   - out berupa folder -> folder itu + nama CSV ikut nama DBF.
//     Folder dibuatkan bila belum ada.
//   - selain itu -> out dipakai sebagai path file.
func tentukanOutput(pathDBF, out string) (string, error) {
	if out == "" {
		return strings.TrimSuffix(pathDBF, filepath.Ext(pathDBF)) + ".csv", nil
	}
	if out == "-" {
		return "-", nil
	}
	if apakahFolder(out) {
		if err := os.MkdirAll(out, 0o755); err != nil {
			return "", fmt.Errorf("gagal membuat folder %s: %w", out, err)
		}
		return filepath.Join(out, namaCSV(pathDBF)), nil
	}
	return out, nil
}

// konversiFile mengkonversi satu file DBF ke CSV.
// Mengembalikan jumlah record yang ditulis, jumlah record terhapus
// yang dilewati, dan jumlah kolom.
func konversiFile(masukan, keluaran string) (tertulis, terhapus, jmlKolom int, err error) {
	masuk, err := os.Open(masukan)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("gagal membuka %s: %w", masukan, err)
	}
	defer masuk.Close()

	header, err := bacaHeader(masuk)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("gagal membaca %s: %w", masukan, err)
	}

	var keluar io.Writer
	if keluaran == "-" {
		keluar = os.Stdout
	} else {
		// Buatkan folder tujuan bila belum ada (mis. -o=d:\file\RESULT.csv
		// saat folder d:\file\ belum ada).
		if induk := filepath.Dir(keluaran); induk != "." && induk != "" {
			if err := os.MkdirAll(induk, 0o755); err != nil {
				return 0, 0, 0, fmt.Errorf("gagal membuat folder %s: %w", induk, err)
			}
		}
		f, err := os.Create(keluaran)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("gagal membuat %s: %w", keluaran, err)
		}
		defer f.Close()
		keluar = f
	}

	// Tulis baris demi baris; pemisah \r\n ditulis DI ANTARA baris,
	// jadi tidak ada CRLF di akhir file (sama seperti contoh).
	barisPertama := true
	tulisBaris := func(record []string) error {
		teks, err := barisCSV(record)
		if err != nil {
			return err
		}
		if !barisPertama {
			if _, err := keluar.Write([]byte("\r\n")); err != nil {
				return err
			}
		}
		barisPertama = false
		_, err = keluar.Write([]byte(teks))
		return err
	}

	// Baris header: nama-nama kolom.
	namaKolom := make([]string, len(header.fields))
	for i, f := range header.fields {
		namaKolom[i] = f.name
	}
	if err := tulisBaris(namaKolom); err != nil {
		return 0, 0, 0, fmt.Errorf("gagal menulis: %w", err)
	}

	// Baca record satu per satu (streaming, jadi file besar pun aman).
	record := make([]byte, header.recordLen)
	for i := uint32(0); i < header.numRecords; i++ {
		if _, err := io.ReadFull(masuk, record); err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				fmt.Fprintf(os.Stderr, "peringatan: %s terpotong di record ke-%d\n", masukan, i+1)
				break
			}
			return tertulis, terhapus, len(header.fields), fmt.Errorf("gagal membaca record ke-%d: %w", i+1, err)
		}
		if record[0] == '*' { // record terhapus, lewati
			terhapus++
			continue
		}
		nilai := make([]string, len(header.fields))
		pos := 1 // byte pertama record adalah tanda hapus
		for j, f := range header.fields {
			nilai[j] = formatField(f, record[pos:pos+f.length])
			pos += f.length
		}
		if err := tulisBaris(nilai); err != nil {
			return tertulis, terhapus, len(header.fields), fmt.Errorf("gagal menulis: %w", err)
		}
		tertulis++
	}
	return tertulis, terhapus, len(header.fields), nil
}

// konversiFolder mengkonversi semua file .dbf (besar-kecil huruf tidak
// peduli) di dalam satu folder. Mengembalikan jumlah file yang berhasil
// dan yang gagal.
func konversiFolder(folder, out string) (berhasil, gagal int) {
	isi, err := os.ReadDir(folder)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gagal membaca folder %s: %v\n", folder, err)
		return 0, 1
	}
	for _, entri := range isi {
		if entri.IsDir() {
			continue
		}
		if strings.ToLower(filepath.Ext(entri.Name())) != ".dbf" {
			continue
		}
		masukan := filepath.Join(folder, entri.Name())
		keluaran, err := tentukanOutput(masukan, out)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gagal: %s: %v\n", masukan, err)
			gagal++
			continue
		}
		tertulis, terhapus, _, err := konversiFile(masukan, keluaran)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gagal: %s: %v\n", masukan, err)
			gagal++
			continue
		}
		fmt.Fprintf(os.Stderr, "OK: %s -> %s (%d record, %d terhapus dilewati)\n",
			masukan, keluaran, tertulis, terhapus)
		berhasil++
	}
	return berhasil, gagal
}

func main() {
	// Flag gaya baru: -file, -dir, -o.
	// Flag -o tidak boleh kosong nilainya bila dipakai; flag package
	// Go menerima -o=nilai, -o nilai, --o=nilai.
	fileFlag := flag.String("file", "", "file DBF yang dikonversi (satu file)")
	dirFlag := flag.String("dir", "", "folder berisi file DBF (semua .dbf di folder itu)")
	outFlag := flag.String("o", "", "tujuan: file .csv, atau folder (diakhiri \\ atau /)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Pakai:")
		fmt.Fprintln(os.Stderr, "  dbf2csv -file=CONTOH.DBF -o=d:\\file\\")
		fmt.Fprintln(os.Stderr, "  dbf2csv -file=CONTOH.DBF -o=d:\\file\\RESULT.csv")
		fmt.Fprintln(os.Stderr, "  dbf2csv -dir=e:\\filedbf\\ -o=d:\\fileresult\\")
		fmt.Fprintln(os.Stderr, "  dbf2csv file.dbf [hasil.csv | -]   (cara lama, tetap bisa)")
		fmt.Fprintln(os.Stderr, "Opsi:")
		flag.PrintDefaults()
	}
	flag.Parse()

	// -file dan -dir tidak boleh dipakai bersamaan.
	if *fileFlag != "" && *dirFlag != "" {
		fmt.Fprintln(os.Stderr, "pilih salah satu: -file atau -dir, jangan dua-duanya.")
		os.Exit(1)
	}

	// Mode folder.
	if *dirFlag != "" {
		if strings.EqualFold(filepath.Ext(*outFlag), ".csv") {
			fmt.Fprintln(os.Stderr, "mode folder: -o harus berupa folder, bukan file .csv.")
			os.Exit(1)
		}
		berhasil, gagal := konversiFolder(*dirFlag, *outFlag)
		fmt.Fprintf(os.Stderr, "Selesai: %d file berhasil, %d file gagal.\n", berhasil, gagal)
		if gagal > 0 || berhasil == 0 {
			os.Exit(1)
		}
		return
	}

	// Mode satu file (flag -file, atau cara lama: argumen posisi).
	masukan, keluaran := *fileFlag, *outFlag
	if masukan == "" {
		sisa := flag.Args()
		if len(sisa) < 1 || len(sisa) > 2 {
			flag.Usage()
			os.Exit(1)
		}
		masukan = sisa[0]
		if len(sisa) == 2 {
			keluaran = sisa[1]
		}
	}

	tujuan, err := tentukanOutput(masukan, keluaran)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
	tertulis, terhapus, jmlKolom, err := konversiFile(masukan, tujuan)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "Selesai: %d record ditulis, %d record terhapus dilewati, %d kolom.\n",
		tertulis, terhapus, jmlKolom)
	if tujuan != "-" {
		fmt.Fprintf(os.Stderr, "Hasil: %s\n", tujuan)
	}
}
