package accounts

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

type Repository interface {
	ListAccounts(context.Context) ([]Account, error)
	GetAccount(context.Context, string) (Account, error)
	GetCredential(context.Context, string) (Credential, error)
	CreateAccount(context.Context, Credential) error
	UpdateAccount(context.Context, Update, int64) error
	ReplaceAccountCookie(context.Context, string, []byte, SecretProvider, int64, int64) error
	SetDefaultAccount(context.Context, string, int64) error
	DeleteAccount(context.Context, string, int64) error
	SaveAccountValidation(context.Context, string, int64, Validation) error
}

type Secrets interface {
	Provider() SecretProvider
	Protect([]byte, string) ([]byte, error)
	Unprotect([]byte, string) ([]byte, error)
}

// Probe validates a credential for one platform. A cookie is only meaningful to
// the site that issued it, so every entry point states which platform it means.
type Probe interface {
	CheckCookie(site.Platform, string) error
	CheckAccount(context.Context, string, site.Platform) (Identity, Status, int64, error)
}

type Service struct {
	repository Repository
	secrets    Secrets
	probes     map[site.Platform]Probe
	clock      func() time.Time
	invalidate func(string)
}

func NewService(repository Repository, secrets Secrets, probes map[site.Platform]Probe) *Service {
	return &Service{repository: repository, secrets: secrets, probes: probes, clock: time.Now}
}

func (s *Service) probeFor(platform site.Platform) (Probe, error) {
	if !platform.Valid() {
		return nil, errors.New("请选择账号所属平台")
	}
	probe := s.probes[platform]
	if probe == nil {
		return nil, errors.New("这个平台暂不支持账号校验")
	}
	return probe, nil
}

// SetInvalidator is wired once during application startup, before commands run.
func (s *Service) SetInvalidator(invalidate func(string)) { s.invalidate = invalidate }

func (s *Service) invalidateClient(id string) {
	if s.invalidate != nil {
		s.invalidate(id)
	}
}

func (s *Service) SessionAccount(ctx context.Context, id string) (Account, error) {
	return s.repository.GetAccount(ctx, id)
}

// ReadCookie is an internal adapter port, never a bridge command. Callers must
// not log or retain its returned plaintext outside the owned session client.
func (s *Service) ReadCookie(ctx context.Context, id string) (string, int64, error) {
	c, err := s.repository.GetCredential(ctx, id)
	if err != nil {
		return "", 0, err
	}
	if !c.Account.Enabled {
		return "", 0, ErrDisabled
	}
	if c.Provider != s.secrets.Provider() {
		return "", 0, errors.New("不支持此账号的凭据保护方式")
	}
	plain, err := s.secrets.Unprotect(c.Ciphertext, id)
	if err != nil {
		return "", 0, errors.New("无法解密 Cookie，请重新填写")
	}
	defer clear(plain)
	return string(plain), c.Account.CredentialVersion, nil
}

func normalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 128 {
		return "", errors.New("账号名称需为 1～128 个字符")
	}
	return name, nil
}

func (s *Service) normalizeCookie(platform site.Platform, cookie string) (string, error) {
	probe, err := s.probeFor(platform)
	if err != nil {
		return "", err
	}
	cookie = strings.TrimSpace(cookie)
	if len(cookie) >= 7 && strings.EqualFold(cookie[:7], "cookie:") {
		cookie = strings.TrimSpace(cookie[7:])
	}
	if cookie == "" || len(cookie) > 64*1024 {
		return "", errors.New("请填写有效的 Cookie")
	}
	if err := probe.CheckCookie(platform, cookie); err != nil {
		return "", err
	}
	return cookie, nil
}

func (s *Service) List(ctx context.Context) ([]Account, error) { return s.repository.ListAccounts(ctx) }

