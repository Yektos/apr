//go:build windows

// APR Engine - klasik Win32 arayüz (2000-2006 görünümü). Derlenmedi / test edilmedi.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

func init() { runtime.LockOSThread() }

// Kontrol kimlikleri
const (
	idTab = 300

	mnSaveCfg  = 100
	mnSaveLog  = 101
	mnExit     = 102
	mnEngine   = 110
	mnDefaults = 111
	mnBench    = 120
	mnAdapters = 121
	mnDllCheck = 122
	mnAbout    = 130
	mnStatus   = 131

	idGoBench    = 200
	idGoAdapters = 201
	idGoSave     = 202
	idGameList   = 210
	idGameAdd    = 211
	idGameDel    = 212
	idCmbBlock   = 220
	idEdRefresh  = 221
	idEdThr      = 222
	idEdIter     = 223
	idChkAuto    = 224
	idBtnAdapt   = 225
	idBtnSaveCfg = 226
	idCmbRes     = 230
	idEdFrames   = 231
	idChkMotion  = 232
	idChkWarp    = 233
	idBtnRun     = 234
	idLogClear   = 240
	idLogSave    = 241
)

const (
	pgGenel = iota
	pgOyunlar
	pgPerf
	pgMotor
	pgTest
	pgGunluk
	pgCount
)

var (
	hInstance, hMain, hTab, hFont uintptr
	pages                         [pgCount][]uintptr

	hStatus, hGenelNative, hGameList                uintptr
	hStRam, hStCpu, hStCores, hStLast               uintptr
	hCmbBlock, hEdRefresh, hEdThr, hEdIter, hChkAuto uintptr
	hEdAdapters                                     uintptr
	hCmbRes, hEdFrames, hChkMotion, hChkWarp        uintptr
	hBtnRun, hEdResult, hEdLog                      uintptr

	logBuf string

	benchMu      sync.Mutex
	benchRes     benchResult
	benchCfg     benchConfig
	benchRunning bool

	lastIdle, lastKernel, lastUser uint64
)

var blockSizes = []int{8, 16, 32}
var resolutions = [][2]uint32{{960, 540}, {1280, 720}, {1920, 1080}}

func main() {
	loadSettings()
	initNative()

	icc := struct{ Size, Flags uint32 }{8, 0xFF}
	call(pInitCommonControlsEx, uintptr(unsafe.Pointer(&icc)))

	hInstance = call(pGetModuleHandleW, 0)
	cls := u16("APREngineWnd")
	var wc wndClassEx
	wc.Size = uint32(unsafe.Sizeof(wc))
	wc.WndProc = syscall.NewCallback(wndProc)
	wc.Instance = hInstance
	wc.Cursor = call(pLoadCursorW, 0, 32512)
	wc.Background = 16 // COLOR_BTNFACE + 1
	wc.ClassName = cls
	if call(pRegisterClassExW, uintptr(unsafe.Pointer(&wc))) == 0 {
		messageBox(0, "Pencere sınıfı kaydedilemedi.", "APR Engine", mbIconErr)
		return
	}

	const style = wsCaption | wsSysMenu | wsMinimizeBox
	rc := rectT{0, 0, 640, 470}
	menu := buildMenu()
	call(pAdjustWindowRectEx, uintptr(unsafe.Pointer(&rc)), style, 1, 0)
	title := u16("APR Engine - Uyarlanabilir Piksel Yeniden Kullanımı")
	hw := call(pCreateWindowExW, 0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)),
		style, 0x80000000, 0x80000000, uintptr(rc.Right-rc.Left), uintptr(rc.Bottom-rc.Top),
		0, menu, hInstance, 0)
	runtime.KeepAlive(title)
	runtime.KeepAlive(cls)
	if hw == 0 {
		messageBox(0, "Ana pencere oluşturulamadı.", "APR Engine", mbIconErr)
		return
	}
	call(pShowWindow, hw, swShow)
	call(pUpdateWindow, hw)

	var m msgT
	for {
		r := call(pGetMessageW, uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		call(pTranslateMessage, uintptr(unsafe.Pointer(&m)))
		call(pDispatchMessageW, uintptr(unsafe.Pointer(&m)))
	}
}

