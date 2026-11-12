package douyin

import (
	"os"
	"strconv"
	"strings"
)

// Fingerprint carries the browser/device values that are mirrored into request
// headers, query parameters and the a_bogus signature.  The defaults match the
// Python implementation's captured Chrome profile; every field can be
// overridden through Config or the DY_FP_* environment variables.
type Fingerprint struct {
	UA              string
	BrowserVersion  string
	EngineVersion   string
	ScreenWidth     string
	ScreenHeight    string
	CPUCoreNum      string
	DeviceMemory    string
	BrowserName     string
	OSName          string
	OSVersion       string
	Platform        string
	AcceptLanguage  string
	SecCHUA         string
	SecCHUAPlatform string
	WebGLVendor     string
	WebGLRenderer   string
	// Geo is the eight-value viewport tuple used by a_bogus:
	// innerW, innerH, outerW, outerH, availW, availH, screenW, screenH.
	Geo [8]int
}

const defaultUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/155.0.0.0 Safari/537.36"

// DefaultFingerprint returns the profile captured by the Python project.
func DefaultFingerprint() Fingerprint {
	f := Fingerprint{
		UA:              envOr("DY_FP_UA", defaultUA),
		BrowserVersion:  envOr("DY_FP_BROWSER_VERSION", "155.0.0.0"),
		EngineVersion:   envOr("DY_FP_ENGINE_VERSION", "155.0.0.0"),
		ScreenWidth:     envOr("DY_FP_SCREEN_WIDTH", "2560"),
		ScreenHeight:    envOr("DY_FP_SCREEN_HEIGHT", "1440"),
		CPUCoreNum:      envOr("DY_FP_CPU_CORE_NUM", "20"),
		DeviceMemory:    envOr("DY_FP_DEVICE_MEMORY", "32"),
		BrowserName:     envOr("DY_FP_BROWSER_NAME", "Chrome"),
		OSName:          envOr("DY_FP_OS_NAME", "Windows"),
		OSVersion:       envOr("DY_FP_OS_VERSION", "10"),
		Platform:        envOr("DY_FP_PLATFORM", "Win32"),
		AcceptLanguage:  envOr("DY_FP_ACCEPT_LANGUAGE", "zh-CN,zh;q=0.9,en;q=0.8,zh-TW;q=0.7,ja;q=0.6"),
		SecCHUAPlatform: envOr("DY_FP_SEC_CH_UA_PLATFORM", `"Windows"`),
		WebGLVendor:     envOr("DY_FP_WEBGL_VENDOR", "Google Inc. (NVIDIA)"),
		WebGLRenderer:   envOr("DY_FP_WEBGL_RENDERER", "ANGLE (NVIDIA, NVIDIA GeForce RTX 5060 Ti (0x00002D04) Direct3D11 vs_5_0 ps_5_0, D3D11)"),
	}
	major := strings.Split(f.BrowserVersion, ".")[0]
	if custom := os.Getenv("DY_FP_SEC_CH_UA"); custom != "" {
		f.SecCHUA = custom
	} else {
		f.SecCHUA = `"Google Chrome";v="` + major + `", "Chromium";v="` + major + `", "Not(A:Brand";v="24"`
	}
	w := atoiDefault(f.ScreenWidth, 2560)
	h := atoiDefault(f.ScreenHeight, 1440)
	f.Geo = [8]int{
		intEnv("DY_FP_INNER_WIDTH", w),
		intEnv("DY_FP_INNER_HEIGHT", h-225),
		intEnv("DY_FP_OUTER_WIDTH", w),
		intEnv("DY_FP_OUTER_HEIGHT", h-48),
		intEnv("DY_FP_AVAIL_WIDTH", w),
		intEnv("DY_FP_AVAIL_HEIGHT", h-48),
		w,
		h,
	}
	return f
}

// mergeFingerprint fills zero-valued fields from base.  It lets callers pass a
// partial override such as only UA or only screen dimensions.
func mergeFingerprint(base, override Fingerprint) Fingerprint {
	if override.UA != "" {
		base.UA = override.UA
	}
	if override.BrowserVersion != "" {
		base.BrowserVersion = override.BrowserVersion
	}
	if override.EngineVersion != "" {
		base.EngineVersion = override.EngineVersion
	}
	if override.ScreenWidth != "" {
		base.ScreenWidth = override.ScreenWidth
	}
	if override.ScreenHeight != "" {
		base.ScreenHeight = override.ScreenHeight
	}
	if override.CPUCoreNum != "" {
		base.CPUCoreNum = override.CPUCoreNum
	}
	if override.DeviceMemory != "" {
		base.DeviceMemory = override.DeviceMemory
	}
	if override.BrowserName != "" {
		base.BrowserName = override.BrowserName
	}
	if override.OSName != "" {
		base.OSName = override.OSName
	}
	if override.OSVersion != "" {
		base.OSVersion = override.OSVersion
	}
	if override.Platform != "" {
		base.Platform = override.Platform
	}
	if override.AcceptLanguage != "" {
		base.AcceptLanguage = override.AcceptLanguage
	}
	if override.SecCHUAPlatform != "" {
		base.SecCHUAPlatform = override.SecCHUAPlatform
	}
	if override.WebGLVendor != "" {
		base.WebGLVendor = override.WebGLVendor
	}
	if override.WebGLRenderer != "" {
		base.WebGLRenderer = override.WebGLRenderer
	}
	if override.Geo != ([8]int{}) {
		base.Geo = override.Geo
	}
	if override.SecCHUA != "" {
		base.SecCHUA = override.SecCHUA
	} else if override.BrowserVersion != "" {
		major := strings.Split(base.BrowserVersion, ".")[0]
		base.SecCHUA = `"Google Chrome";v="` + major + `", "Chromium";v="` + major + `", "Not(A:Brand";v="24"`
	}
	return base
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func atoiDefault(v string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return fallback
	}
	return n
}

func intEnv(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
