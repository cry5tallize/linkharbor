package kuaishou_test

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/ks/kuaishou"
)

// Example_batchDownloadLinks is the shape a download layer builds on: enumerate
// works, then hand each work's MediaURLs to the caller's own downloader. This
// package only resolves addresses; it never fetches media.
//
// Enumerating an author's works needs a www session, so the cookie must carry
// kuaishou.server.webday7_st and _ph.
func Example_batchDownloadLinks() {
	client, err := kuaishou.NewClient(kuaishou.Config{
		Cookie:            os.Getenv("KUAISHOU_COOKIE"),
		RequestsPerSecond: 1,
		MaxRetries:        2,
	})
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	works, err := client.AllUserWorks(ctx, "3xgqbnzwbmekmqm", 50)
	if err != nil {
		log.Fatal(err)
	}
	for _, work := range works {
		for _, url := range work.MediaURLs() {
			log.Printf("%s %s %s", work.ID, work.Kind, url)
		}
	}
}

// ExampleClient_FetchWork resolves one work by whatever the user pasted: a work
// page, a live-site work page, a share message, or a bare photo id.
func ExampleClient_FetchWork() {
	client, err := kuaishou.NewClient(kuaishou.Config{
		Cookie: os.Getenv("KUAISHOU_COOKIE"),
	})
	if err != nil {
		log.Fatal(err)
	}

	ref, err := kuaishou.ParseWorkInput(
		"https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk")
	if err != nil {
		log.Fatal(err)
	}

	work, err := client.FetchWork(context.Background(), ref)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%s kind=%s urls=%d", work.ID, work.Kind, len(work.MediaURLs()))
}

// ExampleClient_WhoAmI checks which account the cookie belongs to, which is also
// the fastest way to notice that it expired.
func ExampleClient_WhoAmI() {
	client, err := kuaishou.NewClient(kuaishou.Config{
		Cookie: os.Getenv("KUAISHOU_COOKIE"),
	})
	if err != nil {
		log.Fatal(err)
	}

	me, err := client.WhoAmI(context.Background())
	if err != nil {
		// Both sites are reported, so a missing www ticket is distinguishable
		// from an expired session.
		log.Fatal(err)
	}
	log.Printf("account %s on %s", me.Name, me.Source)
}
