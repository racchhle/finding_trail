# Menjalankan scan FindingTrail

Fitur tersedia pada tab **Scan** untuk pentester. Pilih aset Scope, tinjau target dan batas pemeriksaan, lalu tekan **Mulai scan pada aset terpilih**. Buka pekerjaan pada Riwayat scan untuk melihat hasil serta tautan temuan. Hasil diperbarui setiap tiga detik saat aktif; daftar idle diperbarui setiap 15 detik. Ini bukan pemantauan kerentanan terus-menerus.

## Cakupan versi awal

Profil `http-baseline-v1` menjalankan empat template HTTP milik repository: paparan konfigurasi Git, paparan .env, directory listing, dan header X-Content-Type-Options. Temuan header bersifat info. Tidak mencakup seluruh CVE, SQL injection, XSS, pengujian berautentikasi, headless browser, brute force atau fuzzing. Untuk pemeriksaan lain, jalankan scanner terpisah dan gunakan Imports seperti sebelumnya.

Hasil baru menjadi draf. Hasil berulang mengacu pada temuan sebelumnya dan tidak mengubah review, rating akhir, bukti, assignment atau status retest. Hilangnya suatu hasil dari scan berikutnya tidak menutup temuan otomatis. Raw request/response dan isi .env tidak disimpan sebagai bukti otomatis.

Aset API menggunakan scheme/port URL secara eksplisit. Aset domain/IP tanpa port memakai HTTPS 443; port 80 memakai HTTP, port lain memakai HTTPS. Gunakan jenis API dengan URL HTTP eksplisit bila layanan HTTP berjalan pada port lain. Batas path tetap berlaku.

## Asset Map

Untuk melihat hubungan aset, buka **Asset Map** dan pilih aset Scope, atau klik **Lihat Asset Map** pada target di detail scan. Peta menampilkan IP yang merespons HTTP, layanan yang teramati, dan temuan yang terkait dengan aset. Observasi ditulis saat pekerjaan berakhir dan menyimpan waktu terakhir terlihat. Scan sebelum migrasi 006 tidak memiliki observasi layanan. Hasil HTTP baseline tanpa temuan hanya berlaku pada profil dan target yang diperiksa.

Pada aset domain atau subdomain, **Impor relasi DNS** menerima alamat IP yang sudah tercatat. Peta IP juga menampilkan domain terkait dalam environment yang sama. Impor menambah data peta dan tidak mengubah Scope.

## Jadwal dan pembatalan

Tambah jadwal harian/mingguan, pilih aset, jam dan hari dalam **Asia/Jakarta (WIB)**, lalu centang Aktifkan jadwal dan simpan. Jadwal baru default nonaktif. Tombol Ubah juga dapat menonaktifkannya. Menonaktifkan jadwal menghentikan eksekusi berikutnya; batalkan pekerjaan yang sudah antre secara terpisah.

Jadwal persisten di PostgreSQL. Ketika downtime berakhir, paling banyak satu scan susulan dibuat untuk setiap jadwal; jadwal tidak bertumpuk. Antrean penuh akan menunda scan susulan. Perubahan scope atau hilangnya peran pentester membatalkan kelayakan eksekusi; jadwal yang izinnya berubah dinonaktifkan dengan alasan. Setelah mengubah scope, tinjau dan simpan ulang jadwal.

Pekerjaan antre dan berjalan dapat dibatalkan. Hasil parsial yang sudah disimpan tetap ada. Worker yang terputus menghasilkan status Tidak lengkap; pengguna dapat memulai ulang setelah meninjau penyebabnya.

## Deployment lokal

```powershell
docker compose up --build -d api web scan-worker
docker compose logs --tail 40 scan-worker
```

Worker nonroot memakai image Nuclei v3.11.1 dengan digest tetap, root filesystem read-only, tmpfs 128 MiB, batas container 1 GiB/1 CPU, tanpa Docker socket. Template berada pada image dan tidak diunduh saat scan. Tidak ada layanan cloud scanner atau OAST yang digunakan.