type menuItem struct {
	id   int
	text string
}

func popup(items []menuItem) uintptr {
	h := call(pCreatePopupMenu)
	for _, it := range items {
		if it.id == 0 {
			call(pAppendMenuW, h, mfSeparator, 0, 0)
			continue
		}
		p := u16(it.text)
		call(pAppendMenuW, h, mfString, uintptr(it.id), uintptr(unsafe.Pointer(p)))
		runtime.KeepAlive(p)
	}
	return h
}

func buildMenu() uintptr {
	bar := call(pCreateMenu)
	add := func(title string, items []menuItem) {
		sub := popup(items)
		p := u16(title)
		call(pAppendMenuW, bar, mfPopup, sub, uintptr(unsafe.Pointer(p)))
		runtime.KeepAlive(p)
	}
	add("Dosya", []menuItem{
		{mnSaveCfg, "Ayarları Kaydet"}, {mnSaveLog, "Günlüğü Kaydet"}, {0, ""}, {mnExit, "Çıkış"}})
	add("Ayarlar", []menuItem{
		{mnEngine, "Grafik Motoru Ayarları..."}, {mnDefaults, "Varsayılanlara Dön"}})
	add("Araçlar", []menuItem{
		{mnBench, "Benchmark Çalıştır"}, {mnAdapters, "Adaptörleri Listele"}, {mnDllCheck, "Yerel Motoru Denetle"}})
	add("Yardım", []menuItem{
		{mnStatus, "Uygulama Durumu"}, {mnAbout, "Hakkında"}})
	return bar
}

func ctl(pg int, class, text string, style, ex uint32, x, y, w, h int, id uintptr) uintptr {
	c, t := u16(class), u16(text)
	hw := call(pCreateWindowExW, uintptr(ex), uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(t)),
		uintptr(style|wsChild|wsVisible), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		hMain, id, hInstance, 0)
	runtime.KeepAlive(c)
	runtime.KeepAlive(t)
	sendMsg(hw, wmSetFont, hFont, 1)
	if pg >= 0 {
		pages[pg] = append(pages[pg], hw)
	}
	return hw
}

func static(pg int, text string, x, y, w, h int) uintptr {
	return ctl(pg, "STATIC", text, 0, 0, x, y, w, h, 0)
}
func group(pg int, text string, x, y, w, h int) uintptr {
	return ctl(pg, "BUTTON", text, bsGroupBox, 0, x, y, w, h, 0)
}
func button(pg int, text string, x, y, w, h int, id uintptr) uintptr {
	return ctl(pg, "BUTTON", text, wsTabStop, 0, x, y, w, h, id)
}
func check(pg int, text string, x, y, w, h int, id uintptr) uintptr {
	return ctl(pg, "BUTTON", text, bsAutoCheck|wsTabStop, 0, x, y, w, h, id)
}
func edit(pg int, text string, x, y, w, h int, id uintptr) uintptr {
	return ctl(pg, "EDIT", text, wsTabStop, wsExClientEdge, x, y, w, h, id)
}
func memo(pg int, x, y, w, h int, id uintptr) uintptr {
	return ctl(pg, "EDIT", "", esMultiline|esAutoVScroll|esReadOnly|wsVScroll, wsExClientEdge, x, y, w, h, id)
}
func combo(pg int, x, y, w, h int, id uintptr) uintptr {
	return ctl(pg, "COMBOBOX", "", cbsDropList|wsTabStop|wsVScroll, 0, x, y, w, h, id)
}

