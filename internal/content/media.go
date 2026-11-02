package content

import "strings"

// CandidateURLs lists all nonempty addresses, primary first, without rewriting
// URLs. Source records retain their original values in memory.
func (s VideoStream) CandidateURLs() []string {
	out := make([]string, 0, len(s.BackupURLs)+2)
	seen := make(map[string]struct{}, len(s.BackupURLs)+2)
	add := func(value string) {
		if value == "" {
			return
		}
		if _, exists := seen[value]; !exists {
			seen[value] = struct{}{}
			out = append(out, value)
		}
	}
	add(s.MasterURL)
	add(s.URL)
	for _, value := range s.BackupURLs {
		add(value)
	}
	return out
}

// FilterVideoStreams accepts a raw group, raw codec, or normalized codec name.
// It preserves the already sorted order and never alters the input.
func FilterVideoStreams(streams []VideoStream, codec string) []VideoStream {
	out := []VideoStream{}
	for _, stream := range streams {
		if strings.EqualFold(codec, stream.CodecGroup) || strings.EqualFold(codec, stream.VideoCodec) || strings.EqualFold(codec, stream.Codec) {
			out = append(out, stream)
		}
	}
	return out
}

func (v NoteVideoInfo) StreamsForCodec(codec string) []VideoStream {
	return FilterVideoStreams(v.Streams, codec)
}

func (i NoteImageInfo) MotionStreamsForCodec(codec string) []VideoStream {
	return FilterVideoStreams(i.MotionStreams, codec)
}

func (i NoteImageInfo) VariantsForScene(scene string) []ImageVariant {
	out := []ImageVariant{}
	for _, variant := range i.Variants {
		matches := sameImageScene(scene, variant.Scene)
		for _, source := range variant.Sources {
			if matches {
				break
			}
			matches = sameImageScene(scene, source.Scene)
		}
		if matches {
			out = append(out, variant)
		}
	}
	return out
}

func sameImageScene(a, b string) bool {
	return strings.EqualFold(a, b) || (isWebDftScene(a) && isWebDftScene(b))
}

func isWebDftScene(scene string) bool {
	return strings.EqualFold(scene, "WB_DFT") || strings.EqualFold(scene, "WEB_DFT") || strings.EqualFold(scene, "WebDft") || strings.EqualFold(scene, "WBDft")
}
