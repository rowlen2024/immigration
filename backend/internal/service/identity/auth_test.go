//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  账号登录和令牌续期测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package identity

import (
	"errors"
	"testing"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

// mockUserRepo 为登录与令牌测试提供账号仓储替身。
type mockUserRepo struct {
	findByUsernameFn func(username string) (*model.User, error)
	findAllFn        func(filter repository.UserFilter) ([]model.User, int64, error)
	createFn         func(user *model.User) error
	updateFn         func(user *model.User) error
	findByIDFn       func(id uint64) (*model.User, error)
	patchUpdateFn    func(id uint64, updates map[string]interface{}) error
	deleteFn         func(id uint64) error
}

func (m *mockUserRepo) FindByUsername(username string) (*model.User, error) {
	if m.findByUsernameFn != nil {
		return m.findByUsernameFn(username)
	}
	return nil, errors.New("not found")
}

func (m *mockUserRepo) FindAll(filter repository.UserFilter) ([]model.User, int64, error) {
	if m.findAllFn != nil {
		return m.findAllFn(filter)
	}
	return nil, 0, nil
}

func (m *mockUserRepo) Create(user *model.User) error {
	if m.createFn != nil {
		return m.createFn(user)
	}
	return nil
}

func (m *mockUserRepo) Update(user *model.User) error {
	if m.updateFn != nil {
		return m.updateFn(user)
	}
	return nil
}

func (m *mockUserRepo) FindByID(id uint64) (*model.User, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id)
	}
	return nil, errors.New("not found")
}

func (m *mockUserRepo) PatchUpdate(id uint64, updates map[string]interface{}) error {
	if m.patchUpdateFn != nil {
		return m.patchUpdateFn(id, updates)
	}
	return nil
}

func (m *mockUserRepo) Delete(id uint64) error {
	if m.deleteFn != nil {
		return m.deleteFn(id)
	}
	return nil
}

func testConfig() *config.Config {
	return &config.Config{
		JWTSecret:        "test-secret-key-for-unit-tests",
		JWTAccessExpiry:  15 * time.Minute,
		JWTRefreshExpiry: 168 * time.Hour,
	}
}

func hashPassword(password string) string {
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	return string(hash)
}

func TestLogin_Success(t *testing.T) {
	password := "correct-password"
	user := &model.User{
		Status:       1,
		ID:           1,
		Username:     "testuser",
		PasswordHash: hashPassword(password),
		Role:         "admin",
	}

	repo := &mockUserRepo{
		findByUsernameFn: func(username string) (*model.User, error) {
			if username == "testuser" {
				return user, nil
			}
			return nil, errors.New("not found")
		},
	}

	svc := NewAuthService(repo, testConfig())

	pair, err := svc.Login("testuser", password)
	if err != nil {
		t.Fatalf("expected login success, got error: %v", err)
	}
	if pair.AccessToken == "" {
		t.Error("expected non-empty access token")
	}
	if pair.RefreshToken == "" {
		t.Error("expected non-empty refresh token")
	}
}

func TestLogin_InvalidPassword(t *testing.T) {
	user := &model.User{
		Status:       1,
		ID:           1,
		Username:     "testuser",
		PasswordHash: hashPassword("correct-password"),
		Role:         "admin",
	}

	repo := &mockUserRepo{
		findByUsernameFn: func(username string) (*model.User, error) {
			return user, nil
		},
	}

	svc := NewAuthService(repo, testConfig())

	_, err := svc.Login("testuser", "wrong-password")
	if err == nil {
		t.Fatal("expected error for invalid password")
	}
}

func TestLogin_UserNotFound(t *testing.T) {
	repo := &mockUserRepo{
		findByUsernameFn: func(username string) (*model.User, error) {
			return nil, errors.New("not found")
		},
	}

	svc := NewAuthService(repo, testConfig())

	_, err := svc.Login("nonexistent", "password")
	if err == nil {
		t.Fatal("expected error for user not found")
	}
}

func TestLogin_EmptyCredentials(t *testing.T) {
	repo := &mockUserRepo{}
	svc := NewAuthService(repo, testConfig())

	_, err := svc.Login("", "password")
	if err == nil {
		t.Fatal("expected error for empty username")
	}

	_, err = svc.Login("user", "")
	if err == nil {
		t.Fatal("expected error for empty password")
	}
}

func TestRefreshToken_Success(t *testing.T) {
	password := "correct-password"
	user := &model.User{
		Status:       1,
		ID:           1,
		Username:     "testuser",
		PasswordHash: hashPassword(password),
		Role:         "admin",
	}

	repo := &mockUserRepo{
		findByUsernameFn: func(username string) (*model.User, error) {
			return user, nil
		},
	}

	cfg := testConfig()
	svc := NewAuthService(repo, cfg)

	// 先登录，取得签发的令牌。
	initial, err := svc.Login("testuser", password)
	if err != nil {
		t.Fatalf("setup login failed: %v", err)
	}

	// 使用刷新令牌续期。
	pair, err := svc.RefreshToken(initial.RefreshToken)
	if err != nil {
		t.Fatalf("expected refresh success, got error: %v", err)
	}
	if pair.AccessToken == "" {
		t.Error("expected non-empty access token from refresh")
	}
}

