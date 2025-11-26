package biz

import (
	"context"
	"time"

	v1 "user/api/user/v1"

	"github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/log"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// User 是用户聚合根，代表用户域的核心实体
type User struct {
	ID           string
	Email        string
	PasswordHash string
	Nickname     string
	Status       v1.Status
	Roles        []string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// UserRepository 用户仓储接口定义
type UserRepository interface {
	// Create 创建新用户
	Create(ctx context.Context, user *User) (string, error)
	// FindByEmail 通过邮箱查询用户
	FindByEmail(ctx context.Context, email string) (*User, error)
	// FindByID 通过ID查询用户
	FindByID(ctx context.Context, id string) (*User, error)
	// Update 更新用户信息
	Update(ctx context.Context, user *User) error
	// UpdateStatus 更新用户状态
	UpdateStatus(ctx context.Context, id string, status v1.Status) error
}

// UserUsecase 用户业务逻辑处理
type UserUsecase struct {
	repo UserRepository
	log  *log.Helper
}

// NewUserUsecase 创建新的用户业务逻辑实例
func NewUserUsecase(repo UserRepository, logger log.Logger) *UserUsecase {
	return &UserUsecase{repo: repo, log: log.NewHelper(logger)}
}

// Register 注册新用户
func (uc *UserUsecase) Register(ctx context.Context, req *v1.RegisterReq) (*v1.RegisterResp, error) {
	if req == nil {
		return nil, errors.BadRequest("INVALID_REQUEST", "invalid request")
	}
	if req.Email == "" {
		return nil, errors.BadRequest("INVALID_EMAIL", "email cannot be empty")
	}
	if len(req.Password) < 6 {
		return nil, errors.BadRequest("WEAK_PASSWORD", "password must be at least 6 characters")
	}
	existingUser, err := uc.repo.FindByEmail(ctx, req.Email)
	if err == nil && existingUser != nil {
		return nil, errors.BadRequest("EMAIL_EXISTS", "email already registered")
	}
	passwordHash, err := uc.hashPassword(req.Password)
	if err != nil {
		uc.log.Errorf("Failed to hash password: %v", err)
		return nil, errors.New(500, "HASH_FAILED", "failed to process password")
	}

	// 创建新用户
	user := &User{
		Email:        req.Email,
		PasswordHash: passwordHash,
		Nickname:     req.Nickname,
		Status:       v1.Status_ACTIVE,
		Roles:        []string{"user"},
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	// 存储到数据库
	userID, err := uc.repo.Create(ctx, user)
	if err != nil {
		uc.log.Errorf("Failed to create user: %v", err)
		return nil, errors.New(500, "CREATE_FAILED", "failed to create user")
	}

	uc.log.Infof("User registered successfully: %s, email: %s", userID, req.Email)
	return &v1.RegisterResp{UserId: userID}, nil
}

// Login 用户登录
func (uc *UserUsecase) Login(ctx context.Context, req *v1.LoginReq) (*v1.LoginResp, error) {
	if req == nil {
		return nil, errors.BadRequest("INVALID_REQUEST", "invalid request")
	}

	if req.Email == "" || req.Password == "" {
		return nil, errors.BadRequest("INVALID_CREDENTIALS", "email and password are required")
	}

	// 查询用户
	user, err := uc.repo.FindByEmail(ctx, req.Email)
	if err != nil {
		uc.log.Warnf("User not found: %s", req.Email)
		return nil, errors.BadRequest("USER_NOT_FOUND", "invalid email or password")
	}

	if user == nil {
		return nil, errors.BadRequest("USER_NOT_FOUND", "invalid email or password")
	}

	// 检查用户状态
	if user.Status != v1.Status_ACTIVE {
		return nil, errors.BadRequest("USER_DISABLED", "user account is disabled")
	}

	// 验证密码
	if !uc.verifyPassword(user.PasswordHash, req.Password) {
		uc.log.Warnf("Invalid password for user: %s", req.Email)
		return nil, errors.BadRequest("INVALID_PASSWORD", "invalid email or password")
	}

	token, err := uc.generateToken(user)
	if err != nil {
		uc.log.Errorf("Failed to generate token: %v", err)
		return nil, errors.New(500, "TOKEN_FAILED", "failed to generate token")
	}

	uc.log.Infof("User logged in successfully: %d, email: %s", user.ID, req.Email)
	return &v1.LoginResp{Token: token}, nil
}

// GetUser 获取用户信息
func (uc *UserUsecase) GetUser(ctx context.Context, req *v1.GetUserRequest) (*v1.GetUserReply, error) {
	if req == nil || req.UserId == "" {
		return nil, errors.BadRequest("INVALID_USER_ID", "invalid user id")
	}

	user, err := uc.repo.FindByID(ctx, req.UserId)
	if err != nil {
		uc.log.Warnf("User not found: %s", req.UserId)
		return nil, errors.NotFound("USER_NOT_FOUND", "user not found")
	}

	if user == nil {
		return nil, errors.NotFound("USER_NOT_FOUND", "user not found")
	}

	return &v1.GetUserReply{
		UserId:     user.ID,
		Email:      user.Email,
		Nickname:   user.Nickname,
		UserStatus: user.Status,
	}, nil
}

// hashPassword 使用bcrypt对密码进行哈希
func (uc *UserUsecase) hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// verifyPassword 验证密码是否与哈希匹配
func (uc *UserUsecase) verifyPassword(hash, password string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

type jwtTokenClaims struct {
	UserID string   `json:"user_id"`
	Email  string   `json:"email"`
	Roles  []string `json:"roles"`
	jwt.RegisteredClaims
}

// generateToken 生成JWT token
func (uc *UserUsecase) generateToken(user *User) (string, error) {
	// 设置 token 过期时间为 24 小时
	expirationTime := time.Now().Add(24 * time.Hour)

	claims := &jwtTokenClaims{
		UserID: user.ID,
		Email:  user.Email,
		Roles:  user.Roles,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "user-service",
			Subject:   user.Email,
		},
	}

	// 使用 HS256 签名算法和密钥生成 token
	jwtSecret := []byte("is_a_very_secret_key_and_it_is_this")

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(jwtSecret)
	if err != nil {
		return "", err
	}

	uc.log.Infof("JWT token generated for user %s (email: %s), expires at: %v", user.ID, user.Email, expirationTime)
	return tokenString, nil
}
