package data

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	v1 "user/api/user/v1"
	"user/internal/biz"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type userRepository struct {
	db  *gorm.DB
	log *log.Helper
}

type userModel struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid_v7();primary_key"`
	Email        string    `gorm:"uniqueIndex:idx_users_email,priority:1"`
	PasswordHash string
	Nickname     string
	Status       UserStatus `gorm:"type:user_status;not null;default:'ACTIVE'"`
	Roles        rolesJSON  `gorm:"type:jsonb;serializer:json"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
type UserStatus string

const (
	UserStatusEnabled  UserStatus = "ENABLED"
	UserStatusBlocked  UserStatus = "BLOCKED"
	UserStatusDisabled UserStatus = "DISABLED"
)

type rolesJSON []string

func (userModel) TableName() string {
	return "users"
}

// NewUserRepository creates a PostgreSQL backed user repository using GORM.
func NewUserRepository(data *Data, logger log.Logger) biz.UserRepository {
	return &userRepository{
		db:  data.DB(),
		log: log.NewHelper(logger),
	}
}

// Create persists a new user record.
func (r *userRepository) Create(ctx context.Context, user *biz.User) (string, error) {
	if user == nil {
		return "", errors.New("user payload is nil")
	}

	model, err := newUserModelFromBiz(user)
	if err != nil {
		return "", err
	}

	if err := r.db.WithContext(ctx).Create(model).Error; err != nil {
		return "", err
	}

	user.ID = model.ID.String()
	user.CreatedAt = model.CreatedAt
	user.UpdatedAt = model.UpdatedAt
	r.log.Infof("User created: id=%s, email=%s", user.ID, user.Email)
	return user.ID, nil
}

// FindByEmail retrieves a user by their email address.
func (r *userRepository) FindByEmail(ctx context.Context, email string) (*biz.User, error) {
	var model userModel
	err := r.db.WithContext(ctx).Where("email = ?", email).First(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return model.toBiz()
}

// FindByID retrieves a user by their primary key.
func (r *userRepository) FindByID(ctx context.Context, id string) (*biz.User, error) {
	var model userModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return model.toBiz()
}

// Update overwrites mutable user fields.
func (r *userRepository) Update(ctx context.Context, user *biz.User) error {
	if user == nil {
		return errors.New("user payload is nil")
	}

	user.UpdatedAt = time.Now()
	roleValue := rolesJSON(append([]string(nil), user.Roles...))

	// Convert v1.Status enum to UserStatus
	var userStatus UserStatus = UserStatusEnabled // default
	switch user.Status {
	case v1.Status_INACTIVE:
		userStatus = UserStatusDisabled
	case v1.Status_BANNED:
		userStatus = UserStatusBlocked
	case v1.Status_ACTIVE:
		userStatus = UserStatusEnabled
	}

	result := r.db.WithContext(ctx).Model(&userModel{}).
		Where("id = ?", user.ID).
		Updates(map[string]any{
			"email":         user.Email,
			"password_hash": user.PasswordHash,
			"nickname":      user.Nickname,
			"status":        userStatus,
			"roles":         roleValue,
			"updated_at":    user.UpdatedAt,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return biz.ErrUserNotFound
	}

	r.log.Infof("User updated: id=%d", user.ID)
	return nil
}

// UpdateStatus updates the status flag for a user.
func (r *userRepository) UpdateStatus(ctx context.Context, id string, status v1.Status) error {
	// Convert v1.Status enum to UserStatus
	var userStatus UserStatus = UserStatusEnabled // default
	switch status {
	case v1.Status_INACTIVE:
		userStatus = UserStatusDisabled
	case v1.Status_BANNED:
		userStatus = UserStatusBlocked
	case v1.Status_ACTIVE:
		userStatus = UserStatusEnabled
	}

	result := r.db.WithContext(ctx).Model(&userModel{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":     userStatus,
			"updated_at": time.Now(),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return biz.ErrUserNotFound
	}

	r.log.Infof("User status updated: id=%s, status=%v", id, status)
	return nil
}

func (m *userModel) toBiz() (*biz.User, error) {
	roles := make([]string, len(m.Roles))
	copy(roles, m.Roles)

	// Convert UserStatus to v1.Status enum
	status := v1.Status_ACTIVE // default
	switch m.Status {
	case UserStatusDisabled:
		status = v1.Status_INACTIVE
	case UserStatusBlocked:
		status = v1.Status_BANNED
	case UserStatusEnabled:
		status = v1.Status_ACTIVE
	}

	return &biz.User{
		ID:           m.ID.String(),
		Email:        m.Email,
		PasswordHash: m.PasswordHash,
		Nickname:     m.Nickname,
		Status:       status,
		Roles:        roles,
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
	}, nil
}

func newUserModelFromBiz(user *biz.User) (*userModel, error) {
	if user == nil {
		return nil, errors.New("user is nil")
	}
	now := time.Now()
	if user.CreatedAt.IsZero() {
		user.CreatedAt = now
	}
	user.UpdatedAt = now

	// Convert v1.Status enum to UserStatus
	var userStatus UserStatus = UserStatusEnabled // default
	switch user.Status {
	case v1.Status_INACTIVE:
		userStatus = UserStatusDisabled
	case v1.Status_BANNED:
		userStatus = UserStatusBlocked
	case v1.Status_ACTIVE:
		userStatus = UserStatusEnabled
	}

	// Parse string UUID to uuid.UUID type
	var userID uuid.UUID
	var err error
	if user.ID != "" {
		userID, err = uuid.Parse(user.ID)
		if err != nil {
			return nil, fmt.Errorf("invalid user ID: %w", err)
		}
	}

	return &userModel{
		ID:           userID,
		Email:        user.Email,
		PasswordHash: user.PasswordHash,
		Nickname:     user.Nickname,
		Status:       userStatus,
		Roles:        rolesJSON(append([]string(nil), user.Roles...)),
		CreatedAt:    user.CreatedAt,
		UpdatedAt:    user.UpdatedAt,
	}, nil
}

func (r rolesJSON) Value() (driver.Value, error) {
	data, err := json.Marshal([]string(r))
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

func (r *rolesJSON) Scan(value any) error {
	if value == nil {
		*r = nil
		return nil
	}

	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return fmt.Errorf("unsupported roles type: %T", value)
	}
	if len(bytes) == 0 {
		*r = nil
		return nil
	}

	var roles []string
	if err := json.Unmarshal(bytes, &roles); err != nil {
		return err
	}
	*r = rolesJSON(roles)
	return nil
}