func createUI() {
	hFont = call(pGetStockObject, 17) // DEFAULT_GUI_FONT

	hTab = call(pCreateWindowExW, 0, uintptr(unsafe.Pointer(u16("SysTabControl32"))), 0,
		uintptr(wsChild|wsVisible|wsClipSiblings|wsTabStop), 6, 6, 628, 432, hMain, idTab, hInstance, 0)
	sendMsg(hTab, wmSetFont, hFont, 1)
	for i, name := range []string{"Genel", "Oyunlar", "Performans", "Grafik Motoru", "Test", "Günlük"} {
		p := u16(name)
		it := tcItem{Mask: tcifText, Text: p}
		sendMsg(hTab, tcmInsertItem, uintptr(i), uintptr(unsafe.Pointer(&it)))
		runtime.KeepAlive(p)
	}

	// ---- Genel ----
	group(pgGenel, "Durum", 16, 40, 608, 156)
	static(pgGenel, "APR Engine - Uyarlanabilir Piksel Yeniden Kullanımı (taslak sürüm)", 28, 60, 580, 16)
	hGenelNative = static(pgGenel, "", 28, 80, 580, 16)
	static(pgGenel, "Hedef: Intel Core i3-5005U / HD Graphics 5500, Direct3D 11, SM 5.0", 28, 100, 580, 16)
	static(pgGenel, "Oyun içine hook / enjeksiyon: YOK (yazılmadı)", 28, 120, 580, 16)
	static(pgGenel, "60 FPS sınırı: uygulanmadı (sunum yolu yok). Kare üretimi: yok.", 28, 140, 580, 16)
	static(pgGenel, "Ağ bağlantısı ve telemetri: YOK", 28, 160, 580, 16)
	group(pgGenel, "Hızlı İşlemler", 16, 204, 608, 62)
	button(pgGenel, "Benchmark Sekmesi", 28, 228, 170, 26, idGoBench)
	button(pgGenel, "Adaptörleri Listele", 208, 228, 170, 26, idGoAdapters)
	button(pgGenel, "Ayarları Kaydet", 388, 228, 170, 26, idGoSave)
	group(pgGenel, "Dürüstlük Notu", 16, 274, 608, 140)
	static(pgGenel, "Bu sürüm bağımsız bir D3D11 benchmark ve yönetim arayüzüdür. "+
		"Hiçbir ölçüm sonucu önceden gömülü değildir; ekrandaki tüm sayılar Test sekmesinde "+
		"çalıştırdığınız ölçümden gelir. Kod, yazarı tarafından derlenmemiş ve gerçek "+
		"donanımda test edilmemiştir. Hatalar olabilir.", 28, 296, 580, 100)

	// ---- Oyunlar ----
	static(pgOyunlar, "Kayıtlı oyun / uygulama yolları (yalnızca liste):", 28, 48, 580, 16)
	hGameList = ctl(pgOyunlar, "LISTBOX", "", lbsNotify|wsVScroll|wsBorder, wsExClientEdge, 28, 70, 430, 270, idGameList)
	button(pgOyunlar, "Ekle...", 470, 70, 140, 26, idGameAdd)
	button(pgOyunlar, "Kaldır", 470, 104, 140, 26, idGameDel)
	static(pgOyunlar, "Bu liste yalnızca kayıt amaçlıdır. APR Engine oyun işlemlerine DLL enjekte etmez, "+
		"API çağrılarını yakalamaz ve anti-hile sistemleriyle etkileşmez. Oyun entegrasyonu yazılmadı.", 28, 352, 580, 50)

	// ---- Performans ----
	group(pgPerf, "Sistem (salt okunur)", 16, 40, 608, 100)
	hStRam = static(pgPerf, "", 28, 62, 580, 16)
	hStCpu = static(pgPerf, "", 28, 84, 580, 16)
	hStCores = static(pgPerf, "", 28, 106, 580, 16)
	group(pgPerf, "Son Benchmark Özeti", 16, 150, 608, 200)
	hStLast = static(pgPerf, "Henüz ölçüm yapılmadı.", 28, 172, 580, 170)
	static(pgPerf, "Bu sekme ölçüm uydurmaz; yalnızca Windows'tan okunan bellek/CPU bilgisini ve son Test sonucunu gösterir.", 16, 360, 608, 36)

	// ---- Grafik Motoru ----
	group(pgMotor, "APR Parametreleri", 16, 40, 608, 190)
	static(pgMotor, "Blok boyutu (piksel):", 28, 66, 200, 16)
	hCmbBlock = combo(pgMotor, 240, 62, 100, 120, idCmbBlock)
	for _, b := range blockSizes {
		addString(hCmbBlock, cbAddString, fmt.Sprintf("%dx%d", b, b))
	}
	static(pgMotor, "Yenileme periyodu (kare):", 28, 96, 200, 16)
	hEdRefresh = edit(pgMotor, "", 240, 92, 100, 22, idEdRefresh)
	static(pgMotor, "Proxy eşiği (0..1):", 28, 126, 200, 16)
	hEdThr = edit(pgMotor, "", 240, 122, 100, 22, idEdThr)
	static(pgMotor, "Ağır gölgelendirici döngüsü:", 28, 156, 200, 16)
	hEdIter = edit(pgMotor, "", 240, 152, 100, 22, idEdIter)
	hChkAuto = check(pgMotor, "Maliyet kazancı aşarsa APR'yi otomatik kapat (benchmark'ta simülasyon)", 28, 190, 560, 20, idChkAuto)
	button(pgMotor, "Ayarları Kaydet", 440, 62, 150, 26, idBtnSaveCfg)
	group(pgMotor, "Grafik Adaptörleri", 16, 240, 608, 176)
	button(pgMotor, "Adaptörleri Listele", 28, 262, 160, 26, idBtnAdapt)
	hEdAdapters = memo(pgMotor, 28, 294, 584, 114, 0)

	// ---- Test ----
	group(pgTest, "Ölçüm Ayarları", 16, 40, 608, 132)
	static(pgTest, "Çözünürlük:", 28, 66, 110, 16)
	hCmbRes = combo(pgTest, 150, 62, 200, 120, idCmbRes)
	for _, r := range resolutions {
		addString(hCmbRes, cbAddString, fmt.Sprintf("%dx%d", r[0], r[1]))
	}
	static(pgTest, "Ölçülen kare sayısı:", 28, 96, 120, 16)
	hEdFrames = edit(pgTest, "600", 150, 92, 80, 22, idEdFrames)
	hChkMotion = check(pgTest, "Kamera kayması (2 piksel/kare, hareket telafisi dener)", 28, 122, 400, 20, idChkMotion)
	hChkWarp = check(pgTest, "WARP yazılım adaptörü (yalnızca doğruluk; süreler anlamsız)", 28, 144, 400, 20, idChkWarp)
	hBtnRun = button(pgTest, "Benchmark Çalıştır", 440, 62, 160, 30, idBtnRun)
	hEdResult = memo(pgTest, 16, 182, 608, 234, 0)

	// ---- Günlük ----
	hEdLog = memo(pgGunluk, 16, 40, 608, 340, 0)
	button(pgGunluk, "Temizle", 16, 388, 120, 26, idLogClear)
	button(pgGunluk, "Dosyaya Kaydet", 146, 388, 160, 26, idLogSave)

	hStatus = ctl(-1, "STATIC", "Hazır.", ssSunken, 0, 6, 444, 628, 20, 0)

	applySettingsToUI()
	for _, g := range settings.Games {
		addString(hGameList, lbAddString, g)
	}
	if nativeOK {
		setText(hGenelNative, "Yerel motor: yüklendi - "+nativeVer)
	} else {
		setText(hGenelNative, "Yerel motor: YÜKLENEMEDİ - "+nativeErr)
	}
	sendMsg(hChkMotion, bmSetCheck, 1, 0)
	sendMsg(hCmbRes, cbSetCurSel, 1, 0)
	showPage(pgGenel)
	call(pSetTimer, hMain, 1, 1000, 0)
	updatePerf()
	logf("Uygulama başlatıldı. Yerel motor yüklü mü: %v", nativeOK)
	if !nativeOK {
		logf("%s", nativeErr)
	}
}

