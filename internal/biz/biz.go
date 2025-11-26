package biz

import (
	"github.com/go-kratos/kratos/v2/errors"
	"github.com/google/wire"
)

// ProviderSet is biz providers.
var ProviderSet = wire.NewSet(NewUserUsecase)

// Error definitions
var (
	ErrUserNotFound = errors.NotFound("USER_NOT_FOUND", "user not found")
	ErrEmailExists  = errors.BadRequest("EMAIL_EXISTS", "email already exists")
)
