package models

import (
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type UserLookup struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type User struct {
	ID                int64          `gorm:"primaryKey;autoIncrement" json:"id"`
	Password          string         `gorm:"not null" json:"-"` // do not output the password
	Email             string         `gorm:"unique;not null" json:"email"`
	DisplayName       string         `gorm:"not null" json:"display_name"`
	EmailConfirmed    *time.Time     `json:"email_confirmed"`
	RoleID            int64          `gorm:"not null" json:"role_id"`
	Role              Role           `gorm:"foreignKey:RoleID" json:"role"`
	HasCompletedSetup bool           `gorm:"not null;default:false" json:"has_completed_setup"`
	Features          []string       `gorm:"-" json:"features,omitempty"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`
}

type Invitation struct {
	ID        int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Email     string    `gorm:"type:varchar(255);index:idx_email_role,unique" json:"email"`
	Hash      string    `gorm:"type:varchar(255);not null" json:"hash"`
	RoleID    int64     `gorm:"not null;index:idx_email_role,unique" json:"role_id"`
	Role      Role      `gorm:"foreignKey:RoleID" json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// The user list query already joins roles, so the role sort needs no join of its own.
var UserSort = SortSpec[User]{
	Source: "users",
	Fields: map[string]SortKey[User]{
		"email":           {Column: "users.email", Value: func(u User) any { return u.Email }},
		"display_name":    {Column: "users.display_name", Value: func(u User) any { return u.DisplayName }},
		"email_confirmed": {Column: "users.email_confirmed", Value: func(u User) any { return u.EmailConfirmed }},
		"created_at":      {Column: "users.created_at", Value: func(u User) any { return u.CreatedAt }},
		"role":            {Column: "roles.name", Value: func(u User) any { return u.Role.Name }},
	},
	ID:      SortKey[User]{Column: "users.id", Value: func(u User) any { return u.ID }},
	Default: "created_at",
}

var InvitationSort = SortSpec[Invitation]{
	Source: "invitations",
	Fields: map[string]SortKey[Invitation]{
		"email":      {Column: "invitations.email", Value: func(i Invitation) any { return i.Email }},
		"created_at": {Column: "invitations.created_at", Value: func(i Invitation) any { return i.CreatedAt }},
		"role":       {Column: "roles.name", Value: func(i Invitation) any { return i.Role.Name }},
	},
	ID:      SortKey[Invitation]{Column: "invitations.id", Value: func(i Invitation) any { return i.ID }},
	Default: "created_at",
}

type Token struct {
	ID         int64             `gorm:"primaryKey;autoIncrement" json:"id"`
	TokenType  string            `gorm:"not null" json:"token_type"`
	TokenValue string            `json:"token_value"`
	Data       datatypes.JSONMap `gorm:"type:jsonb" json:"data"`
	CreatedAt  time.Time         `json:"created_at"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

type InvitationReq struct {
	Email  string `json:"email" validate:"required,email,max=255"`
	RoleID int64  `json:"role_id" validate:"required"`
}

type UserReq struct {
	Email                string     `json:"email" validate:"required,email"`
	DisplayName          string     `json:"display_name" validate:"required,max=255"`
	RoleID               int64      `json:"role_id" validate:"required"`
	EmailConfirmed       *time.Time `json:"email_confirmed"`
	Password             *string    `json:"password"`
	PasswordConfirmation *string    `json:"password_confirmation"`
}