func applySettingsToUI() {
	idx := 1
	for i, b := range blockSizes {
		if b == settings.BlockSize {
			idx = i
		}
	}
	sendMsg(hCmbBlock, cbSetCurSel, uintptr(idx), 0)
	setText(hEdRefresh, strconv.Itoa(settings.RefreshPeriod))
	setText(hEdThr, strconv.FormatFloat(settings.Threshold, 'f', 3, 64))
	setText(hEdIter, strconv.Itoa(settings.HeavyIter))
	v := uintptr(0)
	if settings.AutoOff {
		v = 1
	}
	sendMsg(hChkAuto, bmSetCheck, v, 0)
}

func readSettingsFromUI() {
	if i := int(sendMsg(hCmbBlock, cbGetCurSel, 0, 0)); i >= 0 && i < len(blockSizes) {
		settings.BlockSize = blockSizes[i]
	}
	if v, err := strconv.Atoi(strings.TrimSpace(getText(hEdRefresh))); err == nil && v >= 1 && v <= 600 {
		settings.RefreshPeriod = v
	}
	t := strings.ReplaceAll(strings.TrimSpace(getText(hEdThr)), ",", ".")
	if v, err := strconv.ParseFloat(t, 64); err == nil && v >= 0 && v <= 1 {
		settings.Threshold = v
	}
	if v, err := strconv.Atoi(strings.TrimSpace(getText(hEdIter))); err == nil && v >= 1 && v <= 64 {
		settings.HeavyIter = v
	}
	settings.AutoOff = sendMsg(hChkAuto, bmGetCheck, 0, 0) == 1
}

