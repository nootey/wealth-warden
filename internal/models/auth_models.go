package models

import "time"

type Session struct {
	ID        string
	UserAgent string
	IP        string
	CreatedAt time.Time
	LastSeen  time.Time
}

type SessionInfo struct {
	ID        string    `json:"id"`
	Device    string    `json:"device"`
	IP        string    `json:"ip"`
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen"`
	Current   bool      `json:"current"`
}

type AuthForm struct {
	Email    string `json:"email" validate:"required,email,max=255"`
	Password string `json:"password" validate:"required"`
}

type LoginForm struct {
	AuthForm
	RememberMe bool `json:"remember_me"`
}

type RegisterForm struct {
	AuthForm
	DisplayName          string `json:"display_name" validate:"required,max=255"`
	PasswordConfirmation string `json:"password_confirmation" validate:"required"`
	InvitationID         *int64 `json:"invitation_id"`
}

type ResetPasswordForm struct {
	AuthForm
	PasswordConfirmation string `json:"password_confirmation" validate:"required"`
	Token                string `json:"token" validate:"required"`
}

type ReqID struct {
	ID string `json:"id" validate:"required"`
}

type ReqEmail struct {
	Email string `json:"email" validate:"required,email"`
}
