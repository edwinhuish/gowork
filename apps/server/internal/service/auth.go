package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/scrypt"

	"example.com/app/internal/dto"
	"example.com/app/internal/infra/cache"
	"example.com/app/internal/pkg/errs"
	"example.com/app/internal/repository"
	"example.com/app/internal/server/ctxs"
)

// 会话与登录失败的缓存键。
const (
	sessionKeyPrefix = "session:"
	loginFailPrefix  = "login_fail:"
)

// 登录失败计数与锁定窗口。
const (
	loginFailWindow        = 15 * time.Minute
	loginFailResetAttempts = 2
)

// scrypt 参数。
const (
	scryptN      = 1 << 14
	scryptR      = 8
	scryptP      = 1
	scryptKeyLen = 32
	scryptPrefix = "scrypt$"
)

// JWT 签发参数，与 GoodJob 的 auth.ts 一致。
const (
	TokenIssuer   = "goodjob-crm"
	TokenAudience = "goodjob-crm-web"
)

// errInvalidCredentials 是登录失败（账号不存在 / 密码错误 / 账号停用）的统一错误。
//
// 不区分「无此账号」和「密码错」：两者都回同一句文案与同一个机器码，避免成为账号探测接口。
var errInvalidCredentials = errs.New(401, "邮箱或密码错误").WithCode(errs.CodeInvalidCredentials)

// errTeamExpired 是账号过有效期的错误；前端按 code=TEAM_EXPIRED 给出续期提示。
var errTeamExpired = errs.New(401, "账号已过有效期，请联系管理员续期").WithCode(errs.CodeTeamExpired)

// AuthConfig 是鉴权配置。
type AuthConfig struct {
	Secret string
	Expire time.Duration
	// MaxLoginFail 是连续登录失败多少次后锁定（0 表示取默认 2）。
	MaxLoginFail int
}

// AuthService 是登录、登出与会话校验的入口。
type AuthService interface {
	Login(ctx context.Context, req dto.LoginRequest) (*dto.LoginResponse, error)
	Logout(ctx context.Context, tokenID string) error
	Verify(ctx context.Context, token string) (*ctxs.Principal, error)
	HashPassword(plain string) (string, error)
}

// AuthOption 是构造 AuthService 的可选项。
type AuthOption func(*authService)

// WithAuthLogger 注入日志器（会话缓存异常等场景需要记日志）。
func WithAuthLogger(log *slog.Logger) AuthOption {
	return func(s *authService) { s.log = log }
}

// WithIam 注入 IAM 快照服务。给定时每次 Verify 都会刷新权限快照。
func WithIam(iam IamService) AuthOption {
	return func(s *authService) { s.iam = iam }
}

type authService struct {
	users    repository.UserRepository
	sessions cache.Cache
	iam      IamService
	cfg      AuthConfig
	log      *slog.Logger
	// dummyHash 用于「账号不存在」时仍跑一次密码校验，抹平响应时间差。
	dummyHash string
}

// NewAuthService 构造鉴权服务。
func NewAuthService(users repository.UserRepository, sessions cache.Cache, cfg AuthConfig, opts ...AuthOption) AuthService {
	if cfg.MaxLoginFail <= 0 {
		cfg.MaxLoginFail = loginFailResetAttempts
	}
	s := &authService{
		users:    users,
		sessions: sessions,
		cfg:      cfg,
		log:      slog.Default(),
	}
	for _, opt := range opts {
		opt(s)
	}
	// 启动时算一个 dummy hash，避免每次登录都为不存在的账号现算。
	h, err := s.HashPassword("dummy-password-for-timing")
	if err != nil {
		h = ""
	}
	s.dummyHash = h
	return s
}

// tokenClaims 是 JWT 载荷。字段名与 GoodJob 对齐：sub=用户 ID、ver=授权版本、jti=会话 ID。
type tokenClaims struct {
	AuthVersion int `json:"ver"`
	jwt.RegisteredClaims
}

