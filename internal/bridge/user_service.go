package bridge

import (
	"context"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/parsing"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/userspace"
)

type UserBackend interface {
	ParsingBackend
	WithUsers(context.Context, func(context.Context, *userspace.Service) error) error
}
type UserService struct{ backend UserBackend }

func NewUserService(backend UserBackend) *UserService { return &UserService{backend: backend} }
func (s *UserService) Profile(ctx context.Context, input userspace.ProfileInput) (result userspace.Profile, err error) {
	err = s.backend.WithUsers(ctx, func(ctx context.Context, u *userspace.Service) error { result, err = u.Profile(ctx, input); return err })
	return
}
func (s *UserService) Start(ctx context.Context, input userspace.Input) (result userspace.Page, err error) {
	err = s.backend.WithUsers(ctx, func(ctx context.Context, u *userspace.Service) error { result, err = u.Start(ctx, input); return err })
	return
}
func (s *UserService) Next(ctx context.Context, input userspace.PageInput) (result userspace.Page, err error) {
	err = s.backend.WithUsers(ctx, func(ctx context.Context, u *userspace.Service) error { result, err = u.Next(ctx, input); return err })
	return
}
func (s *UserService) Prepare(ctx context.Context, input userspace.Selection) (result parsing.Job, err error) {
	err = s.backend.WithUsers(ctx, func(ctx context.Context, u *userspace.Service) error {
		platform, account, version, refs, e := u.Resolve(ctx, input)
		if e != nil {
			return e
		}
		return s.backend.WithParsing(ctx, func(ctx context.Context, p *parsing.Service) error {
			result, err = p.StartRefs(ctx, platform, account, version, input.RequestID, refs)
			return err
		})
	})
	return
}
