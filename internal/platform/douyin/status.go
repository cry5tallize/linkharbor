package douyin

import (
	"errors"
	"fmt"
)

var ErrMetadataLimit = errors.New("douyin: response exceeds 16 MiB")

// StatusError reports transport rejection without exposing signed request URLs.
type StatusError struct{ StatusCode int }

func (e *StatusError) Error() string { return fmt.Sprintf("douyin: HTTP %d", e.StatusCode) }