// Login 校验凭据并签发会话。
func (s *authService) Login(ctx context.Context, req dto.LoginRequest) (*dto.LoginResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if locked, err := s.isLocked(ctx, email); err != nil {
		// 缓存不可用不该让人无法登录：记日志并按未锁定处理。
		s.log.Warn("查询登录锁定状态失败，按未锁定处理", "email", email, "err", err)
	} else if locked {
		return nil, errs.New(429, "登录尝试过于频繁，请稍后再试")
	}

	user, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			// 账号不存在也跑一次 scrypt，避免靠响应时间探测账号是否存在。
			_, _ = s.verifyPassword(req.Password, s.dummyHash)
			s.recordFail(ctx, email)
			return nil, errInvalidCredentials
		}
		return nil, err
	}

	if !s.verifyPasswordOK(req.Password, user.PasswordHash) {
		s.recordFail(ctx, email)
		return nil, errInvalidCredentials
	}

	if !user.IsActive() {
		// 停用与密码错回同一个错误：既不暴露「这个账号存在但被停用」，
		// 也不给出「换个密码就能进」的错觉。
		return nil, errInvalidCredentials
	}
	if user.IsExpired(time.Now()) {
		return nil, errTeamExpired
	}

	tokenID, err := newTokenID()
	if err != nil {
		return nil, fmt.Errorf("生成会话标识: %w", err)
	}

	now := time.Now()
	expiresAt := now.Add(s.cfg.Expire)
	claims := tokenClaims{
		AuthVersion: user.AuthVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    TokenIssuer,
			Audience:  jwt.ClaimStrings{TokenAudience},
			Subject:   user.ID,
			ID:        tokenID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(s.cfg.Secret))
	if err != nil {
		return nil, fmt.Errorf("签发令牌: %w", err)
	}

	// 会话缓存保留「这次令牌对应的用户」，登出时按 jti 失效。
	if err := s.sessions.Set(ctx, sessionKeyPrefix+tokenID, user.ID, s.cfg.Expire); err != nil {
		return nil, fmt.Errorf("保存会话: %w", err)
	}
	s.resetFail(ctx, email)

	csrf, err := newCSRFToken()
	if err != nil {
		return nil, fmt.Errorf("生成 CSRF 令牌: %w", err)
	}

	resp := &dto.LoginResponse{
		Token:     token,
		CSRFToken: csrf,
		User:      toUserResponse(user),
	}
	// 登录时也把 IAM 三字段带进 user：前端登录后可能直接用返回值渲染。
	s.attachIam(ctx, resp.User)
	return resp, nil
}

// Logout 按会话 ID 使其失效。
func (s *authService) Logout(ctx context.Context, tokenID string) error {
	if tokenID == "" {
		return nil
	}
	return s.sessions.Del(ctx, sessionKeyPrefix+tokenID)
}

// Verify 校验令牌并返回身份。它同时负责把 IAM 快照填进 Principal.User。
func (s *authService) Verify(ctx context.Context, token string) (*ctxs.Principal, error) {
	claims := &tokenClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		return []byte(s.cfg.Secret), nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(TokenIssuer),
		jwt.WithAudience(TokenAudience),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		// 令牌过期单独一句文案：用户看到「账号已过有效期」才会去联系管理员续期。
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, errTeamExpired
		}
		return nil, errs.ErrUnauthorized
	}
	if !parsed.Valid {
		return nil, errs.ErrUnauthorized
	}
	if claims.ID == "" || claims.Subject == "" {
		return nil, errs.ErrUnauthorized
	}

	// 会话缓存必须命中：登出后即使令牌还没过期也不再有会话。
	uid, err := s.sessions.Get(ctx, sessionKeyPrefix+claims.ID)
	if err != nil || uid == "" || uid != claims.Subject {
		return nil, errs.ErrUnauthorized
	}

	user, err := s.users.FindByID(ctx, claims.Subject)
	if err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			return nil, errs.ErrUnauthorized
		}
		return nil, err
	}
	if !user.IsActive() {
		return nil, errs.ErrUnauthorized
	}
	if user.AuthVersion != claims.AuthVersion {
		return nil, errs.ErrUnauthorized
	}
	if user.IsExpired(time.Now()) {
		return nil, errTeamExpired
	}

	principal := &ctxs.Principal{
		UserID:    user.ID,
		Name:      user.Name,
		Email:     user.Email,
		Role:      user.Role,
		Status:    user.Status,
		TokenID:   claims.ID,
		ExpiresAt: claims.ExpiresAt.Time,
		User:      toUserResponse(user),
	}
	s.attachIam(ctx, principal.User)
	return principal, nil
}

