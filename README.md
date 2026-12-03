# dbf2csv — Converter DBF ke CSV (Golang)

Converter file DBF (dBase III / FoxBase+) menjadi CSV, ditulis murni dengan
package standar Go — tanpa library luar, jadi bisa di-build offline.

## Cara pakai

```sh
# Satu file, output di folder yang sama (nama ikut file DBF):
dbf2csv file.dbf
dbf2csv -file=CONTOH.DBF

# Satu file, output ke folder (nama ikut file DBF):
dbf2csv -file=CONTOH.DBF -o=d:\file\
# -> d:\file\CONTOH.csv

# Satu file, output dengan nama yang ditentukan:
dbf2csv -file=CONTOH.DBF -o=d:\file\RESULT.csv
# -> d:\file\RESULT.csv

# Satu folder: semua file .dbf di folder itu dikonversi,
# nama CSV ikut nama file DBF-nya:
dbf2csv -dir=e:\filedbf\ -o=d:\fileresult\
# -> d:\fileresult\CONTOH.csv, dst.

# Output ke layar (stdout):
dbf2csv file.dbf -
```

Aturan menentukan `-o`:

- Diakhiri `\` atau `/` → dianggap folder; nama file CSV ikut nama DBF.
- Sudah ada dan berupa folder → dianggap folder.
- Selain itu → dianggap path file `.csv`.
- Mode folder: `-o` selalu dianggap folder; tanpa `-o`, CSV ditulis di
  samping file DBF-nya.
- Folder tujuan dibuatkan otomatis bila belum ada (termasuk folder induk
  dari path file `-o`).

Cara lama (`dbf2csv file.dbf [hasil.csv | -]`) tetap bisa dipakai.

## Cara build

Go sudah terpasang di mesin ini (`~/sdk/go1.23.4`, Go 1.23.4).
Tambahkan ke PATH sekali saja:

```sh
export PATH=$HOME/sdk/go1.23.4/bin:$PATH
```

Lalu build:

```sh
cd ~/workspace/dbf2csv
go build -o dbf2csv .
```

## Aturan konversi

| Tipe field DBF | Hasil di CSV |
|---|---|
| Character (C) | Spasi kiri-kanan dibuang |
| Numeric (N) / Float (F) | Spasi dibuang, isi apa adanya — nol di depan dipertahankan (mis. `0735296`), jumlah desimal ikut data |
| Date (D) | `YYYYMMDD` → `MM/DD/YYYY` (contoh: `20261101` → `11/01/2026`); tanggal kosong (`00000000`/spasi) → kosong |
| Logical (L) | Isi apa adanya (`T`/`F`/`Y`/`N`) |
| Memo (M) | Tidak terbawa di file `.DBF` → kosong |

Lainnya:

- Baris pertama = nama kolom dari header DBF.
- Record yang terhapus (tanda `*`) dilewati.
- Field berisi koma / petik / baris baru otomatis diberi tanda petik standar CSV.
- Pemisah baris CRLF (`\r\n`), tanpa CRLF di akhir file.
- Record dibaca streaming, jadi file besar pun aman.

## Verifikasi

Diuji pada file `MST2611F00E.DBF` (6.718 record, 39 kolom):

```sh
./dbf2csv MST2611F00E.DBF MST2611F00E_hasil.csv
cmp MST2611F00E.csv MST2611F00E_hasil.csv   # identik, byte per byte
```

Hasil konversi sama persis dengan file CSV contoh yang dikirim
(`MST2611F00E.csv`), termasuk format tanggal `MM/DD/YYYY` dan tidak adanya
CRLF di akhir file.

Juga diuji pada file DBF kecil untuk kasus tepi: record terhapus dilewati,
tanggal kosong jadi kosong, teks berisi koma/petik diberi tanda petik
(`"Budi, S"`, `"Ani ""A"""`).

Mode baru juga sudah diuji:

- `-file=... -o=/tmp/out1/` → `CONTOH.csv`, isi identik dengan CSV contoh.
- `-file=... -o=/tmp/out2/RESULT.csv` (folder `/tmp/out2` belum ada) →
  folder dibuatkan otomatis, isi `RESULT.csv` identik.
- `-dir=/tmp/dbfdir -o=/tmp/csvdir/` → `CONTOH.csv` + `kecil.csv`
  (file `catatan.txt` dilewati, bukan `.dbf`), keduanya identik.
- `-dir` tanpa `-o` → CSV ditulis di samping file DBF-nya.
- `-o` berupa folder yang sudah ada tanpa garis miring akhir tetap dikenali.
- `-file` + `-dir` bersamaan dan `-dir` + `-o` file `.csv` ditolak dengan
  pesan yang jelas.

## Struktur file

- `main.go` — seluruh program (baca header, baca record, tulis CSV).
- `go.mod` — definisi module (tanpa dependensi luar).
- `dbf2csv` — binary hasil build.
- `MST2611F00E_hasil.csv` — contoh hasil konversi yang sudah terverifikasi.
