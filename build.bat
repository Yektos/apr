@echo off
setlocal
chcp 65001 >nul
echo === APR Engine derleme ===

where cmake >nul 2>nul
if errorlevel 1 goto nocmake
where go >nul 2>nul
if errorlevel 1 goto nogo

cmake -S . -B build -G "Visual Studio 17 2022" -A x64
if not errorlevel 1 goto build

echo Visual Studio 2022 bulunamadı, 2019 deneniyor...
if exist build rmdir /s /q build
cmake -S . -B build -G "Visual Studio 16 2019" -A x64
if errorlevel 1 goto fail

:build
cmake --build build --config Release
if errorlevel 1 goto fail

if exist dist rmdir /s /q dist
mkdir dist
xcopy /E /I /Y build\bin\Release\* dist\ >nul
echo.
echo Tamam. Çıktılar dist klasöründe. Not: bu betik yazarı tarafından test edilmedi.
exit /b 0

:nocmake
echo HATA: cmake bulunamadı.
exit /b 1
:nogo
echo HATA: go bulunamadı.
exit /b 1
:fail
echo HATA: derleme başarısız oldu.
exit /b 1
