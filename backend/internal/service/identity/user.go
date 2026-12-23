//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  账号管理和用户权限覆盖
//
//  Date: 2026-12-23
//  Author: mixlinker

package identity

import (
	"errors"
	"fmt"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

// UserService 负责账号及用户权限覆盖的变更。
type UserService struct {
	// repo 读写账号。
	repo repository.UserRepository
	// rbacRepo 核对角色与用户权限覆盖。
	rbacRepo repository.RBACRepository
	// transaction 保证账号变更与权限覆盖在同一事务内提交。
	transaction func(func(*repository.Repository) error) error
}

// NewUserService 一次注入账号、角色权限及跨仓储事务依赖。
func NewUserService(repo repository.UserRepository, rbacRepo repository.RBACRepository, transaction func(func(*repository.Repository) error) error) *UserService {
	return &UserService{
		repo:        repo,
		rbacRepo:    rbacRepo,
		transaction: transaction,
	}
}

// List 按条件分页读取账号列表。
func (s *UserService) List(req dto.UserListRequest) ([]model.User, int64, error) {
	users, total, err := s.repo.FindAll(repository.UserFilter{
		Role:     req.Role,
		Status:   req.Status,
		Username: req.Username,
		Page:     req.Page,
		PerPage:  req.PerPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list users: %w", err)
	}
	return users, total, nil
}

// Create 核对角色与权限覆盖并保存密码哈希及账号。
func (s *UserService) Create(username, password, displayName, role string, overrides ...[]dto.PermissionOverrideRequest) (*model.User, error) {
	if username == "" {
		return nil, errors.New("username is required")
	}
	if password == "" {
		return nil, errors.New("password is required")
	}
	if role == "" {
		role = "viewer"
	}
	if _, err := s.rbacRepo.FindRoleByCode(role); err != nil {
		return nil, fmt.Errorf("role not found: %w", err)
	}
	var requested []dto.PermissionOverrideRequest
	if len(overrides) > 0 {
		requested = overrides[0]
	}
	inputs, err := s.prepareOverrides(requested)
	if err != nil {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	user := &model.User{
		Username:     username,
		PasswordHash: string(hash),
		DisplayName:  displayName,
		Role:         role,
		Status:       1,
	}
	if err := s.saveUser(user, inputs, true); err != nil {
		return nil, err
	}
	return user, nil
}

// nil 保留现有权限，显式空数组则清空。写入用户前先验证整个覆盖列表。
func (s *UserService) prepareOverrides(overrides []dto.PermissionOverrideRequest) ([]repository.PermissionOverrideInput, error) {
	if overrides == nil {
		return nil, nil
	}
	inputs := make([]repository.PermissionOverrideInput, 0, len(overrides))
	for _, override := range overrides {
		if override.PermissionCode == "" {
			continue
		}
		if override.Effect != "allow" && override.Effect != "deny" {
			return nil, errors.New("invalid permission override effect")
		}
		inputs = append(inputs, repository.PermissionOverrideInput{
			PermissionCode: override.PermissionCode,
			Effect:         override.Effect,
		})
	}
	if err := validateOverridePermissions(s.rbacRepo, inputs); err != nil {
		return nil, err
	}
	return inputs, nil
}

// saveUser 仅当本次请求还需写入权限覆盖时开启事务。
func (s *UserService) saveUser(user *model.User, inputs []repository.PermissionOverrideInput, create bool) error {
	// save 只写账号本身，由调用方选用普通仓储或事务仓储。
	save := func(users repository.UserRepository) error {
		if create {
			if err := users.Create(user); err != nil {
				return fmt.Errorf("failed to create user: %w", err)
			}
		} else if err := users.Update(user); err != nil {
			return fmt.Errorf("failed to update user: %w", err)
		}
		return nil
	}
	if inputs == nil {
		return save(s.repo)
	}
	return s.transaction(func(tx *repository.Repository) error {
		if err := save(tx.User); err != nil {
			return err
		}
		if err := tx.RBAC.ReplaceUserPermissionOverrides(user.ID, inputs); err != nil {
			return fmt.Errorf("failed to save user permission overrides: %w", err)
		}
		return nil
	})
}

// validateOverridePermissions 写入账号前核对用户指定的全部权限编码。
func validateOverridePermissions(repo repository.RBACRepository, inputs []repository.PermissionOverrideInput) error {
	codes := make([]string, 0, len(inputs))
	for _, input := range inputs {
		codes = append(codes, input.PermissionCode)
	}
	permissions, err := repo.FindPermissionsByCodes(codes)
	if err != nil {
		return fmt.Errorf("failed to validate permissions: %w", err)
	}
	if len(permissions) != len(codes) {
		return errors.New("unknown permission code")
	}
	return nil
}

// Update 仅修改请求指定的字段，密码更新时重新计算哈希。
func (s *UserService) Update(id uint64, req dto.UpdateUserRequest) (*model.User, error) {
	if id == 0 {
		return nil, errors.New("user id is required")
	}

	existing, err := s.repo.FindByID(id)
	if err != nil {
		return nil, fmt.Errorf("user not found: %w", err)
	}

	if req.Role != "" {
		if existing.Username == protectedAdminUsername && req.Role != protectedAdminUsername {
			return nil, errors.New("protected admin role cannot be changed")
		}
		if _, err := s.rbacRepo.FindRoleByCode(req.Role); err != nil {
			return nil, fmt.Errorf("role not found: %w", err)
		}
	}
	if existing.Username == protectedAdminUsername {
		if req.Status != nil && *req.Status != 1 {
			return nil, errors.New("protected admin cannot be disabled")
		}
		for _, override := range req.PermissionOverrides {
			if override.Effect == "deny" && (override.PermissionCode == "users:write" || override.PermissionCode == "roles:write") {
				return nil, errors.New("protected admin must keep user and role management permissions")
			}
		}
	}
	inputs, err := s.prepareOverrides(req.PermissionOverrides)
	if err != nil {
		return nil, err
	}
	updated := *existing
	if req.DisplayName != "" {
		updated.DisplayName = req.DisplayName
	}
	if req.Role != "" {
		updated.Role = req.Role
	}
	if req.Status != nil {
		updated.Status = *req.Status
	}
	if req.Password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, fmt.Errorf("failed to hash password: %w", err)
		}
		updated.PasswordHash = string(hash)
	}

	if err := s.saveUser(&updated, inputs, false); err != nil {
		return nil, err
	}
	return &updated, nil
}

// ChangePassword 验证旧密码后修改当前账号的密码。
func (s *UserService) ChangePassword(userID uint64, oldPassword, newPassword string) error {
	if userID == 0 {
		return errors.New("user id is required")
	}
	if oldPassword == "" {
		return errors.New("old password is required")
	}
	if newPassword == "" {
		return errors.New("new password is required")
	}

	user, err := s.repo.FindByID(userID)
	if err != nil {
		return fmt.Errorf("user not found: %w", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)); err != nil {
		return errors.New("old password is incorrect")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}
	user.PasswordHash = string(hash)

	if err := s.repo.Update(user); err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}
	return nil
}

// Delete 核对受保护账号后按编号删除用户。
func (s *UserService) Delete(id uint64) error {
	if id == 0 {
		return errors.New("user id is required")
	}
	existing, err := s.repo.FindByID(id)
	if err != nil {
		return fmt.Errorf("user not found: %w", err)
	}
	if existing.Username == protectedAdminUsername {
		return errors.New("protected admin cannot be deleted")
	}
	if err := s.repo.Delete(id); err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}
	return nil
}

// GetByID 按编号读取账号。
func (s *UserService) GetByID(id uint64) (*model.User, error) {
	if id == 0 {
		return nil, errors.New("user id is required")
	}
	user, err := s.repo.FindByID(id)
	if err != nil {
		return nil, fmt.Errorf("user not found: %w", err)
	}
	return user, nil
}

// FindByUsername 按账号名读取用户。
func (s *UserService) FindByUsername(username string) (*model.User, error) {
	if username == "" {
		return nil, errors.New("username is required")
	}
	user, err := s.repo.FindByUsername(username)
	if err != nil {
		return nil, fmt.Errorf("user not found: %w", err)
	}
	return user, nil
}