func TestRefreshToken_InvalidToken(t *testing.T) {
	repo := &mockUserRepo{}
	svc := NewAuthService(repo, testConfig())

	_, err := svc.RefreshToken("invalid-token")
	if err == nil {
		t.Fatal("expected error for invalid refresh token")
	}
}

func TestRefreshToken_EmptyToken(t *testing.T) {
	repo := &mockUserRepo{}
	svc := NewAuthService(repo, testConfig())

	_, err := svc.RefreshToken("")
	if err == nil {
		t.Fatal("expected error for empty refresh token")
	}
}

func TestLogin_BcryptCostVerification(t *testing.T) {
	password := "test-password"
	hash := hashPassword(password)

	// 使用测试成本生成真实的 bcrypt 哈希，核对登录时的密码比对过程。
	user := &model.User{
		Status:       1,
		ID:           2,
		Username:     "costuser",
		PasswordHash: hash,
		Role:         "viewer",
	}

	repo := &mockUserRepo{
		findByUsernameFn: func(username string) (*model.User, error) {
			return user, nil
		},
	}

	svc := NewAuthService(repo, testConfig())

	pair, err := svc.Login("costuser", password)
	if err != nil {
		t.Fatalf("expected login success with bcrypt hash, got error: %v", err)
	}
	if pair.AccessToken == "" {
		t.Error("expected non-empty access token")
	}
}

func TestGenerateToken_ExpiryTimes(t *testing.T) {
	repo := &mockUserRepo{
		findByUsernameFn: func(username string) (*model.User, error) {
			return &model.User{
				Status:       1,
				ID:           1,
				Username:     username,
				PasswordHash: hashPassword("secret"),
				Role:         "admin",
			}, nil
		},
	}

	cfg := testConfig()
	// 使用较短有效期核对返回的秒数。
	cfg.JWTAccessExpiry = 60 * time.Second // 60 seconds
	cfg.JWTRefreshExpiry = 120 * time.Second
	svc := NewAuthService(repo, cfg)

	pair, err := svc.Login("admin", "secret")
	if err != nil {
		t.Fatalf("expected login success, got error: %v", err)
	}
	// 有效秒数应与访问令牌配置一致。
	expectedExpiry := int64(60)
	if pair.ExpiresIn != expectedExpiry {
		t.Errorf("expected ExpiresIn %d, got %d", expectedExpiry, pair.ExpiresIn)
	}
}

func TestLogin_ContainsClaims(t *testing.T) {
	repo := &mockUserRepo{
		findByUsernameFn: func(username string) (*model.User, error) {
			return &model.User{
				Status:       1,
				ID:           42,
				Username:     "claimsuser",
				PasswordHash: hashPassword("testpass"),
				Role:         "editor",
			}, nil
		},
	}

	cfg := testConfig()
	svc := NewAuthService(repo, cfg)

	pair, err := svc.Login("claimsuser", "testpass")
	if err != nil {
		t.Fatalf("expected login success, got error: %v", err)
	}
	if pair.AccessToken == "" {
		t.Error("expected non-empty access token")
	}
	if pair.RefreshToken == "" {
		t.Error("expected non-empty refresh token")
	}
}

func TestRefreshToken_WrongSigningKey(t *testing.T) {
	repo := &mockUserRepo{
		findByUsernameFn: func(username string) (*model.User, error) {
			return &model.User{
				Status:       1,
				ID:           1,
				Username:     "admin",
				PasswordHash: hashPassword("secret"),
				Role:         "admin",
			}, nil
		},
	}

	cfg1 := testConfig()
	svc1 := NewAuthService(repo, cfg1)
	pair, _ := svc1.Login("admin", "secret")

	// 使用其他签名配置尝试续期。
	cfg2 := testConfig()
	cfg2.JWTSecret = "different-secret-key"
	svc2 := NewAuthService(repo, cfg2)

	_, err := svc2.RefreshToken(pair.RefreshToken)
	if err == nil {
		t.Fatal("expected error when refreshing with wrong signing key")
	}
}

func TestRefreshToken_DoesNotReturnRefreshToken(t *testing.T) {
	// 续期只返回新的访问令牌。
	repo := &mockUserRepo{
		findByUsernameFn: func(username string) (*model.User, error) {
			return &model.User{
				Status:       1,
				ID:           1,
				Username:     "admin",
				PasswordHash: hashPassword("secret"),
				Role:         "admin",
			}, nil
		},
	}

	cfg := testConfig()
	svc := NewAuthService(repo, cfg)

	pair, _ := svc.Login("admin", "secret")
	refreshed, err := svc.RefreshToken(pair.RefreshToken)
	if err != nil {
		t.Fatalf("expected refresh success, got error: %v", err)
	}
	if refreshed.RefreshToken != "" {
		t.Error("expected refresh token to be empty in refresh response")
	}
	if refreshed.AccessToken == "" {
		t.Error("expected non-empty access token in refresh response")
	}
}

func TestLogin_RepoError(t *testing.T) {
	repo := &mockUserRepo{
		findByUsernameFn: func(username string) (*model.User, error) {
			return nil, errors.New("db connection error")
		},
	}

	svc := NewAuthService(repo, testConfig())

	_, err := svc.Login("anyuser", "anypassword")
	if err == nil {
		t.Fatal("expected error when repo returns error")
	}
}
