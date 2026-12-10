# DESIGN.md - Pan-TempMail

> **Status: arah ditulis agent, dial dikonfirmasi pemilik (2026-11-12).** Bagian identitas dan
> karakter di bawah ini disusun dari bukti di repo (token CSS yang sudah dipakai, cara pakai di
> server, batasan "tanpa CDN"), bukan dari kata-kata pemilik produk. Peringatan jujur: selera yang
> saya tulis cenderung ke rasa AI default. Dial, palet, tipografi, bentuk, dan aturan "Jangan" sudah
> terbukti dipakai di panel dan boleh dianggap tetap; bagian **Karakter** menunggu kamu rapikan.
> Kalau kamu menulis ulang file ini dengan kata-katamu, versimu yang menang.

Panduan ini adalah **arah**; penyaringnya ada di skill antislop (`SKILL.md`). Cara pakai:
baca file ini untuk arah, lalu jalankan aturan antislop sebelum mengirim UI.

## Siapa yang memakainya

Operator tunggal (pemilik server) yang mengurus domain temp mail, Worker, tunnel, dan kondisi
server: sering dari HP lewat LAN atau tunnel pribadi, kadang dari desktop, kadang lewat SSH.
Ini alat kerja, bukan halaman promosi. Yang dibutuhkan cepat terbaca, bukan mengesankan.

## Karakter

Tenang, padat data, tanpa dekorasi. Satu layar = satu pekerjaan. Kejutan visual tidak diinginkan:
warna hanya dipakai untuk menandai status dan hierarki, bukan hiasan. Kalau sebuah bentuk tidak
menjawab pertanyaan operator, bentuk itu tidak dipakai.

## Palet (2 netral + 1 aksen + warna status)

| Peran | Token | Nilai | Alasan satu baris |
|---|---|---|---|
| Latar | `--bg` | `#0a0a0f` | gelap pekat supaya panel terbaca nyaman saat kerja panjang, dan menyatu dengan UI inbox |
| Permukaan | `--surface` `--surface-2` | `#12121a` `#171722` | dua tingkat saja: memisahkan kartu dari latar dan baris aktif dari baris biasa |
| Garis | `--border` | `#1e1e2e` | pemisah tipis, tidak menarik perhatian |
| Teks | `--text` `--muted` | `#e2e8f0` `#94a3b8` | teks utama kontras tinggi; teks sekunder tetap lolos WCAG AA |
| Aksen | `--brand` `--brand-d` `--brand-ink` | `#8b5cf6` `#7c3aed` `#a78bfa` | identitas produk yang sudah dipakai UI inbox; `-d` untuk latar tombol, `-ink` untuk teks/glif/cincin fokus |
| Status | `--green` `--yellow` `--red` `--blue` `--red-ink` | `#22c55e` `#eab308` `#ef4444` `#3b82f6` `#f87171` | hanya untuk keadaan nyata (siap, perlu dicek, bermasalah, tautan) |

Aturan: satu aksen saja. Status bukan aksen. Tanpa gradient latar, tanpa glow, tanpa orb.
Versi `-ink` ada karena warna status penuh gagal batas kontras saat dipakai sebagai teks di atas
latar bertinta (`#ef4444` 4,05-4,28:1 → `#f87171` 5,5-5,8:1; `#8b5cf6` 4,20:1 → `#a78bfa` 6,53:1).

Angka kontras yang sudah diukur dan harus dipertahankan: teks utama 14,4-16:1; teks sekunder
6,9-7,7:1; tombol utama putih di `--brand-d` 5,70:1; teks error `#fca5a5` di tint merah 9,63:1;
cincin fokus `#a78bfa` 6,53:1.

## Tipografi

- **Sans sistem** (`-apple-system`, `BlinkMacSystemFont`, `Segoe UI`, `Roboto`, `sans-serif`): panel
  dibuka di OS apa pun dan repo melarang CDN, jadi tanpa webfont. Font sistem juga paling cepat dan
  tidak berkedip.
