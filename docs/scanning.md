# Menjalankan scan FindingTrail

Fitur tersedia pada tab **Scan** untuk pentester. Pilih aset Scope, tinjau target dan batas pemeriksaan, lalu tekan **Mulai scan pada aset terpilih**. Buka pekerjaan pada Riwayat scan untuk melihat hasil serta tautan temuan. Hasil diperbarui setiap tiga detik saat aktif; daftar idle diperbarui setiap 15 detik. Ini bukan pemantauan kerentanan terus-menerus.

## Live log

Detail scan menampilkan event worker secara berkala mengikuti polling UI: antrean, gateway, pemeriksaan template atau XSS/SQL, konfirmasi Chromium, pembaruan inventaris, ZAP pasif, pembatalan, dan penyelesaian. Pada profil injeksi aman, setiap percobaan juga mencatat fase, metode GET, endpoint, nama parameter, payload buatan worker, status HTTP, Content-Type, ukuran body, serta hasil perbandingan baseline/kondisi boolean. Payload Chromium memuat token marker acak yang digunakan untuk konfirmasi DOM. Isi body respons, cookie, header autentikasi, dan output DOM tidak disimpan sebagai live log.

## Cakupan versi awal

Profil `http-baseline-v1` menjalankan empat template HTTP milik repository: paparan konfigurasi Git, paparan .env, directory listing, dan header X-Content-Type-Options. Temuan header bersifat info. Profil ini tidak mencakup seluruh CVE, SQL injection, XSS, pengujian berautentikasi, headless browser, brute force atau fuzzing. Untuk pemeriksaan lain, jalankan scanner terpisah dan gunakan Imports seperti sebelumnya.

## Profil CORS misconfiguration

Profil manual `cors-misconfiguration-v1` mengirim dua GET per target dengan `Origin: https://findingtrail-cors.invalid` dan `Origin: null`, lalu memeriksa header respons CORS. Request tetap melewati gateway scope dan batas request/respons yang sama. Saat gateway disiapkan, live log mencatat validasi DNS/IP/CIDR, aturan method/path/query, kebijakan header dan redirect, rate, timeout, serta batas respons tanpa mencatat alamat gateway lokal. Tidak ada autentikasi, cookie, redirect, preflight OPTIONS, OAST, atau pengambilan data pengguna; isi respons tidak disimpan sebagai bukti atau live log.

Pantulan origin arbitrer atau penerimaan origin `null` menghasilkan temuan low, atau medium bila `Access-Control-Allow-Credentials: true` juga ada. Wildcard tanpa credential bersifat info karena dapat disengaja pada API publik. Kombinasi wildcard dan credential bersifat low: browser menolaknya untuk request ber credential, sehingga hasil ini tidak diklaim sebagai akses credential. Origin tepercaya yang berbeda, header ganda, dan daftar origin yang tidak valid tidak dilaporkan sebagai pantulan origin. Semua hasil tetap memerlukan validasi dampak oleh pentester.

`POST /scans` menerima `{assetIds:[uuid],profileId:"cors-misconfiguration-v1"}`. Profil ini tidak menerima parameter DAST dan tidak dapat dijadwalkan.

## Profil injeksi aman

Profil manual `web-safe-injection-v1` memeriksa indikasi reflected XSS dan SQL injection berbasis boolean pada satu sampai tiga parameter GET yang dipilih pengguna. Nama parameter sensitif atau yang dapat mengarahkan resource dibatasi. Semua IP target, termasuk IP publik, wajib tercakup secara eksplisit dalam `SCAN_ALLOWED_CIDRS`; target yang tidak diizinkan diblokir gateway.

Pemeriksaan XSS pertama mencari refleksi karakter HTML tanpa encoding. Jika ditemukan, Chromium headless menjalankan payload marker yang hanya mengubah atribut DOM; hasil `safe-executed-xss-v1` berarti eksekusi JavaScript terkonfirmasi. Browser memakai profil sementara tanpa autentikasi dan proxy yang hanya menerima URL gateway target. Subresource host lain, CONNECT, cookie dan Authorization ditolak. Pemeriksaan SQL membandingkan dua respons baseline yang stabil dengan sepasang kondisi boolean tetap. Tidak ada enumerasi schema, tabel, kolom, versi atau pengguna, query pengambilan isi database, time-based test, stacked query, operasi tulis, cookie atau autentikasi. Respons HTTP hanya dibandingkan di memori worker; nilai payload pada endpoint hasil tetap diganti dengan `[redacted]`. Live log menyimpan payload uji yang dikirim dan metadata perbandingannya, tetapi bukan isi respons, dan tidak menjadikannya bukti temuan otomatis.

Profil aktif berjalan dengan GET saja, maksimal dua request/detik, serta batas global 200 request dan ukuran respons yang sama dengan scan baseline. Stored/DOM XSS, endpoint login, pengujian berautentikasi dan jadwal berulang tidak termasuk. Pengguna harus mengonfirmasi bahwa target adalah milik sendiri atau lingkungan uji berizin sebelum memulai. Lokasi Chromium dapat diatur melalui `XSS_BROWSER_BINARY`, dengan default `/usr/bin/chromium`.

