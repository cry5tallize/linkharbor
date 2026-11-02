package storage

import (
	"context"
	"testing"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/accounts"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/parsing"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

func TestParseAuthorKeepsItsSourcePlatform(t *testing.T) {
	for _, platform := range []site.Platform{site.XHS, site.Kuaishou} {
		t.Run(platform.String(), func(t *testing.T) {
			store := openTestStore(t)
			ctx := context.Background()
			at := time.Now().UnixMilli()
			account := accounts.Credential{Account: accounts.Account{ID: "account", Name: "Account", Platform: platform, CreatedAtMS: at, UpdatedAtMS: at}, Provider: accounts.SecretDPAPI, Ciphertext: []byte("protected")}
			if err := store.CreateAccount(ctx, account); err != nil {
				t.Fatal(err)
			}
			job := parsing.Job{ID: "job", Mode: parsing.ModeUsers, Config: parsing.Defaults(), CreatedAtMS: at, UpdatedAtMS: at}
			source := parsing.Source{ID: "source", Index: 1, Platform: platform, AccountID: "account", CredentialVersion: 1, State: parsing.SourcePending, Provider: accounts.SecretDPAPI, InputBlob: []byte("protected")}
			if err := store.CreateParseGroup(ctx, job, "request", "fingerprint", []parsing.Source{source}); err != nil {
				t.Fatal(err)
			}
			claimed, err := store.ClaimParseGroup(ctx)
			if err != nil {
				t.Fatal(err)
			}
			user := parsing.User{ID: "author", Nickname: "Author", Raw: []byte(`{}`), CredentialVersion: 1}
			if err := store.SaveParseUser(ctx, claimed, source, user); err != nil {
				t.Fatal(err)
			}
			var got site.Platform
			if err := store.reader.QueryRowContext(ctx, "SELECT platform FROM authors WHERE user_id=?", user.ID).Scan(&got); err != nil || got != platform {
				t.Fatalf("author platform = %v, want %v: %v", got, platform, err)
			}
		})
	}
}
