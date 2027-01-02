//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  账号登录和令牌续期
//
//  Date: 2026-12-23
//  Author: mixlinker

package identity

import (
	"errors"
	"fmt"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// AuthService 负责账号登录和令牌签发。
type AuthService struct {
	// repo 查询登录账号。
	repo repository.UserRepository
	// cfg 提供令牌签名配置和有效期。
	cfg *config.Config
}

// NewAuthService 注入登录仓储和签名配置。
func NewAuthService(repo repository.UserRepository, cfg *config.Config) *AuthService {
	return &AuthService{
		repo: repo,
		cfg:  cfg,
	}
}

// TokenPair 包含登录或续期后返回的令牌信息。
type TokenPair struct {
	// 登录成功后用于请求上下文，不对客户端返回。
	UserID   uint64 `json:"-"`
	Username string `json:"-"`
	// AccessToken 是请求使用的访问令牌。
	AccessToken string `json:"access_token"`
	// RefreshToken 在登录成功时签发，供续期使用。
	RefreshToken string `json:"refresh_token"`
	// ExpiresIn 是访问令牌在签发时的有效秒数。
	ExpiresIn int64 `json:"expires_in"`
}

// Login 校验账号密码并签发访问和刷新令牌。
func (s *AuthService) Login(username, password string) (*TokenPair, error) {
	if username == "" || password == "" {
		return nil, errors.New("username and password are required")
	}

	user, err := s.repo.FindByUsername(username)
	if err != nil {
		return nil, fmt.Errorf("invalid username or password: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errors.New("invalid username or password")
	}

	if user.Status != 1 {
		return nil, errors.New("account is disabled")
	}

	accessToken, err := s.generateToken(user.ID, user.Username, user.Role, s.cfg.JWTAccessExpiry)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	refreshToken, err := s.generateToken(user.ID, user.Username, user.Role, s.cfg.JWTRefreshExpiry)
	if err != nil {
		return nil, fmt.Errorf("failed to generate refresh token: %w", err)
	}

	return &TokenPair{
		UserID:       user.ID,
		Username:     user.Username,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(s.cfg.JWTAccessExpiry.Seconds()),
	}, nil
}

// RefreshToken 校验刷新令牌并签发新的访问令牌。
func (s *AuthService) RefreshToken(refreshToken string) (*TokenPair, error) {
	if refreshToken == "" {
		return nil, errors.New("refresh token is required")
	}

	claims := &model.JWTClaims{}
	token, err := jwt.ParseWithClaims(refreshToken, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.cfg.JWTSecret), nil
	})
	if err != nil || !token.Valid {
		return nil, errors.New("invalid or expired refresh token")
	}

	newAccessToken, err := s.generateToken(claims.UserID, claims.Username, claims.Role, s.cfg.JWTAccessExpiry)
	if err != nil {
		return nil, fmt.Errorf("failed to generate access token: %w", err)
	}

	return &TokenPair{
		AccessToken: newAccessToken,
		ExpiresIn:   int64(s.cfg.JWTAccessExpiry.Seconds()),
	}, nil
}

// generateToken 按账号身份及指定有效期签发令牌。
func (s *AuthService) generateToken(userID uint64, username, role string, expiry time.Duration) (string, error) {
	now := time.Now()
	claims := &model.JWTClaims{
		UserID:   userID,
		Username: username,
		Role:     role,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(expiry)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.cfg.JWTSecret))
}
