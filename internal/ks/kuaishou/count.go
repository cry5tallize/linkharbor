package kuaishou

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Count is a view, like or comment counter.
//
// The platform is inconsistent: REST endpoints return numbers while GraphQL
// returns human-readable strings such as "74万" or "1.2亿", and both shapes
// appear in fields with the same name. Decoding is centralised here so call
// sites never guess: an unparseable value becomes zero instead of failing the
// whole document.
type Count int64

// countUnits are matched longest-suffix-first; "亿" and "万" are the platform's
// own abbreviations, the latin ones show up in some GraphQL responses.
var countUnits = []struct {
	suffix string
	scale  float64
}{
	{"亿", 1e8},
	{"万", 1e4},
	{"w", 1e4},
	{"W", 1e4},
	{"k", 1e3},
	{"K", 1e3},
}

// UnmarshalJSON accepts a JSON number, a numeric string, null, or an
// abbreviated string such as "74万".
func (c *Count) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || string(data) == "null" {
		*c = 0
		return nil
	}
	if data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			*c = 0
			return nil
		}
		*c = Count(parseAbbreviatedCount(text))
		return nil
	}
	var number float64
	if err := json.Unmarshal(data, &number); err != nil {
		// Objects and arrays carry no count; treat them as unknown rather than
		// discarding the parent document.
		*c = 0
		return nil
	}
	*c = Count(math.Round(number))
	return nil
}

func parseAbbreviatedCount(text string) int64 {
	trimmed := strings.TrimSpace(strings.ReplaceAll(text, ",", ""))
	if trimmed == "" {
		return 0
	}
	for _, unit := range countUnits {
		if !strings.HasSuffix(trimmed, unit.suffix) {
			continue
		}
		head := strings.TrimSpace(strings.TrimSuffix(trimmed, unit.suffix))
		value, err := strconv.ParseFloat(head, 64)
		if err != nil {
			return 0
		}
		return int64(math.Round(value * unit.scale))
	}
	value, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return 0
	}
	return int64(math.Round(value))
}
