package library

import (
	"context"
	"strings"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

const (
	defaultFileLimit   = 48
	maxFileLimit       = 120
	defaultAuthorLimit = 36
	maxAuthorLimit     = 120
)

// Service validates and normalises library queries. All reads happen in one
// storage snapshot; nothing here mutates the download records.
type Service struct{ repository Repository }

func NewService(repository Repository) *Service { return &Service{repository: repository} }

func (s *Service) Items(ctx context.Context, input Input) (Page, error) {
	if input.Limit == 0 {
		input.Limit = defaultFileLimit
	}
	if input.Limit < 1 || input.Limit > maxFileLimit {
		return Page{}, ErrInvalid
	}
	if input.Media < FilterAll || input.Media > FilterDocuments ||
		input.Sort < SortRecent || input.Sort > SortLargest ||
		!validPlatform(input.Platform) || input.After.Sequence < 0 {
		return Page{}, ErrInvalid
	}
	input.Search = strings.TrimSpace(input.Search)
	input.AuthorID = strings.TrimSpace(input.AuthorID)
	if len(input.Search) > 512 || len(input.AuthorID) > 128 || len(input.After.ID) > 128 {
		return Page{}, ErrInvalid
	}
	return s.repository.LibraryItems(ctx, input)
}

func (s *Service) Authors(ctx context.Context, input AuthorInput) (AuthorPage, error) {
	if input.Limit == 0 {
		input.Limit = defaultAuthorLimit
	}
	if input.Limit < 1 || input.Limit > maxAuthorLimit ||
		input.Sort < AuthorRecent || input.Sort > AuthorFiles ||
		!validPlatform(input.Platform) || input.After.Sequence < 0 {
		return AuthorPage{}, ErrInvalid
	}
	input.Search = strings.TrimSpace(input.Search)
	if len(input.Search) > 512 || len(input.After.ID) > 128 {
		return AuthorPage{}, ErrInvalid
	}
	return s.repository.LibraryAuthors(ctx, input)
}

func (s *Service) Author(ctx context.Context, id string) (Author, error) {
	id = strings.TrimSpace(id)
	if id == "" || len(id) > 128 {
		return Author{}, ErrInvalid
	}
	return s.repository.LibraryAuthor(ctx, id)
}

// Unknown is a valid filter: it means "all platforms".
func validPlatform(p site.Platform) bool {
	return p >= site.Unknown && p <= site.Kuaishou
}
