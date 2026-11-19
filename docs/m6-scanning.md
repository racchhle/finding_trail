# M6 — Scan Nuclei langsung dan terjadwal

## Tujuan dan dasar permintaan

Tambahkan kemampuan menjalankan scan Nuclei dari FindingTrail, menampilkan perkembangan selama scan berlangsung, dan mengulang scan pada jadwal yang dipilih. Permintaan pengguna: "coba tambahkan fitur tersebut lalu nanti kita perhitungkan kembali kebutuhan server". Perhitungan server dilakukan setelah implementasi dan pengukuran; dokumen ini tidak menyatakan fitur sudah tersedia.

Stack tetap Vue 3 + TypeScript, Go + Gin, PostgreSQL, Keycloak. Gunakan pola komponen, otorisasi per project, parser Nuclei, redaksi, dan deduplikasi yang sudah ada. Fitur ini memperluas keputusan product-brief sebelumnya bahwa scanner dijalankan di luar aplikasi.

## Perilaku yang diusulkan

1. Tab **Scan** tersedia untuk pentester pada project. Pentester memilih aset scope dan profil pemeriksaan yang tersedia, lalu menekan **Mulai scan**. Tampilkan ringkasan target dan batas pemeriksaan sebelum tombol dijalankan. Jangan menerima URL bebas, argumen CLI, template upload, atau perintah shell dari pengguna.
2. Daftar pekerjaan menampilkan target, pemicu manual/jadwal, waktu mulai/selesai, status antre/berjalan/selesai/gagal/dibatalkan, durasi dan jumlah hasil. Pentester dapat membatalkan pekerjaan antre maupun berjalan.
3. Perbarui status dan hasil setiap 3 detik selama tab terbuka dan pekerjaan aktif. Gunakan authenticated polling melalui API yang sudah ada; ini adalah pembaruan mendekati realtime, bukan pemantauan jaringan terus-menerus. Hentikan polling saat komponen ditutup; jangan mengirim request tumpang tindih. Jangan menampilkan persentase kemajuan yang tidak didukung statistik scanner.
4. Hasil yang cocok scope masuk sebagai draf, bukan otomatis terkonfirmasi. Gunakan redaksi dan fingerprint Nuclei yang sudah ada. Hasil yang sama mengacu pada temuan lama dan tetap tercatat pada riwayat scan; jangan menimpa severity akhir, bukti, assignment, status perbaikan atau retest. Kerentanan yang tidak muncul pada scan berikutnya tidak otomatis dianggap selesai.
5. Pentester dapat membuat, mengubah dan menonaktifkan jadwal harian atau mingguan dengan jam serta hari pilihan. Versi awal memakai zona Asia/Jakarta yang ditampilkan eksplisit; simpan timestamp eksekusi dalam UTC. Tampilkan eksekusi berikutnya. Jadwal baru hanya aktif setelah disimpan pengguna.
6. Jadwal tersimpan di PostgreSQL dan tetap ada setelah restart. Jangan menjalankan scan bertumpuk untuk jadwal yang sama. Setelah downtime, jalankan paling banyak satu scan susulan lalu hitung waktu berikutnya; jangan membanjiri antrean dengan seluruh jadwal yang terlewat.
7. Jika pembuat jadwal kehilangan peran pentester, hentikan penjadwalan dan tampilkan alasan. Periksa kembali hak akses dan scope ketika pekerjaan mulai berjalan. Perubahan scope tidak boleh diam-diam memperluas target jadwal lama.

## Batas awal untuk mengendalikan beban

- Worker terpisah dari API dan UI; container nonroot, tanpa Docker socket, tanpa akses direktori host yang tidak dibutuhkan.
- Satu scan aktif secara global pada deployment awal, maksimal 10 target per pekerjaan, maksimal 5 pekerjaan belum selesai per project.
- Batas laju awal 5 request/detik, concurrency template 2, batas durasi 15 menit per pekerjaan. Batas ini dikonfigurasi administrator dalam rentang yang tervalidasi, bukan argumen bebas dari UI.
- Gunakan versi Nuclei dan kumpulan template yang dipin; profil HTTP terbatas dan ditinjau, tanpa headless, code, JavaScript, fuzzing/bruteforce, OAST atau upload otomatis ke layanan pihak ketiga. Jangan mengunduh atau menjalankan template baru otomatis saat scan.
- Kapasitas tetap dibatasi juga pada jumlah hasil dan ukuran output. Jika batas tercapai, tandai pekerjaan sebagai tidak lengkap dan jelaskan alasannya; jangan melaporkan sukses penuh.

