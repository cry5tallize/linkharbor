package main

import (
	"errors"
	"io"
	"os"

	xhsadapter "github.com/cry5tallize/linkharbor/internal/adapters/xhs"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/testkit/douyinfixture"
)

func offlinePayloads(platform, file string) ([]notes.Payload, error) {
	if platform == "douyin" {
		return douyinfixture.Payloads()
	}
	if platform != "xhs" {
		return nil, errors.New("fixture platform must be xhs or douyin")
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	raw, readErr := io.ReadAll(io.LimitReader(f, (32<<20)+1))
	err = errors.Join(readErr, f.Close())
	if err != nil {
		return nil, err
	}
	if len(raw) > 32<<20 {
		return nil, errors.New("样本文件过大")
	}
	return xhsadapter.DecodeFixture(raw)
}