- **Monospace** (`ui-monospace`, `SFMono-Regular`, `Menlo`) hanya untuk nilai teknis yang harus
  persis: token, path, zone id, nama Worker, contoh curl, keluaran log. Tidak untuk judul.
- Ukuran: judul panel 15px, judul kartu 11-13px, label 11-12px, isi 13px, nilai teknis 12px.
  Berat 600-700 hanya untuk judul dan tombol, sisanya 400.
- Huruf besar + tracking dipakai hemat (label kartu dan sel tabel mobile) dengan jarak 0,05em;
  bukan gaya untuk judul besar.

## Bentuk, kepadatan, dan komponen

- Sidebar tetap 252px (drawer 278px di mobile); kolom isi **selebar layar** tanpa batas maksimum,
  karena tabel domain, log, dan contoh curl memang lebar.
- Radius 8-10px konsisten; `999px` hanya untuk badge/chip status, supaya bentuk itu tetap punya arti.
- Kepadatan: padding 14-15px di kartu, 9-11px di sel tabel, jarak antar blok 12-14px.

Bentuk dipilih per kebutuhan, bukan satu pola untuk semua:

| Bentuk | Dipakai untuk | Alasan |
|---|---|---|
| Kartu panel (`card`) | satu blok pekerjaan | memisahkan pekerjaan tanpa garis berat |
| Tabel dalam `table-wrap` | daftar yang bisa tumbuh (profil, domain, pengguna, endpoint, log) | baris sebanding lebih mudah dibanding kartu berulang |
| `dl.kv` | fakta pasangan label-nilai (Diagnostik) | label dan nilai sejajar, cepat dipindai |
| `pre.output` | keluaran mentah (log, status helper, contoh curl) | harus bisa disalin apa adanya; scroll internal, tidak melebarkan halaman |
| `dotgrid` | status per komponen (aspek, unit, domain, auth API) | satu titik warna = satu keadaan, terbaca dari jauh |
| `tiles` | angka (inbox, database, RAM, backup) | angka besar + label kecil lebih cepat dibaca daripada kalimat |
| `chip` | pilihan tunggal dari sedikit nilai (baris log 50/100/200/500, filter grup endpoint) | lebih ringkas daripada dropdown, tetap satu klik |
| kartu aksi (`action-tile`) | aksi yang mengubah sistem | target sentuh besar, ikon + label + satu baris keterangan; aksi merusak bertinta merah |
| cincin, pipa alur, grafik batang | ringkasan Dashboard (kesiapan, alur email, aktivitas 24 jam) | bentuk menjawab pertanyaan yang tidak terjawab oleh daftar angka |
| `badge` / `pill` | status tunggal (helper, routing, versi) | selalu muncul di tempat yang sama |
| rel langkah | progres setup 5 langkah | menunjukkan posisi tanpa membaca daftar |

## Keadaan yang wajib ada

Setiap panel yang menampilkan data punya empat keadaan: **loading** ("Memuat ..."), **kosong**
(kalimat yang menyebut langkah berikutnya), **error** (pesan Indonesia + detail mentah dari
Cloudflare bila ada), dan **terisi**. Panel yang hanya dirancang untuk keadaan ideal belum selesai.

## Aksesibilitas dan papan ketik

- `:focus-visible` = garis 2px `--brand-ink` + offset 2px pada semua kontrol. Tidak ada
  `outline:none` tanpa pengganti; di halaman inbox penggantinya adalah border aksen saat fokus.
- Urutan Tab mengikuti urutan visual: sidebar (12 panel), isi panel, kaki sidebar. Modal: fokus
  masuk ke tombol tutup, `Escape` menutup, fokus kembali ke tombol pemicu.