## Batas keamanan

- Semua endpoint menggunakan token Keycloak serta pemeriksaan membership dan peran project. Pengguna luar project mendapat 404; developer tidak boleh membuat, membatalkan, membaca hasil scan mentah, atau mengubah jadwal.
- Menjadi aset dalam scope tidak cukup untuk mengizinkan akses ke jaringan internal server. Default menolak loopback, private/link-local/multicast, alamat metadata cloud, dan jaringan layanan aplikasi. Target lab privat hanya melalui allowlist administrator yang eksplisit.
- Terapkan batas host, port, path, redirect dan alamat IP pada koneksi yang benar-benar dibuat; validasi DNS awal saja tidak cukup. Gunakan pembatasan egress/proxy yang dapat diuji, termasuk DNS rebinding dan redirect keluar scope. Template yang tidak dapat memenuhi batas tersebut ditolak.
- Jalankan executable dengan daftar argumen terstruktur tanpa shell. Jangan menyimpan atau menampilkan raw stdout/stderr, token, cookie, credential, atau request/response yang belum disamarkan.
- Proses worker harus dapat dibatalkan, dibatasi waktu, dan berhenti saat shutdown. Pekerjaan yang terputus tidak boleh selamanya berstatus berjalan; pemulihan harus aman terhadap dua worker dan restart. Jangan melakukan scan ke situs publik pihak ketiga saat pengujian.

## Kontrak API dan data

Semua rute di bawah `/api/projects/:projectID`, khusus pentester:

- `GET /scans`: daftar riwayat dengan pagination dan ringkasan.
- `POST /scans`: buat pekerjaan dari daftar assetId dan profileId tervalidasi; kembalikan 202 serta pekerjaan antre.
- `GET /scans/:scanID`: detail status, ringkasan progres, dan hasil yang disamarkan dengan pagination.
- `POST /scans/:scanID/cancel`: pembatalan idempoten; konflik transisi ditangani secara jelas.
- `GET /scan-schedules`, `POST /scan-schedules`, `PUT /scan-schedules/:scheduleID`: daftar/buat/ubah jadwal termasuk enabled, aset, profil, frekuensi, waktu dan hari. Gunakan version untuk mencegah pembaruan bersamaan saling menimpa.

Migrasi 004 menambah tabel pekerjaan, jadwal, dan hasil per pekerjaan dengan foreign key project/aset/temuan, constraint status, indeks antrean/jadwal, dan batas duplikasi. Claim pekerjaan/jadwal bersifat transaksional dan aman terhadap lebih dari satu worker. Simpan aktor, snapshot scope, versi scanner/template, statistik ringkas, timestamp, dan alasan kegagalan yang aman.

## Lokasi implementasi dan gaya

- `api/internal/workspace/004.sql`: migrasi aditif; registrasi migrasi di `store.go`.
- `api/internal/workspace/scans*.go`: handler, aturan, queue, scheduler serta tes. Registrasi rute mengikuti `http.go` dan `pentester(c)` yang sudah ada.
- Entry point worker dan image worker dipisahkan dari API distroless yang sekarang; gunakan Go standard library dan dependensi yang tersedia sejauh memungkinkan.
- `web/src/ScansPanel.vue` dan tipe API terkait; integrasi tab pada `ProjectView.vue`. Gunakan Composition API, script setup TypeScript, semantic HTML, label form, status/error yang aksesibel, dan styling aplikasi saat ini.
- `compose.yaml`: service worker dan konfigurasi batas; pertahankan Keycloak, tema login, volume database dan perubahan pengguna yang sudah ada.
- Dokumentasikan cara menjalankan, profil yang benar-benar dicakup, batasan, konfigurasi egress, dan hasil verifikasi.

Pola handler mengikuti `if !pentester(c) { return }`, `bindLimit`, parameter SQL `$1`, `dbFail`, serta context timeout. Perubahan ini tidak memerlukan Redis, message broker, layanan SaaS tambahan, atau perubahan alur login.

## Rencana irisan dan penerimaan

