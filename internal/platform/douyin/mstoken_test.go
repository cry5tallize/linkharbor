package douyin

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func testFingerprint() Fingerprint {
	return Fingerprint{
		UA:              defaultUA,
		BrowserVersion:  "155.0.0.0",
		EngineVersion:   "155.0.0.0",
		ScreenWidth:     "2560",
		ScreenHeight:    "1440",
		CPUCoreNum:      "20",
		DeviceMemory:    "32",
		BrowserName:     "Chrome",
		OSName:          "Windows",
		OSVersion:       "10",
		Platform:        "Win32",
		AcceptLanguage:  "zh-CN,zh;q=0.9,en;q=0.8,zh-TW;q=0.7,ja;q=0.6",
		SecCHUA:         `"Google Chrome";v="155", "Chromium";v="155", "Not(A:Brand";v="24"`,
		SecCHUAPlatform: `"Windows"`,
		WebGLVendor:     "Google Inc. (NVIDIA)",
		WebGLRenderer:   "ANGLE (NVIDIA, NVIDIA GeForce RTX 5060 Ti (0x00002D04) Direct3D11 vs_5_0 ps_5_0, D3D11)",
		Geo:             [8]int{2560, 1215, 2560, 1392, 2560, 1392, 2560, 1440},
	}
}

func TestMSTokenPlaintextGolden(t *testing.T) {
	got, err := BuildMSTokenPlaintext(MSTokenBuildOptions{
		AID:            6383,
		PageID:         6241,
		UUID:           "11111111-2222-4333-8444-555555555555",
		CollectTimeRaw: "123.4567890123",
	}, testFingerprint())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 7139 {
		t.Fatalf("plaintext length = %d, want 7139", len(got))
	}
	sum := sha256.Sum256([]byte(got))
	if gotHash := hex.EncodeToString(sum[:]); gotHash != "194a490e4e62e2fda6a0253c6fc42806e43cd7acae12bc654ca6ecdc8e42faad" {
		t.Fatalf("plaintext sha256 = %s", gotHash)
	}
}

func TestMSTokenReportGolden(t *testing.T) {
	nonce := 77
	ts := int64(1720000000000)
	got, err := BuildMSTokenReport(MSTokenBuildOptions{
		AID:             6383,
		PageID:          6241,
		UUID:            "11111111-2222-4333-8444-555555555555",
		CollectTimeRaw:  "123.4567890123",
		Nonce:           &nonce,
		TimestampMillis: &ts,
	}, testFingerprint())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 9619 {
		t.Fatalf("report length = %d, want 9619", len(got))
	}
	sum := sha256.Sum256([]byte(got))
	if gotHash := hex.EncodeToString(sum[:]); gotHash != "29d7b3ce75ea89ecc21a2d48e6a3592feca2f7f55194a14e299bc67c5bff75ae" {
		t.Fatalf("report sha256 = %s", gotHash)
	}
}

func TestExtractMSTokenFromSetCookie(t *testing.T) {
	if got := extractMSTokenFromSetCookie("msToken=abc123; Path=/; Domain=.bytedance.com"); got != "abc123" {
		t.Fatalf("token = %q", got)
	}
}

func TestUUID4Format(t *testing.T) {
	u := uuid4()
	if len(u) != 36 || u[8] != '-' || u[13] != '-' || u[18] != '-' || u[23] != '-' {
		t.Fatalf("bad uuid: %q", u)
	}
	if u[14] != '4' {
		t.Fatalf("uuid version = %q", u[14])
	}
	if !strings.ContainsRune("89ab", rune(u[19])) {
		t.Fatalf("uuid variant = %q", u[19])
	}
}
