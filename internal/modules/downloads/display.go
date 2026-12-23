package downloads

import "context"

type ItemSummary struct {
	ID             string             `json:"id"`
	Kind           MediaKind          `json:"kind"`
	AssetKey       string             `json:"asset_key"`
	State          ItemState          `json:"state"`
	RelativePath   string             `json:"relative_path"`
	ExpectedBytes  *int64             `json:"expected_bytes"`
	Representation ItemRepresentation `json:"representation"`
	Result         ItemResult         `json:"result"`
	Failure        *ItemFailure       `json:"failure"`
}

type ItemRepresentation struct {
	Width      *int64 `json:"width,omitempty"`
	Height     *int64 `json:"height,omitempty"`
	Format     string `json:"format,omitempty"`
	CodecGroup string `json:"codec_group,omitempty"`
}

type ItemResult struct {
	RelativePath string     `json:"relative_path"`
	Bytes        int64      `json:"bytes"`
	SkipReason   SkipReason `json:"skip_reason"`
}

type ItemFailure struct {
	Message string `json:"message"`
}

func (s *Service) ItemSummaries(ctx context.Context, id string) ([]ItemSummary, error) {
	return s.repository.DownloadItemSummaries(ctx, id)
}

type CandidateSummary struct {
	ID             string         `json:"id"`
	Kind           MediaKind      `json:"kind"`
	Representation Representation `json:"representation"`
	ExpectedBytes  *int64         `json:"expected_bytes"`
	LivePhoto      bool           `json:"live_photo"`
	Scenes         []string       `json:"scenes"`
	PreviewURL     string         `json:"preview_url,omitempty"`
}

type CandidateOptions struct {
	NoteType    string             `json:"note_type"`
	SnapshotID  string             `json:"snapshot_id"`
	Candidates  []CandidateSummary `json:"candidates"`
	CodecGroups []string           `json:"codec_groups"`
	Scenes      []string           `json:"scenes"`
	Formats     []string           `json:"formats"`
}

func (s *Service) CandidateOptions(ctx context.Context, id string) (CandidateOptions, error) {
	catalog, err := s.GetCandidates(ctx, id)
	if err != nil {
		return CandidateOptions{}, err
	}
	return catalog.options(), nil
}

// Keep the canonical IDs and all selectable variants, but send only the
// first image URL per index used by the thumbnail grid.
func (catalog CandidateCatalog) options() CandidateOptions {
	out := CandidateOptions{
		NoteType: catalog.NoteType, SnapshotID: catalog.SnapshotID, CodecGroups: catalog.CodecGroups,
		Scenes: catalog.Scenes, Formats: catalog.Formats, Candidates: make([]CandidateSummary, len(catalog.Candidates)),
	}
	seen := make(map[int]bool)
	for i, c := range catalog.Candidates {
		out.Candidates[i] = CandidateSummary{
			ID: c.ID, Kind: c.Kind, Representation: c.Representation,
			ExpectedBytes: c.ExpectedBytes, LivePhoto: c.LivePhoto, Scenes: c.Scenes,
		}
		index := c.Representation.ImageIndex
		if c.Kind == MediaImage && index != nil && !seen[*index] && len(c.URLs) > 0 {
			out.Candidates[i].PreviewURL = c.URLs[0]
			seen[*index] = true
		}
	}
	return out
}