func showPage(p int) {
	for i := range pages {
		cmd := uintptr(swHide)
		if i == p {
			cmd = swShow
		}
		for _, h := range pages[i] {
			call(pShowWindow, h, cmd)
		}
	}
}

func setStatus(s string) { setText(hStatus, s) }

func logf(format string, a ...interface{}) {
	line := time.Now().Format("15:04:05") + "  " + fmt.Sprintf(format, a...)
	logBuf += line + "\r\n"
	setText(hEdLog, logBuf)
	n := uintptr(len(utf16.Encode([]rune(strings.ReplaceAll(logBuf, "\r\n", "\n")))) + strings.Count(logBuf, "\r\n"))
	sendMsg(hEdLog, emSetSel, n, n)
	sendMsg(hEdLog, emScrollCaret, 0, 0)
}

func updatePerf() {
	var ms memStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	if call(pGlobalMemoryStatusEx, uintptr(unsafe.Pointer(&ms))) != 0 {
		setText(hStRam, fmt.Sprintf("Bellek: toplam %d MB, boş %d MB, kullanım %%%d",
			ms.TotalPhys>>20, ms.AvailPhys>>20, ms.MemoryLoad))
	}
	var idle, kernel, user uint64
	if call(pGetSystemTimes, uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))) != 0 {
		if lastKernel != 0 {
			di, dk, du := idle-lastIdle, kernel-lastKernel, user-lastUser
			if tot := dk + du; tot > 0 {
				setText(hStCpu, fmt.Sprintf("CPU kullanımı (son 1 sn): %%%.0f", (1-float64(di)/float64(tot))*100))
			}
		}
		lastIdle, lastKernel, lastUser = idle, kernel, user
	}
	setText(hStCores, fmt.Sprintf("Mantıksal işlemci sayısı: %d", runtime.NumCPU()))
}

