package sign

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The fixture is generated once by testdata/genvectors.py from the reference
// implementation in utils/sign/falcon_pure.py, which was itself verified
// byte-for-byte against the browser engine. The Go tests below need only Go.

type vectorFixture struct {
	StartupRandom uint64       `json:"startup_random"`
	Count         uint32       `json:"count"`
	GuardCount    uint32       `json:"guard_count"`
	ScriptsLen    int          `json:"scripts_len"`
	SecsStack     string       `json:"secs_stack"`
	Vectors       []vectorCase `json:"vectors"`
}

type vectorCase struct {
	Name          string `json:"name"`
	SDKVersion    uint16 `json:"sdk_version"`
	OmitEmptyBody bool   `json:"omit_empty_body"`
	Path          string `json:"path"`
	Method        string `json:"method"`
	Query         any    `json:"query"`
	Body          any    `json:"body"`
	ContentType   string `json:"content_type"`
	ProjectInfo   any    `json:"project_info"`
	NowMS         uint64 `json:"now_ms"`
	Rand48        uint64 `json:"rand48"`
	Signature     string `json:"signature"`
}

func loadFixture(t *testing.T) vectorFixture {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "falcon_vectors.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fixture vectorFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	if len(fixture.Vectors) == 0 {
		t.Fatal("fixture contains no vectors")
	}
	return fixture
}

// decodeJS rebuilds a JS value from the fixture's order-preserving encoding.
// Objects arrive as {"__obj": [[key, value], ...]} so their key order survives
// JSON, which a Go map would discard.
func decodeJS(t *testing.T, value any) any {
	t.Helper()
	switch typed := value.(type) {
	case nil:
		return nil
	case map[string]any:
		raw, ok := typed["__obj"]
		if !ok || len(typed) != 1 {
			t.Fatalf("fixture object must be {\"__obj\": ...}, got %v", typed)
		}
		pairs, ok := raw.([]any)
		if !ok {
			t.Fatalf("fixture object payload must be an array, got %T", raw)
		}
		object := Object{}
		for _, pair := range pairs {
			parts, ok := pair.([]any)
			if !ok || len(parts) != 2 {
				t.Fatalf("fixture member must be [key, value], got %v", pair)
			}
			key, ok := parts[0].(string)
			if !ok {
				t.Fatalf("fixture member key must be a string, got %T", parts[0])
			}
			object = object.Set(key, decodeJS(t, parts[1]))
		}
		return object
	case []any:
		out := make([]any, len(typed))
		for i := range typed {
			out[i] = decodeJS(t, typed[i])
		}
		return out
	default:
		return typed
	}
}

func TestFalconMatchesGoldenVectors(t *testing.T) {
	fixture := loadFixture(t)
	for _, testCase := range fixture.Vectors {
		testCase := testCase
		t.Run(testCase.Name, func(t *testing.T) {
			signer := NewFalconSigner(
				WithSDKVersion(testCase.SDKVersion),
				WithStartupRandom(fixture.StartupRandom),
				WithCounters(fixture.Count, fixture.GuardCount),
				WithScriptsLen(fixture.ScriptsLen),
				WithSecsStack(fixture.SecsStack),
			)

			query, _ := decodeJS(t, testCase.Query).(Object)
			projectInfo, _ := decodeJS(t, testCase.ProjectInfo).(Object)

			input, err := BuildInput(Params{
				Path:          testCase.Path,
				Method:        testCase.Method,
				Query:         query,
				Body:          decodeJS(t, testCase.Body),
				ContentType:   testCase.ContentType,
				ProjectInfo:   projectInfo,
				OmitEmptyBody: testCase.OmitEmptyBody,
			})
			if err != nil {
				t.Fatalf("build input: %v", err)
			}

			got := signer.SignInputAt(input, testCase.NowMS, testCase.Rand48)
			if got != testCase.Signature {
				t.Fatalf("signature mismatch\n got: %s\nwant: %s", got, testCase.Signature)
			}
		})
	}
}

func TestSignerAdvancesCounters(t *testing.T) {
	fixture := loadFixture(t)
	signer := NewFalconSigner(
		WithSDKVersion(SDKVersionLive),
		WithStartupRandom(fixture.StartupRandom),
		WithCounters(fixture.Count, fixture.GuardCount),
		WithScriptsLen(fixture.ScriptsLen),
		WithSecsStack(fixture.SecsStack),
	)
	input, err := BuildInput(Params{
		Path:        "/live_api/liveroom/websocketinfo",
		Method:      "GET",
		Query:       Object{{Key: "liveStreamId", Value: "d_5RccxXoFE"}},
		ContentType: "application/json",
	})
	if err != nil {
		t.Fatalf("build input: %v", err)
	}

	first := signer.SignInputAt(input, fixture.Vectors[0].NowMS, fixture.Vectors[0].Rand48)
	second := signer.SignInputAt(input, fixture.Vectors[0].NowMS, fixture.Vectors[0].Rand48)
	if first == second {
		t.Fatal("two signatures with identical inputs must still differ, the counters feed the token")
	}
	if first[:5] != "HUDR_" {
		t.Fatalf("signature must start with HUDR_, got %q", first[:min(5, len(first))])
	}
	if !containsSeparator(first) {
		t.Fatalf("signature must contain the $HE_ separator, got %q", first)
	}
}

func containsSeparator(signature string) bool {
	for i := 0; i+4 <= len(signature); i++ {
		if signature[i:i+4] == "$HE_" {
			return true
		}
	}
	return false
}

func TestLiveSignatureMapping(t *testing.T) {
	cases := []struct {
		path   string
		needs  bool
		signed string
	}{
		{"/live_api/baseuser/userinfo/byid?principalId=x", true, "/rest/k/user/info"},
		{"/live_api/liveroom/websocketinfo", true, "/rest/k/live/websocket/info"},
		{"/live_api/playback/list", true, "/rest/k/playback/product/list"},
		{"/live_api/some/unknown/path", false, "/live_api/some/unknown/path"},
	}
	for _, testCase := range cases {
		if got := LiveNeedsSignature(testCase.path); got != testCase.needs {
			t.Errorf("LiveNeedsSignature(%q) = %v, want %v", testCase.path, got, testCase.needs)
		}
		if got := LiveSignPath(testCase.path); got != testCase.signed {
			t.Errorf("LiveSignPath(%q) = %q, want %q", testCase.path, got, testCase.signed)
		}
	}
}

func TestWWSignatureWhitelist(t *testing.T) {
	if !WWNeedsSignature("/rest/v/profile/get") {
		t.Error("profile/get is a signed endpoint")
	}
	if WWNeedsSignature("/rest/v/photo/comment/list") {
		t.Error("comment/list is cookie-only, signing it would change the wire shape")
	}
}

func TestBuildInputRejectsUnorderedBody(t *testing.T) {
	if _, err := BuildInput(Params{Path: "/x", Body: map[string]any{"a": 1}}); err == nil {
		t.Fatal("a Go map must be rejected: it cannot carry the key order the signature needs")
	}
}
