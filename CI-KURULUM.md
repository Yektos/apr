# APR Engine — Workflow'u GitHub'a ekleme (tek adım)

Token'da `workflow` yetkisi olmadığı için workflow dosyasını ben push edemedim
GitHub her `.github/workflows/` değişikliğini reddediyor. **Bu tek adımı senin
yapman gerekiyor** — 30 saniye sürer.

GitHub'da şu an `.github/workflows/main.yml` **eski ve bozuk** durumda:
`ubuntu-latest` deniyor (CMakeLists Windows dışında hata verir) ve artifact yolu
`build/Release/` (doğrusu `build/bin/Release/`). Onu sil, yerine aşağıdakini koy.

---

## Adım 1 — Eski workflow'u sil

https://github.com/Yektos/apr/blob/master/.github/workflows/main.yml

Sağ üstteki **kalem (Edit)** → sağ üstteki **çöp kutusu (Delete file)** → Commit.
(Alternatif: dosyayı tamamen boşaltmak da olur; en temizi silmek.)

## Adım 2 — Yeni workflow'u ekle

https://github.com/Yektos/apr/new/master/.github/workflows

Ad alanına dosya adı olarak **`build.yml`** yaz (klasör otomatik oluşur), içine
aşağıdaki içeriği **olduğu gibi** yapıştır → **Commit changes**.

Kopyalanacak içerik `/home/user/apr/.github/workflows/build.yml` dosyasında
birebir duruyor. Aşağıdaki blok da aynıdır:

```yaml
name: build

# Hedef: yalnizca Windows. CMakeLists.txt Windows disinda bilerek hata verir.
on:
  push:
    branches: [ main, master ]
  pull_request:
  workflow_dispatch:

env:
  GO_VERSION: '1.22'
  ZIP_NAME: apr-engine-windows-x64

jobs:
  build:
    runs-on: windows-latest
    timeout-minutes: 30

    steps:
      - name: Kodu indir
        uses: actions/checkout@v4

      - name: Go kur
        uses: actions/setup-go@v5
        with:
          go-version: ${{ env.GO_VERSION }}
          cache: false

      - name: Ortamı doğrula
        shell: pwsh
        run: |
          cmake --version
          go version
          if (-not (Get-Command cl.exe -ErrorAction SilentlyContinue)) {
            $vs = & "${env:ProgramFiles(x86)}\Microsoft Visual Studio\Installer\vswhere.exe" -latest -property installationPath
            Write-Host "Visual Studio: $vs"
          }

      - name: CMake yapılandır (Visual Studio 2022, x64)
        run: cmake -S . -B build -G "Visual Studio 17 2022" -A x64 -DCMAKE_BUILD_TYPE=Release

      - name: Derle (Release)
        run: cmake --build build --config Release --parallel

      - name: Çıktıları doğrula
        shell: pwsh
        run: |
          $root = "build\bin\Release"
          $dll   = Join-Path $root "apr_engine.dll"
          $gui   = Join-Path $root "apr_engine_gui.exe"
          $bench = Join-Path $root "apr_bench.exe"
          Write-Host "--- build\bin\Release icerigi ---"
          Get-ChildItem -Recurse $root | Select-Object FullName, Length | Format-Table -AutoSize
          $missing = @()
          foreach ($f in @($dll, $gui, $bench)) { if (-not (Test-Path $f)) { $missing += $f } }
          $shaders = Join-Path $root "shaders"
          if (-not (Test-Path $shaders)) { $missing += $shaders }
          if ($missing.Count -gt 0) {
            Write-Error ("Eksik cikti: " + ($missing -join ", "))
            exit 1
          }

      - name: ZIP paketle (dist)
        shell: pwsh
        run: |
          $root = (Resolve-Path "build\bin\Release").Path
          $dist = Join-Path (Get-Location) "dist"
          New-Item -ItemType Directory -Force -Path $dist | Out-Null
          $zip = Join-Path $dist "${{ env.ZIP_NAME }}.zip"
          # ZIP kokunde: apr_engine.dll, apr_engine_gui.exe, apr_bench.exe, shaders\*
          Push-Location $root
          try {
            & "$env:SystemRoot\System32\tar.exe" -a -cf $zip -- *
          } finally { Pop-Location }
          if (-not (Test-Path $zip)) { Write-Error "ZIP olusmadi"; exit 1 }
          Get-ChildItem $dist

      - name: Artifact yükle
        uses: actions/upload-artifact@v4
        with:
          name: ${{ env.ZIP_NAME }}
          path: dist/${{ env.ZIP_NAME }}.zip
          if-no-files-found: error

      - name: Ham çıktılar
        uses: actions/upload-artifact@v4
        with:
          name: ${{ env.ZIP_NAME }}-dosyalar
          path: build/bin/Release/
          if-no-files-found: error
```

## Adım 3 — Çalıştır ve indir

1. Commit sonrası **Actions** sekmesinde `build` işi otomatik başlar
   (ya da Actions → build → **Run workflow** ile elle tetikle).
2. Bitince (yaklaşık 2–4 dk) çalışmaya tıkla → **Artifacts**:
   **`apr-engine-windows-x64`** → ZIP'i indir.
3. ZIP'i aç. Kökte şunlar olmalı:

```
apr_engine.dll
apr_engine_gui.exe      ← çift tıkla, Win32 arayüz açılır
apr_bench.exe           ← konsol: apr_bench.exe --warp  (GPU'suz test için)
shaders\*.hlsl
```

## Notlar

- Bu depodaki kaynakta benim bulup düzelttiğim iki şey zaten GitHub'da:
  `Store4(uint4)` → SM 5.0 için dört ayrı `Store` (shader artık derlenir) ve
  README'deki artifact/durum bilgileri.
- `main.yml` silinmeden `build.yml` eklenirse eski iş de görünür; ama eskisi
  `ubuntu-latest` yüzünden kırmızı olur. İkisini birlikte tutmanın anlamı yok,
  Adım 1'i atlama.
- CI'nın geçmesi "derleniyor" demektir; **"HD 5500'de X FPS" demek değildir.**
  Gerçek ölçüm için `apr_bench.exe`'yi kendi dizüstünde çalıştır
  (`--frames 600 --warmup 60`). Sonuçları abartmadan README'ye işle.