func readBenchConfig() benchConfig {
	readSettingsFromUI()
	c := defaultBenchConfig()
	if i := int(sendMsg(hCmbRes, cbGetCurSel, 0, 0)); i >= 0 && i < len(resolutions) {
		c.Width, c.Height = resolutions[i][0], resolutions[i][1]
	}
	if v, err := strconv.Atoi(strings.TrimSpace(getText(hEdFrames))); err == nil && v >= 30 && v <= 4000 {
		c.Frames = uint32(v)
	} else {
		setText(hEdFrames, "600")
	}
	c.BlockSize = uint32(settings.BlockSize)
	c.RefreshPeriod = uint32(settings.RefreshPeriod)
	c.Threshold = float32(settings.Threshold)
	c.HeavyIter = uint32(settings.HeavyIter)
	if sendMsg(hChkMotion, bmGetCheck, 0, 0) == 1 {
		c.CamVx, c.CamVy = 2, 0
	} else {
		c.CamVx, c.CamVy = 0, 0
	}
	if sendMsg(hChkWarp, bmGetCheck, 0, 0) == 1 {
		c.UseWarp = 1
	}
	return c
}

func startBenchmark() {
	if !nativeOK {
		messageBox(hMain, "Yerel motor yüklenemedi:\n"+nativeErr, "APR Engine", mbIconErr)
		return
	}
	if benchRunning {
		return
	}
	sendMsg(hTab, 0x130C, pgTest, 0) // TCM_SETCURSEL
	showPage(pgTest)
	cfg := readBenchConfig()
	benchRunning = true
	call(pEnableWindow, hBtnRun, 0)
	setText(hEdResult, "Ölçüm çalışıyor, lütfen bekleyin...")
	setStatus("Benchmark çalışıyor...")
	logf("Benchmark başladı: %dx%d, blok %d, kare %d, kamera (%d,%d), WARP=%d",
		cfg.Width, cfg.Height, cfg.BlockSize, cfg.Frames, cfg.CamVx, cfg.CamVy, cfg.UseWarp)
	go func() {
		res := runBenchmark(cfg)
		benchMu.Lock()
		benchRes, benchCfg = res, cfg
		benchMu.Unlock()
		call(pPostMessageW, hMain, wmBenchDone, 0, 0)
	}()
}

func onBenchDone() {
	benchMu.Lock()
	r, c := benchRes, benchCfg
	benchMu.Unlock()
	benchRunning = false
	call(pEnableWindow, hBtnRun, 1)
	if r.Ok == 0 {
		msg := cstr(r.ErrorText[:])
		if msg == "" {
			msg = "bilinmeyen hata"
		}
		setText(hEdResult, "HATA: "+msg)
		setText(hStLast, "Son ölçüm başarısız: "+msg)
		setStatus("Benchmark başarısız.")
		logf("Benchmark HATA: %s", msg)
		return
	}
	txt := formatResult(c, r)
	setText(hEdResult, txt)
	setText(hStLast, txt)
	setStatus("Benchmark tamamlandı.")
	logf("Benchmark tamamlandı: standart %.3f ms, APR %.3f ms, oran %.3fx", r.StdAvgMs, r.AprAvgMs, r.Speedup)
}

