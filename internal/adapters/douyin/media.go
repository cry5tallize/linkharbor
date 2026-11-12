package douyin

import (
	"github.com/cry5tallize/linkharbor/internal/mediarequest"
	dysdk "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

func MediaPolicy() mediarequest.Policy {
	return mediarequest.Policy{DouyinUserAgent: dysdk.DefaultFingerprint().UA}
}
