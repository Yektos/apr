# APR Engine (Adaptive Pixel Reuse)

Eski bilgisayarlar için D3D11 tabanlı piksel yeniden kullanım denemesi ve ölçüm aracı.
Hedef donanım: Intel Core i3-5005U, Intel HD Graphics 5500, 8 GB RAM, Windows 10 64-bit.

> **UYARI:** Bu kodun hiçbir kısmı derlenmedi veya çalıştırılmadı. Derleme hataları olabilir.
> Hiçbir performans sonucu yoktur ve uydurulmamıştır. Tüm sayılar Test sekmesindeki gerçek ölçümden gelir.

## Durum Tablosu

| Bileşen | Yazıldı | Test edildi | Not |
|---|---|---|---|
| C++ DLL (`apr_engine.dll`), C uyumlu arayüz | Evet | Hayır (test edilmedi) | Derlenmedi |
| D3D11 benchmark (standart / APR, aynı sahne, GPU zaman damgaları) | Evet | Hayır (test edilmedi) | |
| HLSL SM5.0: proxy+karşılaştırma CS, args CS, hata CS, yeniden kullanım PS, ağır PS, blok VS | Evet | Hayır (test edilmedi) | Çalışma zamanında `D3DCompileFromFile` ile derlenir |
| compute + `DrawInstancedIndirect` | Evet | Hayır (test edilmedi) | |
| Periyodik yenileme (kademeli, blok bazlı) | Evet | Hayır (test edilmedi) | |
| Hareket telafisi | Kısmen | Hayır (test edilmedi) | Yalnızca tamsayı global kaydırma. Oyun hareket vektörü: yazılmadı |
| Görüntü hatası (RMSE, PSNR, maks fark, kötü piksel %) | Evet | Hayır (test edilmedi) | GPU'da hesaplanır, sonda tek okuma |
| Otomatik kapatma (`governor.h`) | Evet | Hayır (test edilmedi) | Benchmark'ta çevrimdışı simülasyon. Canlı yol: yazılmadı |
| Go Win32 arayüz (menü + 6 sekme, klasik görünüm) | Evet | Hayır (test edilmedi) | Derlenmedi |
| Konsol benchmark (`apr_bench.exe`) | Evet | Hayır (test edilmedi) | |
| CMake, `build.bat`, GitHub Actions (`build.yml`) | Evet | CI: derler ve çıktıyı doğrular | Sonuç Actions sekmesinde görünür; yerel `build.bat` test edilmedi |
| HD 5500 üzerinde gerçek ölçüm | - | Yapılmadı | Sonuç yok |
| Oyun içine hook / enjeksiyon | Yazılmadı | - | Bilerek: anti-hile sistemleriyle çakışma riski |
| Canlı önizleme, Present, 60 FPS sınırı | Yazılmadı | - | Sunum yolu olmadığı için sınır uygulanmadı |
| Kare üretimi (frame generation) | Yazılmadı | - | |

## Klasör Yapısı

```
CMakeLists.txt
build.bat
README.md
.github/workflows/build.yml
native/include/apr_engine.h      C uyumlu arayüz
native/src/benchmark.cpp         D3D11 benchmark ve APR hattı
native/src/adapters.cpp          Adaptör listesi, sürüm
native/src/governor.h            Otomatik kapatma mantığı
native/src/bench_cli.cpp         Konsol benchmark
native/shaders/*.hlsl            SM5.0 gölgelendiriciler
go/                              Win32 arayüz (bağımlılık yok, cgo yok)
```

## Derleme

Gereksinimler: Visual Studio 2019/2022 (MSVC, C++ iş yükü), CMake 3.20+, Go 1.21+.
Windows dışı derleme desteklenmez (D3D11).

### GitHub Actions (önerilen)

ZIP içeriğini depo köküne yükleyin. `.github/workflows/build.yml` otomatik çalışır:

1. `windows-latest` üzerinde MSVC + CMake + Go 1.22 kurulur.
2. `cmake -G "Visual Studio 17 2022" -A x64` ile yapılandırılır, Release derlenir.
3. Çıktılar doğrulanır: `apr_engine.dll`, `apr_engine_gui.exe`, `apr_bench.exe`,
   `shaders\` eksikse iş başarısız sayılır.
4. ZIP paketlenir ve artifact olarak yüklenir.

Artifact adı: **`apr-engine-windows-x64`** (ZIP). GitHub → Actions → son çalışma →
Artifacts bölümünden indirin. ZIP kökünde şunlar vardır:

```
apr_engine.dll
apr_engine_gui.exe        (Windows GUI arayüzü)
apr_bench.exe             (konsol benchmark)
shaders\*.hlsl           (çalışma zamanında derlenir; DLL'in yanında olmalı)
```

CI yalnızca derlemenin geçtiğini kanıtlar. Gerçek FPS/GPU ölçümü ve arayüzün
işlevsel doğruluğu ancak hedef donanımda (HD Graphics 5500 sınıfı) elle
çalıştırılarak görülür; bu depoda öyle bir ölçüm sonucu **yoktur**.

### Yerel

`build.bat` çalıştırın (Visual Studio 2022/2019, CMake, Go kurulu olmalı).
Çıktı `dist\` klasörüne kopyalanır. Betik yazarı tarafından test edilmedi.

## Teknik Tasarım (benchmark sahnesi)

Sahne: dünya koordinatında statik ağır arka plan (fbm), ekranda animasyonlu panel, hareketli küre.
Kamera kayması açıksa kare başına tamsayı piksel kayar (hareket vektörü bilinir).

Her kare, aynı sahne ve aynı zaman değeriyle:

1. **Standart**: tam ekran ağır piksel gölgelendirici.
2. **APR proxy CS**: ucuz imza (arka plan, panel, küre örtüsü) hesaplanır, önceki karenin hareket telafili imzasıyla blok bazında karşılaştırılır. Değişen, ekran dışından gelen, eşik üstü veya yenileme sırası gelen bloklar listeye eklenir.
3. **Args CS**: sayaçtan `DrawInstancedIndirect` argümanı yazılır (CPU okuması yok).
4. **Yeniden kullanım**: önceki kare kaydırılarak kopyalanır.
5. **Ağır geçiş**: yalnızca listedeki bloklar için `DrawInstancedIndirect`.
6. **Hata CS**: standart ve APR çıktısı GPU'da karşılaştırılır.

Zamanlama: Her karede 5 zaman damgası + disjoint sorgusu. Sorgular döngü sırasında okunmaz, sonda toplu okunur. Hata istatistikleri için de yalnızca sonda tek okuma vardır.

## Bilinen Sınırlar (dürüst liste)

- Gölgelendiriciler SM 5.0 hedefiyle yazılmıştır; `Store4`/`uint4` gibi SM 6 özellikleri
  kullanılmaz (indirect args yazımı dört ayrı `Store` çağrısıyla yapılır).
- Proxy, kendi ürettiği ucuz imzayı karşılaştırır. Ağır gölgelendiricide olup imzada olmayan değişiklikler yakalanmaz. Yenileme ve hata ölçümü bu riski gösterir.
- Eşik altı yavaş değişimler yenilemeye kadar birikir.
- Standart ve APR aynı karede ardışık çalışır. Önbellek etkileşimi sonuçları etkileyebilir.
- Zaman damgası süreleri GPU süresidir. "Eşdeğer kare/sn" = 1000 / ms ve sunum içermez.
- Otomatik kapatma benchmark'ta ölçülmüş sürelerle sonradan simüle edilir. Canlı motorda standart süre için periyodik prob karesi gerekir (yazılmadı).
- PSNR 100 dB, "özdeş" anlamına gelir.
- WARP seçeneği yalnızca doğruluk içindir, süreleri anlamsızdır.

## Güvenlik

Windows Defender, termal koruma veya sistem ayarlarına dokunulmaz. Anti-hile atlatma yoktur. Ağ bağlantısı ve telemetri yoktur. Yazılan tek dosyalar `apr_ayarlar.json` ve `apr_gunluk.txt` olup program klasöründedir.