func formatResult(c benchConfig, r benchResult) string {
	var b strings.Builder
	w := func(f string, a ...interface{}) { fmt.Fprintf(&b, f+"\n", a...) }
	w("Adaptör: %s", cstr(r.AdapterName[:]))
	if r.IsSoftware != 0 {
		w("UYARI: Yazılım (WARP) adaptörü. Süreler HD 5500 için anlamsızdır.")
	}
	w("Sahne: %dx%d, blok %dx%d, kare %d, kamera (%d,%d), yenileme %d, eşik %.3f, döngü %d",
		c.Width, c.Height, c.BlockSize, c.BlockSize, c.Frames, c.CamVx, c.CamVy, c.RefreshPeriod, c.Threshold, c.HeavyIter)
	w("Geçerli zaman damgalı kare: %d / %d", r.TimestampsValid, r.FramesMeasured)
	w("")
	w("GPU süresi (ms)        ortalama     p95")
	w("  Standart            %9.3f  %9.3f", r.StdAvgMs, r.StdP95Ms)
	w("  APR toplam          %9.3f  %9.3f", r.AprAvgMs, r.AprP95Ms)
	w("    proxy+liste       %9.3f", r.ProxyMs)
	w("    yeniden kullanım  %9.3f", r.ReuseMs)
	w("    ağır geçiş        %9.3f", r.HeavyMs)
	w("Hız oranı (standart / APR): %.3fx", r.Speedup)
	if r.AprAvgMs > 0 && r.StdAvgMs > 0 {
		w("GPU-süre tabanlı eşdeğer kare/sn (sunum yok): standart %.1f, APR %.1f", 1000/r.StdAvgMs, 1000/r.AprAvgMs)
	}
	w("Yeniden çizilen blok (ort.): %%%.2f", r.DirtyPercent)
	w("")
	w("Görüntü hatası (APR - standart):")
	w("  RMSE %.5f   PSNR %.2f dB (100 = özdeş)", r.Rmse, r.PsnrDb)
	w("  En büyük kanal farkı %.0f/255   Kötü piksel %%%.4f (fark > 2/255)", r.MaxAbsErr, r.BadPixelPercent)
	w("")
	if r.AprAvgMs >= r.StdAvgMs {
		w("Sonuç: Bu ayarlarda APR maliyeti kazancı aşıyor; otomatik kapatma devreye girmeliydi.")
	} else {
		w("Sonuç: Bu ayarlarda APR GPU süresini azalttı. Görüntü hatasını yukarıdan değerlendirin.")
	}
	if c.AutoOffNote() {
		w("Otomatik kapatma (çevrimdışı simülasyon): kapalı kare %d, ilk kapanma karesi %d", r.GovDisabledFrames, r.GovFirstDisable)
	}
	w("")
	w("Not: 60 FPS sınırı uygulanmadı; üretilen kare yok; ölçüm tek sahne, tek çalıştırma.")
	return b.String()
}

// Otomatik kapatma notu her zaman gösterilir (ayar yalnızca canlı yol içindir, o yazılmadı).
func (c benchConfig) AutoOffNote() bool { return true }