- Di layar ≤640px semua kontrol yang bisa disentuh minimal 44px (`.btn`, `.chip`, `.action-tile`,
  `input`, `select`, `.nav-item`). Tidak ada halaman yang boleh melebar: diukur di 390px, overflow ≤ 0.
- Kontras teks minimal 4,5:1 (teks besar 3:1), dihitung, bukan dikira.

## Gerak

Hover dan fokus 150-180ms; transisi cincin 350ms; spinner hanya saat memuat. Tanpa animasi masuk,
tanpa parallax. `prefers-reduced-motion` mematikan transisi.

## Motif identitas

1. **Status di header** (badge `versi: vX · helper: terpasang`) sebagai jawaban pertama atas
   "apakah semuanya hidup, dan versi apa yang jalan".
2. **Label teknis berbahasa Indonesia** yang menyebut tindakan nyata (`Simpan token`, `Pasang public
   hostname`, `Rapikan`), bukan istilah pemasaran.
3. **Titik status** (kisi `dotgrid`): hijau siap, kuning perlu dicek, merah bermasalah. Muncul
   identik di Dashboard, Diagnostik, Server, Tunnel, dan panel API, supaya satu warna selalu berarti
   hal yang sama.

## Aturan yang membentuk UI karena sistemnya

- Rahasia tidak pernah ditampilkan kembali: field token/password satu arah, dan contoh di panel API
  memakai placeholder (`$EMAIL_API_KEY`), bukan nilai sebenarnya.
- Aksi merusak selalu bertanya, dan pertanyaannya menyebut akibatnya (mis. `Matikan & hapus`
  menjelaskan catch-all dimatikan lebih dulu; `Logout tunnel` menjelaskan kredensial dihapus).
- Pesan galat Cloudflare ditampilkan apa adanya di `detail`, tidak diringkas menjadi "gagal".
- Batas sistem disebut di UI saat relevan: 5 domain diperiksa per putaran, 60/20/10/120 permintaan
  per menit, 5 MiB per email.

## Jangan

- Gradient latar, glow, glassmorphism, ikon dekoratif (sparkle/star/lightning), panah di tiap tombol.
- Angka atau klaim tanpa sumber; data yang tampil selalu berasal dari server.
- Tema terang: panel ini alat operator siang-malam, keputusan produk, bukan preferensi gaya.
- Meniru tampilan produk lain (Linear, Vercel, Stripe) secara menyeluruh.
- Teks dekoratif berlebih: kalau satu kalimat bisa diganti satu titik status, ganti.
- Karakter em dash (U+2014) di teks apa pun; pakai koma, titik, titik dua, atau tanda kurung.

## Dial

`Dial: ENERGY 2 / RHYTHM 2 / MOTION 1` (dikonfirmasi pemilik, 2026-11-12)

- ENERGY 2: hierarki jelas dan ada aksen brand, tapi tanpa teriakan.
- RHYTHM 2: bentuk komponen berbeda menurut isinya (tabel, titik, angka, grafik), bukan satu pola.
- MOTION 1: hampir statis, gerak hanya untuk umpan balik.

## Cara menerapkan (checklist sebelum kirim UI)

1. Tentukan peran: pekerjaan baru (kartu), daftar (tabel), fakta (kv), status (dotgrid), angka
   (tiles), pilihan (chip), aksi (action-tile), contoh kode (pre).
2. Tulis teks Indonesia yang menyebut tindakan nyata; tanpa em dash, tanpa istilah pemasaran.
3. Pastikan empat keadaan (loading/kosong/error/terisi) dan target sentuh 44px di layar sempit.
4. Hitung kontras pasangan baru (minimal 4,5:1 teks, 3:1 non-teks) sebelum menetapkan warna.
5. Naikkan `?v=N` pada tag skrip di `admin.html`/`index.html` setiap JS/CSS berubah.
6. Tutup dengan laporan Delivery Gate antislop (Hard Gate, Purpose-Gate, Liveliness, Craftsmanship).
