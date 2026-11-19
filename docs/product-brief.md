# FindingTrail — Workspace Pentest Web & API

FindingTrail dipakai untuk mengelola **scope pengujian, temuan, bukti, perbaikan, retest, dan laporan**. Pentester bisa mencatat temuan manual atau mengimpor hasil **Nuclei**. Ringkasan hasil **sqlmap** bisa dilampirkan sebagai bukti untuk temuan SQL injection.

**Alur utama:** login lewat Keycloak → buat project dan scope → catat atau impor temuan → validasi → perbaikan → retest → ekspor PDF.

## 1. Modul aplikasi

| Modul | Yang bisa dilakukan |
|---|---|
| **Login & akses** | Pengguna login lewat Keycloak. Backend mengecek keanggotaan dan peran untuk setiap project, termasuk saat membuka temuan, lampiran, atau laporan. |
| **Project & Scope** | Buat project, kelola anggota, dan daftarkan aset berupa **IP, domain, subdomain, atau URL API**. Simpan environment dan batas cakupan seperti port atau path. |
| **Imports** | Unggah laporan Nuclei `.jsonl`, lihat pratinjau, lalu simpan hasil yang dipilih sebagai draf. Hasil yang belum cocok dengan aset dalam scope ditandai untuk ditinjau. Impor ulang file yang sama tidak membuat draf ganda. |
| **Scans** | Pentester menjalankan profil HTTP baseline pada aset scope, melihat hasil saat berjalan, membatalkan pekerjaan, dan mengatur jadwal harian/mingguan WIB. Hasil menjadi draf untuk ditinjau; tidak otomatis mengonfirmasi atau menutup temuan. |
| **Findings** | Catat aset, endpoint, kondisi yang ditemukan, dampak, rekomendasi, severity, dan penanggung jawab. Temuan bisa berasal dari input manual atau hasil impor. |
| **Evidence & Validation** | Simpan cuplikan request dan response, screenshot, atau ringkasan sqlmap. Samarkan token dan cookie sebelum penyimpanan, lalu beri pentester kesempatan meninjau dan menyamarkan data pribadi. Pentester mencatat dampak yang teramati atau menutup temuan sebagai *false positive* dengan alasan. |
| **Remediation & Retest** | Developer mencatat perbaikan dan meminta retest. Pentester mencatat hasil berdasarkan kriteria yang disepakati. Retest gagal mengembalikan temuan ke **Dalam Perbaikan** dan riwayat sebelumnya tetap tersimpan. |
| **Reports** | Ekspor PDF berisi scope, ringkasan severity, temuan, bukti yang dipilih, dan status perbaikan serta retest. |

## 2. Keycloak dan hak akses

| Komponen | Tanggung jawab |
|---|---|
| **Keycloak** | Mengelola akun, login, logout, dan penerbitan token lewat OpenID Connect. Rancangan awal memakai realm `findingtrail` dan client `findingtrail-web`. |
| **Vue 3 + TypeScript** | Mengarahkan login ke Keycloak lewat `keycloak-js` dengan Authorization Code + PKCE. Token disimpan di memori browser. |
| **Go + Gin** | Memvalidasi tanda tangan, penerbit, masa berlaku, dan audience `findingtrail-api`. Backend lalu mengecek hak pengguna untuk tindakan dan project yang diminta. |
| **PostgreSQL** | Menyimpan keanggotaan dan peran per project. Akun FindingTrail dihubungkan dengan identitas Keycloak melalui `sub` pada realm yang digunakan. |

Untuk MVP ada dua peran. **Pentester** mengelola scope, mencatat dan memvalidasi temuan, serta memutuskan hasil retest. **Developer** melihat temuan yang ditugaskan kepadanya, mencatat perbaikan, dan meminta retest. Satu akun bisa menjadi pentester di Project A dan developer di Project B. Pengguna di luar project ditolak oleh API, termasuk jika membuka tautan langsung ke lampiran atau laporan.

## 3. Rule, severity, dan alur temuan

| Bagian | Keputusan MVP |
|---|---|
| **Rule pemeriksaan** | FindingTrail dapat menjalankan profil HTTP baseline secara manual atau terjadwal. Pemeriksaan Nuclei yang lebih luas tetap dapat dijalankan terpisah dan diimpor. FindingTrail membaca laporannya dan menyimpan ID template, aset atau endpoint yang dilaporkan, serta severity sumber. |
| **Rule review** | Aturan bawaan per project. Contohnya, temuan **High** atau **Critical** wajib punya bukti dan alasan severity sebelum diteruskan ke developer. |
| **Katalog severity** | **Bugcrowd VRT** jadi referensi rating awal untuk kategori yang didukung. Simpan severity sumber, rating awal katalog, dan severity akhir pentester secara terpisah. Jika rating akhir berbeda dari katalog, alasannya dicatat. |

Status normalnya **Draft → Terkonfirmasi → Dalam Perbaikan → Siap Retest → Ditutup**. Jika retest gagal, temuan kembali ke **Dalam Perbaikan**.

## 4. Urutan pengerjaan

| Milestone | Cakupan | Kriteria selesai |
|---|---|---|
| **M1 — Fondasi** | Keycloak, login Vue, validasi token di Go, project, anggota, dan scope. | Dua akun uji bisa login dan hanya mengakses project sesuai keanggotaannya. Token kedaluwarsa ditolak. IP dan domain bisa didaftarkan sebagai aset terpisah. |
| **M2 — Temuan manual** | Form temuan, bukti, penyamaran data, katalog severity, dan validasi. | Satu temuan demo bisa dicatat lengkap dengan bukti yang sudah disamarkan, dampak, dan alasan rating. |
| **M3 — Impor Nuclei** | Upload JSONL, pratinjau, pencocokan scope, dan pembuatan draf. | Hasil yang belum cocok terlihat di pratinjau dan mengimpor ulang file yang sama tidak membuat draf ganda. |
| **M4 — Perbaikan dan retest** | Penugasan, catatan perbaikan, perubahan status, dan riwayat retest. | Satu temuan bisa gagal retest, kembali ke developer, lalu ditutup setelah lolos. Kedua hasil retest tetap bisa dilihat. |
| **M5 — Laporan** | Ringkasan project dan ekspor PDF. | Alur dari pembuatan project sampai unduh laporan bisa dijalankan dari UI. PDF hanya memuat bukti yang dipilih. |

Nama aplikasi **FindingTrail**, nama repo `finding_trail`, dan stack MVP tetap **Vue 3 + TypeScript, Go + Gin, PostgreSQL, dan Keycloak**, dengan satu backend Go. `go_mini_commerce` bisa dipakai sebagai **project demo dengan data fiktif** untuk memperagakan satu temuan dari bukti awal sampai ditutup.

Saat mulai coding, saya usulkan **M1 dimulai dari login Keycloak dan satu endpoint Go yang dilindungi**. Setelah login dan validasi token berhasil, kita tambahkan project, anggota, dan scope, lalu verifikasi aksesnya dengan dua akun uji.