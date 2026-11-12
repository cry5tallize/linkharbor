package main

import (
	"context"
	"fmt"
	"os"

	douyin "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./examples/basic <user-url-or-work-url>")
		os.Exit(2)
	}
	target := os.Args[1]

	client, err := douyin.New(douyin.Config{
		Cookie: os.Getenv("DY_COOKIES"),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "new client:", err)
		os.Exit(1)
	}
	defer client.Close()

	ctx := context.Background()

	uid, err := client.GetMyUID(ctx)
	if err == nil {
		secUID, secErr := client.GetMySecUID(ctx)
		if secErr != nil {
			fmt.Fprintf(os.Stderr, "sec_uid: %v\n", secErr)
		} else {
			fmt.Printf("my uid=%d sec_uid=%s\n", uid, secUID)
		}
	}

	if profile, err := client.GetUserInfo(ctx, target); err == nil {
		fmt.Printf("user: %s (sec_uid=%s, following=%d, followers=%d, awemes=%d)\n",
			profile.User.Nickname,
			profile.User.SecUID,
			profile.User.FollowingCount.Int64(),
			profile.User.FollowerCount.Int64(),
			profile.User.AwemeCount.Int64(),
		)

		works, err := client.GetUserAllWorks(ctx, target)
		if err != nil {
			fmt.Fprintln(os.Stderr, "works:", err)
			os.Exit(1)
		}
		fmt.Printf("works: %d\n", len(works))
		for i, work := range works {
			if i >= 5 {
				break
			}
			fmt.Printf("  - %s %s\n", work.AwemeID, work.Desc)
		}
		return
	}

	detail, err := client.GetWorkInfo(ctx, target)
	if err != nil {
		fmt.Fprintln(os.Stderr, "work detail:", err)
		os.Exit(1)
	}
	fmt.Printf("work: %s %s\n", detail.AwemeDetail.AwemeID, detail.AwemeDetail.Desc)
}