`POST /scans` menerima `{assetIds:[uuid],profileId:"web-safe-injection-v1",parameters:["id","q"]}` dan bentuk yang sama dengan `profileId:"nuclei-sqli-v1"`. Parameter yang sama diterapkan pada setiap target dalam pekerjaan tersebut. Jadwal tetap hanya menerima `http-baseline-v1`.

Hasil baru menjadi draf. Hasil berulang mengacu pada temuan sebelumnya dan tidak mengubah review, rating akhir, bukti, assignment atau status retest. Hilangnya suatu hasil dari scan berikutnya tidak menutup temuan otomatis. Raw request/response dan isi .env tidak disimpan sebagai bukti otomatis.

Aset API menggunakan scheme/port URL secara eksplisit. Aset domain/IP tanpa port memakai HTTPS 443; port 80 memakai HTTP, port lain memakai HTTPS. Gunakan jenis API dengan URL HTTP eksplisit bila layanan HTTP berjalan pada port lain. Batas path tetap berlaku.

## Profil Nuclei SQLi tags dan DAST

Profil manual `nuclei-sqli-v1` menjalankan dua tahap berurutan. Tahap pertama setara dengan `nuclei -tags sqli -severity high,critical -rl 2 -c 1`; tahap kedua menjalankan `dast/vulnerabilities/sqli/` dengan `-dast`, severity dan batas yang sama. Worker memakai daftar target melalui `-l`, bukan `-u`, agar seluruh target tetap melewati gateway scope. Parameter yang dipilih diberi nilai awal `1` pada target DAST agar dapat difuzz.

Template publik diperbarui otomatis pada tahap tags dan disimpan dalam volume `nuclei_templates` pada `/var/lib/nuclei`; tahap DAST memakai cache tersebut tanpa update kedua. Root filesystem worker tetap read-only. Auto-update memerlukan akses ke sumber template ProjectDiscovery dan membuat hasil bergantung pada versi template saat scan. OAST/Interactsh diaktifkan sesuai pilihan pengguna, sehingga template dapat membuat callback ke server eksternal. Credential database, konfigurasi pengguna, cloud token, dan plugin Nuclei tidak diteruskan ke proses scanner.

Gateway membatasi tags pada metode GET/HEAD/POST/PUT, path dalam scope, query template dengan batas jumlah/ukuran, serta body maksimal 64 KiB. DAST hanya menerima satu sampai tiga nama parameter yang dipilih, dengan nilai maksimal 4096 rune. Semua IP target profil ini wajib tercakup eksplisit dalam `SCAN_ALLOWED_CIDRS`. Redirect, cookie, dan Authorization tidak diteruskan. Nilai query pada endpoint hasil DAST diganti `[redacted]`.

Live log mencatat tahap, metode, endpoint beserta parameter/payload, ukuran body request, status HTTP, dan ukuran body respons. Nilai parameter yang cocok dengan aturan redaksi sensitif disamarkan; isi body respons tidak dicatat. Template `time-based-sqli` dikecualikan secara eksplisit dengan `-eid`, termasuk bila instalasi template tidak menyertakan `.nuclei-ignore`. Batas 200 request, 1000 hasil, dan 2 MiB output JSONL dibagi oleh kedua tahap; jika tahap tags menghabiskan batas, scan berhenti sebagai tidak lengkap sebelum DAST.

## ZAP setelah scan

Setelah scan utama berhasil, worker ZAP otomatis memeriksa header halaman dasar yang berhasil direkam. Antrean tersimpan per ID scan dan dilanjutkan setelah restart. Ringkasan muncul di Pembaruan inventaris pada detail scan. Dua aturan memeriksa X-Content-Type-Options dan Strict-Transport-Security. Worker mengimpor rekaman lokal tanpa mengirim request ke target. Isi respons, cookie dan token tidak diteruskan. Scan yang dibatalkan atau tidak lengkap tidak masuk antrean. Pekerjaan yang dijalankan oleh versi worker lama tidak memiliki rekaman ZAP.

## Asset Map

Untuk melihat hubungan aset, buka **Asset Map** dan pilih aset Scope, atau klik **Lihat Asset Map** pada target di detail scan. Peta menampilkan IP yang merespons HTTP, layanan yang teramati, dan temuan yang terkait dengan aset. Observasi ditulis saat pekerjaan berakhir dan menyimpan waktu terakhir terlihat. Scan sebelum migrasi 006 tidak memiliki observasi layanan. Hasil HTTP baseline tanpa temuan hanya berlaku pada profil dan target yang diperiksa.

Pada aset domain atau subdomain, **Impor relasi DNS** menerima alamat IP yang sudah tercatat. Peta IP juga menampilkan domain terkait dalam environment yang sama. Impor menambah data peta dan tidak mengubah Scope.

## Jadwal dan pembatalan