// attachIam 在 UserResponse 上填 IAM 三字段。拉快照失败只降级（字段留空 + 记日志），
// 不阻断登录 —— 前端 loadIamCapabilities 本身也有失败兜底。
func (s *authService) attachIam(ctx context.Context, u *dto.UserResponse) {
	if s.iam == nil || u == nil {
		return
	}
	snap, err := s.iam.Snapshot(ctx, u.ID, u.Role)
	if err != nil {
		s.log.Warn("加载 IAM 能力快照失败，用户权限字段留空", "userId", u.ID, "err", err)
		return
	}
	u.IamRoleNames = snap.RoleNames
	u.IamSource = snap.Source
	u.IamPermissions = snap.Permissions
}

// HashPassword 生成 scrypt 密码哈希，带前缀便于将来换算法。
func (s *authService) HashPassword(plain string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("生成盐: %w", err)
	}
	key, err := scrypt.Key([]byte(plain), salt, scryptN, scryptR, scryptP, scryptKeyLen)
	if err != nil {
		return "", fmt.Errorf("scrypt: %w", err)
	}
	return scryptPrefix + hex.EncodeToString(salt) + "$" + hex.EncodeToString(key), nil
}

// verifyPasswordOK 比对明文与存储的哈希；兼容旧的 sha256 哈希。
func (s *authService) verifyPasswordOK(plain, stored string) bool {
	if stored == "" {
		return false
	}
	if strings.HasPrefix(stored, scryptPrefix) {
		ok, err := s.verifyPassword(plain, stored)
		return err == nil && ok
	}
	// 兼容历史 sha256（无前缀）。
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:]) == stored
}

// verifyPassword 比对 scrypt 哈希。
func (s *authService) verifyPassword(plain, stored string) (bool, error) {
	if !strings.HasPrefix(stored, scryptPrefix) {
		return false, errors.New("哈希格式不匹配")
	}
	parts := strings.SplitN(strings.TrimPrefix(stored, scryptPrefix), "$", 2)
	if len(parts) != 2 {
		return false, errors.New("哈希格式不匹配")
	}
	salt, err := hex.DecodeString(parts[0])
	if err != nil {
		return false, err
	}
	want, err := hex.DecodeString(parts[1])
	if err != nil {
		return false, err
	}
	got, err := scrypt.Key([]byte(plain), salt, scryptN, scryptR, scryptP, len(want))
	if err != nil {
		return false, err
	}
	if len(got) != len(want) {
		return false, nil
	}
	// 常数时间比较。
	var diff byte
	for i := range got {
		diff |= got[i] ^ want[i]
	}
	return diff == 0, nil
}

// isLocked 报告该邮箱是否因连续失败被锁定。
func (s *authService) isLocked(ctx context.Context, email string) (bool, error) {
	v, err := s.sessions.Get(ctx, loginFailPrefix+email)
	if err != nil || v == "" {
		return false, err
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return false, nil
	}
	return n >= s.cfg.MaxLoginFail, nil
}

func (s *authService) recordFail(ctx context.Context, email string) {
	n, _ := s.sessions.Get(ctx, loginFailPrefix+email)
	count := 0
	if n != "" {
		count, _ = strconv.Atoi(n)
	}
	count++
	_ = s.sessions.Set(ctx, loginFailPrefix+email, strconv.Itoa(count), loginFailWindow)
}

// resetFail 清理失败计数。登录成功后这一步失败不推翻登录（令牌已签出），
// 先重试一次，仍失败再记一条 warn：那条日志意味着该账号可能在窗口期内被误锁。
func (s *authService) resetFail(ctx context.Context, email string) {
	key := loginFailPrefix + email
	if err := s.sessions.Del(ctx, key); err == nil {
		return
	}
	if err := s.sessions.Del(ctx, key); err != nil {
		s.log.Warn("清理登录失败计数失败，账号可能在窗口期内被误锁", "email", email, "err", err)
	}
}

// newTokenID 生成 32 字节随机十六进制串作为会话 ID（jti）。
func newTokenID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// newCSRFToken 生成 base64url 的 32 字节随机串作为 CSRF 令牌，与 GoodJob createCsrfToken 一致。
func newCSRFToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
