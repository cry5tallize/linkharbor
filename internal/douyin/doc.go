// Package douyin is a read-only Douyin (douyin.com) web API client.
//
// It implements the pieces that the public web endpoints require:
//
//   - a Chrome TLS/HTTP2 fingerprint via tls-client;
//   - a Chrome-ordered Cookie header;
//   - a_bogus request signatures (pure Go);
//   - x-secsdk-web-signature for aweme detail/post;
//   - webid and msToken acquisition/caching.
//
// Read APIs include user profiles, user posts, work details, general/user/live
// search, and the current account's uid/sec_uid.
//
// The SDK intentionally does not implement ticket-guard, dtrait, protobuf,
// WebSocket or write endpoints.  Those are only needed by the interactive and
// publishing surfaces of the Python project.
//
// Basic usage:
//
//	client, err := douyin.New(douyin.Config{Cookie: os.Getenv("DY_COOKIES")})
//	if err != nil {
//		return err
//	}
//	defer client.Close()
//
//	info, err := client.GetUserInfo(ctx, userURL)
package douyin