Tambah jadwal harian/mingguan, pilih aset, jam dan hari dalam **Asia/Jakarta (WIB)**, lalu centang Aktifkan jadwal dan simpan. Jadwal baru default nonaktif. Tombol Ubah juga dapat menonaktifkannya. Menonaktifkan jadwal menghentikan eksekusi berikutnya; batalkan pekerjaan yang sudah antre secara terpisah.

Jadwal persisten di PostgreSQL. Ketika downtime berakhir, paling banyak satu scan susulan dibuat untuk setiap jadwal; jadwal tidak bertumpuk. Antrean penuh akan menunda scan susulan. Perubahan scope atau hilangnya peran pentester membatalkan kelayakan eksekusi; jadwal yang izinnya berubah dinonaktifkan dengan alasan. Setelah mengubah scope, tinjau dan simpan ulang jadwal.

Pekerjaan antre dan berjalan dapat dibatalkan. Hasil parsial yang sudah disimpan tetap ada. Worker yang terputus menghasilkan status Tidak lengkap; pengguna dapat memulai ulang setelah meninjau penyebabnya.

## Deployment lokal

```powershell
docker compose up --build -d api web scan-worker zap-worker
docker compose logs --tail 40 scan-worker
```

Worker nonroot memakai image Nuclei v3.11.1 dengan digest tetap, root filesystem read-only, tmpfs 128 MiB, batas container 1 GiB/1 CPU, tanpa Docker socket. Template baseline berada pada image dan tidak diunduh saat scan. Khusus `nuclei-sqli-v1`, template publik dapat diunduh/diperbarui ke volume persisten dan OAST diaktifkan sesuai konfirmasi pengguna; profil lain tetap mematikan OAST.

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

Migrasi 004 menambah antrean/jadwal/hasil; migrasi 005 memastikan hasil ikut terhapus melalui aset saat proyek dihapus. Migrasi 025 menambahkan `nuclei-sqli-v1` dan migrasi 026 menambahkan `cors-misconfiguration-v1` ke constraint profil tanpa mengubah pekerjaan lama. Tidak ada database atau akun yang direset.

## Pengujian dan pengukuran

Tes backend biasa mencakup aturan target, gateway, jadwal, isolasi peran/project, deduplikasi, cancel, recovery, kepemilikan worker, starvation jadwal dan cascade penghapusan. Tag `integration,scanreal` menambahkan Nuclei asli terhadap fixture HTTP sintetis, termasuk hasil saat masih running dan timeout/cancel. Image test dapat dibangun dengan `docker build -f api/Worker.Dockerfile --target test -t findingtrail-scan-test api`; mount api ke /app dan jalankan perintah Go integration dari README dengan image tersebut serta tag tambahan scanreal.

Tag `integration,xssreal` menambahkan Chromium asli terhadap fixture reflected XSS. Fixture juga mencoba memuat subresource dari server lokal kedua; tes mewajibkan marker DOM berubah dan server kedua tidak menerima request. Image test yang sama sudah berisi Chromium.

`scripts/smoke-scan.ps1` menjalankan worker container sebenarnya pada 10 target sintetis dan menyimpan snapshot CPU/RAM ke `output/scan-measurements.json`. Jalankan hanya di stack pengembangan, saat worker normal dihentikan dan tidak ada antrean riil; aktifkan kembali worker sesudahnya. Script menghapus proyek/container miliknya dalam finally, tanpa memindai situs luar.

Lihat [verifikasi M6](m6-verification.md). Pengukuran fixture kecil bukan jaminan kapasitas produksi.

### Membandingkan inventaris dan scan

Dari root repositori, jalankan `.\scripts\measure-workloads.ps1` dengan Docker Desktop dan service Compose `postgres` aktif. Script mengompilasi fixture sekali, menyiapkan PostgreSQL sementara pada jaringan internal, lalu mengulang setiap fixture tiga kali. Satu ulangan scan menjalankan dua job terhadap server lokal yang selalu menjawab HTTP 404. Worker aplikasi bisa tetap berjalan selama pengukuran.

[Laporan pengukuran](../output/workload-measurements.json) mencatat durasi satu fixture lengkap, waktu CPU kumulatif, rata-rata pemakaian satu core, dan puncak memori cgroup untuk proses uji beserta proses anaknya. Startup container, kompilasi, dan beban PostgreSQL berada di luar pengukuran tersebut. Discovery memakai sumber simulasi sehingga durasinya tidak mencakup latensi penyedia eksternal.

`queueBefore` dan `queueAfter` membaca antrean scan aplikasi saat pengujian dimulai dan berakhir. Untuk job yang mulai dalam tujuh hari terakhir, laporan memisahkan pemicu manual dan terjadwal serta menghitung median dan persentil ke-95 waktu tunggu. Daftar kosong berarti tidak ada sampel waktu tunggu pada periode itu. Fixture inventaris berjalan langsung melalui handler aplikasi.

Referensi implementasi: https://github.com/projectdiscovery/nuclei/tree/v3.11.1 (CLI, JSONL dan profil HTTP), https://vuejs.org/api/composition-api-lifecycle.html (cleanup lifecycle).