func (s *Service) Create(ctx context.Context, input Create) (Account, error) {
	name, err := normalizeName(input.Name)
	if err != nil {
		return Account{}, err
	}
	// The account form does not offer a platform switch yet, so an unspecified
	// platform means the app's original one. Every other caller states it
	// explicitly, and an unknown value is still rejected by probeFor.
	if input.Platform == site.Unknown {
		input.Platform = site.XHS
	}
	if _, err = s.probeFor(input.Platform); err != nil {
		return Account{}, err
	}
	cookie, err := s.normalizeCookie(input.Platform, input.Cookie)
	if err != nil {
		return Account{}, err
	}
	id := rand.Text()
	ciphertext, err := s.secrets.Protect([]byte(cookie), id)
	if err != nil {
		return Account{}, errors.New("无法加密 Cookie，本次未保存")
	}
	now := s.clock().UnixMilli()
	account := Account{ID: id, Name: name, Platform: input.Platform, Status: Unchecked, Enabled: true, HasCookie: true, CredentialVersion: 1, CreatedAtMS: now, UpdatedAtMS: now}
	if err = s.repository.CreateAccount(ctx, Credential{account, s.secrets.Provider(), ciphertext}); err != nil {
		return Account{}, err
	}
	return s.repository.GetAccount(ctx, id)
}

func (s *Service) Update(ctx context.Context, input Update) (Account, error) {
	name, err := normalizeName(input.Name)
	if err != nil {
		return Account{}, err
	}
	input.Name = name
	if err = s.repository.UpdateAccount(ctx, input, s.clock().UnixMilli()); err != nil {
		return Account{}, err
	}
	if !input.Enabled {
		s.invalidateClient(input.ID)
	}
	return s.repository.GetAccount(ctx, input.ID)
}

func (s *Service) ReplaceCookie(ctx context.Context, input ReplaceCookie) (Account, error) {
	existing, err := s.repository.GetAccount(ctx, input.ID)
	if err != nil {
		return Account{}, err
	}
	cookie, err := s.normalizeCookie(existing.Platform, input.Cookie)
	if err != nil {
		return Account{}, err
	}
	ciphertext, err := s.secrets.Protect([]byte(cookie), input.ID)
	if err != nil {
		return Account{}, errors.New("无法加密 Cookie，本次未保存")
	}
	if err = s.repository.ReplaceAccountCookie(ctx, input.ID, ciphertext, s.secrets.Provider(), input.ExpectedVersion, s.clock().UnixMilli()); err != nil {
		return Account{}, err
	}
	s.invalidateClient(input.ID)
	return s.repository.GetAccount(ctx, input.ID)
}

func (s *Service) SetDefault(ctx context.Context, id string) (Account, error) {
	if err := s.repository.SetDefaultAccount(ctx, id, s.clock().UnixMilli()); err != nil {
		return Account{}, err
	}
	return s.repository.GetAccount(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	if err := s.repository.DeleteAccount(ctx, id, s.clock().UnixMilli()); err != nil {
		return err
	}
	s.invalidateClient(id)
	return nil
}

// Validate is an explicit user command. Creating/listing an account never sends a request.
func (s *Service) Validate(ctx context.Context, id string) (Account, error) {
	account, err := s.repository.GetAccount(ctx, id)
	if err != nil {
		return Account{}, err
	}
	probe, err := s.probeFor(account.Platform)
	if err != nil {
		return Account{}, err
	}
	probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	identity, status, version, probeErr := probe.CheckAccount(probeCtx, id, account.Platform)
	if version == 0 {
		return Account{}, probeErr
	}
	if ctx.Err() != nil {
		return Account{}, ctx.Err()
	}
	validation := Validation{Status: status, Identity: identity, CheckedAtMS: s.clock().UnixMilli()}
	if probeErr != nil {
		validation.Error = probeErr.Error()
	}
	if err := s.repository.SaveAccountValidation(ctx, id, version, validation); err != nil {
		return Account{}, err
	}
	return s.repository.GetAccount(ctx, id)
}
