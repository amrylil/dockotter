# Panduan Logo Dockotter

**Ide:** huruf D dengan siluet berang-berang di ruang kosongnya. Nama, hewan, dan ikon menjadi satu bentuk.

Contoh pemakaian: [brand-preview.png](brand-preview.png)

## Pilih file

| Kebutuhan | File |
| --- | --- |
| Logo utama | `dockotter-horizontal-color.svg` di latar terang, `-dark.svg` di latar gelap |
| Ruang sempit atau hampir persegi | `dockotter-stacked-*.svg` |
| Hanya simbol, 32 px ke atas | `dockotter-symbol-*.svg` |
| Hanya simbol, di bawah 32 px | `dockotter-symbol-small.svg` |
| Cetak satu warna, stempel, bordir | `*-mono.svg` |
| Ikon aplikasi dan avatar | `dockotter-app-icon.svg`; `-maskable.svg` untuk Android dan iOS |
| PNG siap pakai | `png/` |
| Favicon dan ikon yang dipakai panel | [`web/public/`](../../web/public/) |

Logo di dalam panel ada di `web/src/components/BrandMark.svelte`. Jika gambarnya berubah, perbarui keduanya.

Pada logo horizontal, simbolnya **adalah** huruf D. Jangan menulis "Dockotter" lengkap di sebelahnya.

## Warna

| Nama | HEX | RGB | Dipakai untuk |
| --- | --- | --- | --- |
| Harbour Cobalt | `#0B57D0` | 11, 87, 208 | D di latar terang, ikon aplikasi |
| Harbour Sky | `#3B82F6` | 59, 130, 246 | D di latar gelap |
| Harbour Slate | `#0F1F33` | 15, 31, 51 | Tulisan di latar terang |
| White | `#FFFFFF` | 255, 255, 255 | Berang-berang dan tulisan di latar gelap |

Versi kecil memakai `#2563EB`, supaya satu file terbaca di tab browser terang maupun gelap. Nilai CMYK dan Pantone belum ditentukan; minta contoh cetak sebelum mencetak banyak.

## Jarak dan ukuran minimum

- Sisakan ruang kosong selebar **seperempat tinggi D** di semua sisi.
- Logo horizontal: paling kecil 100 px lebarnya. Di bawah itu, pakai simbol.
- Simbol kecil: paling kecil 16 px.

## Jangan

- Memutar, meregangkan, atau membalik arah berang-berang.
- Memberi bayangan, gradasi, atau garis tepi.
- Memakai versi `color` di latar gelap atau berwarna, karena berang-berangnya transparan. Pakai versi `dark` atau ikon aplikasi.
- Mengetik ulang tulisannya dengan font. Hurufnya digambar khusus.