func pickGame() {
	buf := make([]uint16, 1024)
	filter := utf16.Encode([]rune("Uygulamalar (*.exe)\x00*.exe\x00Tüm dosyalar\x00*.*\x00\x00"))
	title := u16("Oyun / uygulama seç")
	var ofn openFileName
	ofn.StructSize = uint32(unsafe.Sizeof(ofn))
	ofn.Owner = hMain
	ofn.Filter = &filter[0]
	ofn.File = &buf[0]
	ofn.MaxFile = uint32(len(buf))
	ofn.Title = title
	ofn.Flags = 0x1000 | 0x800 | 0x80000
	r := call(pGetOpenFileNameW, uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(filter)
	runtime.KeepAlive(title)
	if r == 0 {
		return
	}
	path := syscall.UTF16ToString(buf)
	if path == "" {
		return
	}
	settings.Games = append(settings.Games, path)
	addString(hGameList, lbAddString, path)
	logf("Oyun listesine eklendi: %s", path)
}

func removeGame() {
	i := int(sendMsg(hGameList, lbGetCurSel, 0, 0))
	if i < 0 || i >= len(settings.Games) {
		return
	}
	logf("Oyun listesinden kaldırıldı: %s", settings.Games[i])
	settings.Games = append(settings.Games[:i], settings.Games[i+1:]...)
	sendMsg(hGameList, lbDeleteStr, uintptr(i), 0)
}

func doSaveSettings() {
	readSettingsFromUI()
	if err := saveSettings(); err != nil {
		messageBox(hMain, "Ayarlar kaydedilemedi:\n"+err.Error(), "APR Engine", mbIconErr)
		logf("Ayar kaydı HATA: %v", err)
		return
	}
	setStatus("Ayarlar kaydedildi: " + settingsPath())
	logf("Ayarlar kaydedildi: %s", settingsPath())
}

func doSaveLog() {
	p := filepath.Join(exeDir(), "apr_gunluk.txt")
	if err := os.WriteFile(p, []byte(strings.ReplaceAll(logBuf, "\r\n", "\n")), 0o644); err != nil {
		messageBox(hMain, "Günlük kaydedilemedi:\n"+err.Error(), "APR Engine", mbIconErr)
		return
	}
	setStatus("Günlük kaydedildi: " + p)
}

func listAdapters() {
	txt := queryAdapters()
	setText(hEdAdapters, txt)
	sendMsg(hTab, 0x130C, pgMotor, 0)
	showPage(pgMotor)
	logf("Adaptörler listelendi.")
}

func selectTab(p int) {
	sendMsg(hTab, 0x130C, uintptr(p), 0) // TCM_SETCURSEL
	showPage(p)
}

func onCommand(id, code int) {
	switch id {
	case mnSaveCfg, idGoSave, idBtnSaveCfg:
		doSaveSettings()
	case mnSaveLog, idLogSave:
		doSaveLog()
	case mnExit:
		call(pDestroyWindow, hMain)
	case mnEngine:
		selectTab(pgMotor)
	case mnDefaults:
		settings.BlockSize, settings.RefreshPeriod, settings.Threshold, settings.HeavyIter, settings.AutoOff = 16, 30, 0.02, 12, true
		applySettingsToUI()
		logf("Ayarlar varsayılanlara döndürüldü (kaydedilmedi).")
	case mnBench, idBtnRun:
		startBenchmark()
	case idGoBench:
		selectTab(pgTest)
	case mnAdapters, idGoAdapters, idBtnAdapt:
		listAdapters()
	case mnDllCheck:
		if nativeOK {
			messageBox(hMain, "Yerel motor yüklü:\n"+nativeVer, "APR Engine", mbIconInfo)
		} else {
			messageBox(hMain, "Yerel motor yüklenemedi:\n"+nativeErr+
				"\n\napr_engine.dll ve shaders klasörü bu EXE ile aynı klasörde olmalıdır.", "APR Engine", mbIconErr)
		}
	case idGameAdd:
		pickGame()
	case idGameDel:
		removeGame()
	case idLogClear:
		logBuf = ""
		setText(hEdLog, "")
	case mnStatus:
		messageBox(hMain, "Durum özeti:\n\n"+
			"- Kod yazıldı; derlenmedi ve test edilmedi.\n"+
			"- Gerçek donanımda ölçüm yapılmadı.\n"+
			"- Oyun entegrasyonu, canlı önizleme, 60 FPS sınırı, kare üretimi: yazılmadı.\n"+
			"- Ağ ve telemetri yok.", "APR Engine - Durum", mbIconInfo)
	case mnAbout:
		messageBox(hMain, "APR Engine 0.1.0-taslak\nUyarlanabilir Piksel Yeniden Kullanımı\n\n"+
			"Go (Win32 arayüz) + C++ (D3D11 motor) + HLSL SM5.0\nDerlenmedi / test edilmedi.", "Hakkında", mbIconInfo)
	}
	_ = code
}

func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch uint32(msg) {
	case wmCreate:
		hMain = hwnd
		createUI()
		return 0
	case wmCommand:
		onCommand(int(wp&0xFFFF), int((wp>>16)&0xFFFF))
		return 0
	case wmNotify:
		nm := (*nmHdr)(unsafe.Pointer(lp))
		if nm.IdFrom == idTab && int32(nm.Code) == tcnSelChange {
			showPage(int(sendMsg(hTab, tcmGetCurSel, 0, 0)))
		}
		return 0
	case wmTimer:
		updatePerf()
		return 0
	case wmBenchDone:
		onBenchDone()
		return 0
	case wmDestroy:
		call(pKillTimer, hwnd, 1)
		call(pPostQuitMessage, 0)
		return 0
	}
	return call(pDefWindowProcW, hwnd, msg, wp, lp)
}
