package service

import (
	"context"

	v1 "user/api/user/v1"
	"user/internal/biz"
)

// UserService is a User service.
type UserService struct {
	v1.UnimplementedUserServiceServer
	uc *biz.UserUsecase
}

// NewUserService new a User service.
func NewUserService(uc *biz.UserUsecase) *UserService {
	return &UserService{uc: uc}
}

// Register 新用户注册
func (s *UserService) Register(ctx context.Context, in *v1.RegisterReq) (*v1.RegisterResp, error) {
	resp, err := s.uc.Register(ctx, in)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// Login 用户登录
func (s *UserService) Login(ctx context.Context, in *v1.LoginReq) (*v1.LoginResp, error) {
	resp, err := s.uc.Login(ctx, in)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// GetUser 获取用户信息
func (s *UserService) GetUser(ctx context.Context, in *v1.GetUserRequest) (*v1.GetUserReply, error) {
	resp, err := s.uc.GetUser(ctx, in)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// mustEmbedUnimplementedUserServiceServer implements v1.UserServiceServer.
func (s *UserService) mustEmbedUnimplementedUserServiceServer() {}
