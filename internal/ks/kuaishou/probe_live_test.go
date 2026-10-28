package kuaishou

import (
	"context"
	"os"
	"testing"

	"github.com/joho/godotenv"
)

// TestLiveWorkProbe is a manual probe, skipped unless KS_PROBE is set.
//
// The live site exposes a single-photo endpoint whose response shape is not
// modelled yet. Running it against a real session is the only way to learn that
// shape, so it lives here instead of in the production path.
//
//	$env:KS_PROBE='1'; go test ./kuaishou -run TestLiveWorkProbe -v
func TestLiveWorkProbe(t *testing.T) {
	if os.Getenv("KS_PROBE") == "" {
		t.Skip("set KS_PROBE=1 to run the live work probe")
	}
	c := probeClient(t)
	photoID := os.Getenv("KS_PROBE_PHOTO")
	if photoID == "" {
		photoID = "3x5sis96ki85stk"
	}
	eid := os.Getenv("KS_PROBE_EID")

	body, err := c.LiveWorkRaw(context.Background(), photoID, eid)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	t.Logf("body (%d bytes):\n%s", len(body), body)
}

// TestLiveMeProbe inspects the shape of the "who am I" endpoint.
func TestLiveMeProbe(t *testing.T) {
	if os.Getenv("KS_PROBE") == "" {
		t.Skip("set KS_PROBE=1 to run the live user probe")
	}
	c := probeClient(t)

	body, err := c.liveMeRaw(context.Background())
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	t.Logf("body (%d bytes):\n%s", len(body), body)
}

// probeClient builds a client from the repository .env, for manual probes only.
func probeClient(t *testing.T) *Client {
	t.Helper()
	_ = godotenv.Load("../.env")
	cookie := os.Getenv("KUAISHOU_COOKIE")
	if cookie == "" {
		t.Skip("KUAISHOU_COOKIE is empty")
	}
	c, err := NewClient(Config{Cookie: cookie})
	if err != nil {
		t.Fatal(err)
	}
	return c
}
