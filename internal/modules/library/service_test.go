package library

import (
	"context"
	"errors"
	"testing"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

type recordingRepository struct {
	works   Input
	authors AuthorInput
	author  string
	page    Page
	people  AuthorPage
	one     Author
	err     error
}

func (r *recordingRepository) LibraryWorks(_ context.Context, input Input) (Page, error) {
	r.works = input
	return r.page, r.err
}
func (r *recordingRepository) LibraryAuthors(_ context.Context, input AuthorInput) (AuthorPage, error) {
	r.authors = input
	return r.people, r.err
}
func (r *recordingRepository) LibraryAuthor(_ context.Context, id string) (Author, error) {
	r.author = id
	return r.one, r.err
}

func TestServiceNormalisesAndValidatesQueries(t *testing.T) {
	repository := &recordingRepository{}
	service := NewService(repository)
	if _, err := service.Works(context.Background(), Input{Search: "  海边  ", AuthorID: " author "}); err != nil {
		t.Fatal(err)
	}
	if repository.works.Limit != defaultWorkLimit || repository.works.Search != "海边" || repository.works.AuthorID != "author" {
		t.Fatalf("normalisation: %+v", repository.works)
	}
	if _, err := service.Works(context.Background(), Input{Media: FilterMotions, Sort: SortLargest, Platform: site.Kuaishou, After: Cursor{Rank: 4, Sequence: 2, ID: "note"}, Limit: 20}); err != nil {
		t.Fatal(err)
	}
	if repository.works.Media != FilterMotions || repository.works.Sort != SortLargest || repository.works.Platform != site.Kuaishou || repository.works.Limit != 20 {
		t.Fatalf("valid input changed: %+v", repository.works)
	}

	invalid := []Input{
		{Limit: -1},
		{Limit: maxWorkLimit + 1},
		{Media: 9},
		{Sort: 9},
		{Platform: site.Platform(9)},
		{After: Cursor{ID: "note", Sequence: -1}},
		{After: Cursor{ID: string(make([]byte, 129))}},
		{AuthorID: string(make([]byte, 129))},
	}
	for index, input := range invalid {
		if _, err := service.Works(context.Background(), input); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid case %d: %v", index, err)
		}
	}

	if _, err := service.Authors(context.Background(), AuthorInput{}); err != nil {
		t.Fatal(err)
	}
	if repository.authors.Limit != defaultAuthorLimit {
		t.Fatalf("author default limit: %d", repository.authors.Limit)
	}
	if _, err := service.Authors(context.Background(), AuthorInput{Sort: AuthorWorks, Platform: site.XHS, Limit: 10, Search: " 作者 "}); err != nil {
		t.Fatal(err)
	}
	if repository.authors.Search != "作者" || repository.authors.Sort != AuthorWorks || repository.authors.Limit != 10 {
		t.Fatalf("author input: %+v", repository.authors)
	}
	if _, err := service.Authors(context.Background(), AuthorInput{Sort: 9}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("author sort: %v", err)
	}
	if _, err := service.Author(context.Background(), " author "); err != nil {
		t.Fatal(err)
	}
	if repository.author != "author" {
		t.Fatalf("author id: %q", repository.author)
	}
	if _, err := service.Author(context.Background(), " "); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty author: %v", err)
	}
}

func TestServicePropagatesRepositoryErrors(t *testing.T) {
	sentinel := errors.New("boom")
	service := NewService(&recordingRepository{err: sentinel})
	if _, err := service.Works(context.Background(), Input{}); !errors.Is(err, sentinel) {
		t.Fatalf("works: %v", err)
	}
	if _, err := service.Authors(context.Background(), AuthorInput{}); !errors.Is(err, sentinel) {
		t.Fatalf("authors: %v", err)
	}
	if _, err := service.Author(context.Background(), "id"); !errors.Is(err, sentinel) {
		t.Fatalf("author: %v", err)
	}
}