Batas default: satu scan aktif global, 10 target (termasuk port tambahan), 5 pekerjaan belum selesai per project, 20 jadwal per project, 200 request, 1000 hasil, output JSONL 2 MiB, respons 1 MiB/request dan total 16 MiB/pekerjaan.

Variabel `.env`:
- `SCAN_RATE=5`: 1–20 request/detik.
- `SCAN_CONCURRENCY=2`: 1–4 template bersamaan.
- `SCAN_TIMEOUT_SECONDS=900`: 10–900 detik.
- `SCAN_ALLOWED_CIDRS=`: kosong secara default. Administrator dapat menambahkan CIDR lab privat yang benar-benar diizinkan, misalnya satu IP dengan /32; bukan pilihan dari UI.

Setelah perubahan batas, recreate API dan worker agar pengaturan yang ditampilkan UI sama dengan worker. Jangan mengaktifkan jaringan privat secara luas. Loopback/private/link-local/metadata dan layanan FindingTrail diblokir secara default; metadata IPv4/IPv6 tetap diblokir meskipun masuk allowlist. Akses memakai gateway lokal per target; DNS diperiksa setiap koneksi dan koneksi diarahkan ke IP hasil validasi, bukan DNS kedua. Redirect tidak diikuti, credential tidak diteruskan, timeout request delapan detik dan pembatalan mengikuti caller/job. Kepemilikan advisory lock diverifikasi pada claim dan setiap request; takeover memberi waktu drain 15 detik setelah heartbeat terakhir.

## API

Semua rute di bawah `/api/projects/:projectID` memerlukan pentester:
- `GET /scan-settings`: profil dan batas yang dikonfigurasi.
- `GET /scans?limit=20&offset=0`: riwayat dengan `items,hasMore`.
- `POST /scans`: `{assetIds:[uuid],profileId:"http-baseline-v1"}`; respons 202 `{id,status:"queued"}`. Pembuatan tidak idempoten; jangan retry otomatis setelah respons jaringan yang ambigu, periksa riwayat dahulu.
- `GET /scans/:scanID?limit=50&offset=0`: `{job,items,hasMore}`, pagination berlaku pada hasil.
- `POST /scans/:scanID/cancel`: idempoten pada queued/running/cancelled; scan yang sudah selesai memberi 409.
- `GET /scan-schedules`: daftar dengan pagination.
- `POST /scan-schedules`: `{assetIds,profileId,frequency:"daily"|"weekly",clock:"09:00",weekday:0..6,enabled:false,version:0}`. Bukan operasi yang aman untuk retry otomatis.
- `PUT /scan-schedules/:scheduleID`: payload sama beserta version saat ini; versi basi memberi 409.

Migrasi 004 menambah antrean/jadwal/hasil; migrasi 005 memastikan hasil ikut terhapus melalui aset saat proyek dihapus. Tidak ada database atau akun yang direset.

## Pengujian dan pengukuran

Tes backend biasa mencakup aturan target, gateway, jadwal, isolasi peran/project, deduplikasi, cancel, recovery, kepemilikan worker, starvation jadwal dan cascade penghapusan. Tag `integration,scanreal` menambahkan Nuclei asli terhadap fixture HTTP sintetis, termasuk hasil saat masih running dan timeout/cancel. Image test dapat dibangun dengan `docker build -f api/Worker.Dockerfile --target test -t findingtrail-scan-test api`; mount api ke /app dan jalankan perintah Go integration dari README dengan image tersebut serta tag tambahan scanreal.

`scripts/smoke-scan.ps1` menjalankan worker container sebenarnya pada 10 target sintetis dan menyimpan snapshot CPU/RAM ke `output/scan-measurements.json`. Jalankan hanya di stack pengembangan, saat worker normal dihentikan dan tidak ada antrean riil; aktifkan kembali worker sesudahnya. Script menghapus proyek/container miliknya dalam finally, tanpa memindai situs luar.

Lihat [verifikasi M6](m6-verification.md). Pengukuran fixture kecil bukan jaminan kapasitas produksi.

Referensi implementasi: https://github.com/projectdiscovery/nuclei/tree/v3.11.1 (CLI, JSONL dan profil HTTP), https://vuejs.org/api/composition-api-lifecycle.html (cleanup lifecycle).
