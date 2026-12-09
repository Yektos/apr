//go:build windows

package main

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

// C yapılarıyla birebir aynı düzen (native/include/apr_engine.h). Boyutlar: 48 ve 520.
type benchConfig struct {
	StructSize    uint32
	Width, Height uint32
	BlockSize     uint32
	Frames        uint32
	Warmup        uint32
	CamVx, CamVy  int32
	RefreshPeriod uint32
	Threshold     float32
	HeavyIter     uint32
	UseWarp       uint32
}

type benchResult struct {
	StructSize        uint32
	Ok                uint32
	IsSoftware        uint32
	TimestampsValid   uint32
	FramesMeasured    uint32
	GovDisabledFrames uint32
	GovFirstDisable   int32
	Reserved          uint32
	AdapterName       [128]byte
	ErrorText         [256]byte
	StdAvgMs          float64
	StdP95Ms          float64
	AprAvgMs          float64
	AprP95Ms          float64
	ProxyMs           float64
	ReuseMs           float64
	HeavyMs           float64
	Speedup           float64
	DirtyPercent      float64
	Rmse              float64
	PsnrDb            float64
	MaxAbsErr         float64
	BadPixelPercent   float64
}

var (
	nativeOK  bool
	nativeErr string
	nativeVer string

	pRunBench *syscall.LazyProc
	pAdapters *syscall.LazyProc
	pVersion  *syscall.LazyProc
)

func initNative() {
	path := filepath.Join(exeDir(), "apr_engine.dll")
	d := syscall.NewLazyDLL(path)
	if err := d.Load(); err != nil {
		nativeErr = "apr_engine.dll yüklenemedi: " + err.Error()
		return
	}
	pRunBench = d.NewProc("apr_run_benchmark")
	pAdapters = d.NewProc("apr_query_adapters")
	pVersion = d.NewProc("apr_get_version")
	for _, p := range []*syscall.LazyProc{pRunBench, pAdapters, pVersion} {
		if err := p.Find(); err != nil {
			nativeErr = "DLL içinde işlev bulunamadı: " + err.Error()
			return
		}
	}
	nativeOK = true
	buf := make([]byte, 256)
	pVersion.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	nativeVer = cstr(buf)
}

func cstr(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

func defaultBenchConfig() benchConfig {
	return benchConfig{
		StructSize:    uint32(unsafe.Sizeof(benchConfig{})),
		Width:         1280,
		Height:        720,
		BlockSize:     16,
		Frames:        600,
		Warmup:        60,
		CamVx:         2,
		RefreshPeriod: 30,
		Threshold:     0.02,
		HeavyIter:     12,
	}
}

func runBenchmark(cfg benchConfig) benchResult {
	var res benchResult
	res.StructSize = uint32(unsafe.Sizeof(res))
	if !nativeOK {
		copy(res.ErrorText[:], nativeErr)
		return res
	}
	cfg.StructSize = uint32(unsafe.Sizeof(cfg))
	pRunBench.Call(uintptr(unsafe.Pointer(&cfg)), uintptr(unsafe.Pointer(&res)))
	return res
}

func queryAdapters() string {
	if !nativeOK {
		return nativeErr
	}
	buf := make([]byte, 8192)
	pAdapters.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return cstr(buf)
}