1. Antrean manual dan isolasi eksekusi: migrasi, policy target/profil, API mulai/detail/batal, worker Nuclei. Buktikan scanner asli menemukan fixture HTTP milik tes; pekerjaan di luar scope ditolak.
2. Hasil dan UI: hasil baru muncul saat pekerjaan masih berjalan, draf terbuat sekali, riwayat mengacu pada temuan yang sama ketika scan diulang, polling berhenti ketika panel ditutup.
3. Jadwal: harian/mingguan Asia/Jakarta, enable/disable, due-claim transaksional, satu susulan setelah downtime, otorisasi diperiksa ulang.
4. Verifikasi menyeluruh dan pengukuran: uji akses lintas project/peran, batas sumber daya, cancel/timeout/restart, seluruh regresi relevan, lalu catat CPU/RAM idle dan saat satu scan serta durasi/target/template. Perhitungan kebutuhan server menyusul menggunakan data tersebut, bukan janji kapasitas yang belum diukur.

## Strategi dan perintah verifikasi

Tulis tes policy, jadwal dan transisi sebelum implementasinya; buktikan gagal lalu lulus. Gunakan Go testing, integration tag untuk PostgreSQL, dan node:test untuk aturan frontend sesuai pola repo.

```powershell
# Backend unit, integrasi PostgreSQL, dan static checks
# Mengikuti perintah verifikasi repository; fixture hanya membuat data sintetisnya sendiri.
docker run --rm --network finding_trail_default --env-file .env --env PGHOST=postgres --env PGDATABASE=findingtrail --env PGUSER=findingtrail_app --env PGSSLMODE=disable --mount type=bind,source="${PWD}/api",target=/app -w /app golang:1.26.11 sh -c 'export PGPASSWORD="$FINDINGTRAIL_DB_PASSWORD"; go test -tags integration ./... && go vet ./...'

# Frontend test dan build
docker run --rm --mount type=bind,source="${PWD}/web",target=/app -w /app node:22-alpine sh -c 'npm ci --ignore-scripts && npm test && npm run build'

# Regresi autentikasi dengan akun sementara yang dibersihkan
docker run --rm --network finding_trail_default --env-file .env --mount type=bind,source="${PWD}/scripts",target=/tests,readonly node:22-alpine node /tests/smoke-auth.mjs
```

Tambahkan integration fixture scanner terisolasi dengan target HTTP sintetis milik tes. Verifikasi UI di browser jika tersedia; laporkan dengan jelas bila akses browser tetap tidak tersedia. Jangan mengklaim scanner berjalan hanya dari mock atau pengujian parser JSONL.

## Batas pekerjaan dan keputusan yang perlu ditinjau

- Selalu: pertahankan data/akun/tema login, redaksi hasil, batas scope, pengujian nyata dan pelaporan batasan.
- Persetujuan spesifikasi: cakupan scan aktif, migrasi aditif, worker Nuclei, profil terbatas, dan jadwal harian/mingguan di atas.
- Jangan: mengubah scanner menjadi alat scan target bebas, mengaktifkan jadwal tanpa tindakan pengguna, menyentuh dua perubahan UI pengguna yang sudah ada, menghapus tes, mempublikasikan deployment, atau memindai target eksternal selama pengembangan.
- Default versi awal: pembaruan setiap 3 detik; jadwal berdasarkan Asia/Jakarta; scan publik saja kecuali administrator mengizinkan target lab privat; satu scan aktif. Tidak ada pertanyaan penghambat selain peninjauan spesifikasi ini.

Referensi resmi Nuclei: https://github.com/projectdiscovery/nuclei (flags, batas laju, JSONL/statistik dan pilihan protokol). Pin dan verifikasi flag terhadap versi yang benar-benar dipakai saat implementasi.

## Catatan implementasi

Implementasi dan batas operasional: [scanning.md](scanning.md). Verifikasi dan pengukuran: [m6-verification.md](m6-verification.md). Migrasi 005 ditambahkan setelah pengujian worker menemukan urutan foreign key penghapusan proyek yang perlu diperbaiki. Endpoint GET /scan-settings menampilkan batas aktual dari konfigurasi API/worker. Kode dan layanan lokal sudah diperbarui; QA visual browser tetap terbatas sebagaimana dicatat pada verifikasi.
