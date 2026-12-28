package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/models"
	"wealth-warden/internal/repositories"
	"wealth-warden/internal/sessions"
	"wealth-warden/pkg/mailer"
	"wealth-warden/pkg/utils"

	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const passwordResetTTL = time.Hour

type AuthServiceInterface interface {
	ValidateLogin(ctx context.Context, email, password, userAgent, ip string) (*models.User, error)
	GetCurrentUser(ctx context.Context, userID int64) (*models.User, error)
	ValidateInvitation(ctx context.Context, hash string) error
	SignUp(ctx context.Context, form models.RegisterForm, userAgent, ip string) (int64, error)
	ResendConfirmationEmail(ctx context.Context, email, userAgent, ip string) error
	ConfirmEmail(ctx context.Context, tokenValue, userAgent, ip string) error
	RequestPasswordReset(ctx context.Context, email, userAgent, ip string) error
	ValidatePasswordReset(ctx context.Context, tokenValue string) (string, error)
	ResetPassword(ctx context.Context, form models.ResetPasswordForm, userAgent, ip string) error
	CompleteSetup(ctx context.Context, userID int64, req models.CompleteSetupReq) error
}
type AuthService struct {
	logger        *zap.Logger
	userRepo      repositories.UserRepositoryInterface
	roleRepo      repositories.RolePermissionRepositoryInterface
	settingsRepo  repositories.SettingsRepositoryInterface
	flagRepo      repositories.FeatureFlagRepositoryInterface
	jobDispatcher jobqueue.Dispatcher
	mailer        *mailer.Mailer
	sessionStore  *sessions.Store
	release       bool
}

func NewAuthService(
	logger *zap.Logger,
	userRepo *repositories.UserRepository,
	roleRepo *repositories.RolePermissionRepository,
	settingsRepo *repositories.SettingsRepository,
	flagRepo *repositories.FeatureFlagRepository,
	jobDispatcher jobqueue.Dispatcher,
	mailer *mailer.Mailer,
	sessionStore *sessions.Store,
	release bool,
) *AuthService {
	return &AuthService{
		logger:        logger,
		userRepo:      userRepo,
		roleRepo:      roleRepo,
		settingsRepo:  settingsRepo,
		flagRepo:      flagRepo,
		jobDispatcher: jobDispatcher,
		mailer:        mailer,
		sessionStore:  sessionStore,
		release:       release,
	}
}

var _ AuthServiceInterface = (*AuthService)(nil)

var (
	ErrInvalidCredentials = apperr.New(apperr.Unauthorized, "Invalid email or password")
	ErrSignupsDisabled    = apperr.New(apperr.Forbidden, "Open sign ups are not currently enabled")
	ErrPasswordMismatch   = apperr.New(apperr.Validation, "Password and password confirmation do not match")
	ErrEmailNotInvited    = apperr.New(apperr.Validation, "Email does not match the invitation")
	ErrInvalidToken       = apperr.New(apperr.Unauthorized, "This link is no longer valid")
	ErrSetupAlreadyDone   = apperr.New(apperr.Conflict, "Setup has already been completed")
	ErrEmailNotFound      = apperr.New(apperr.NotFound, "No account found for that email")
)

func (s *AuthService) log(ctx context.Context, event, email, userAgent, ip, status string, description *string, userID *int64) error {
	changes := utils.InitChanges()
	service := utils.DetermineServiceSource(userAgent)

	utils.CompareChanges("", status, changes, "status")
	utils.CompareChanges("", service, changes, "service")
	utils.CompareChanges("", email, changes, "email")
	utils.CompareChanges("", utils.SafeString(&ip), changes, "ip_address")
	utils.CompareChanges("", utils.SafeString(&userAgent), changes, "user_agent")

	err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       event,
		Category:    "auth",
		Description: description,
		Payload:     changes,
		Causer:      userID,
	})
	if err != nil {
		return err
	}

	return nil
}

func (s *AuthService) dispatchConfirmationEmail(ctx context.Context, user *models.User) error {
	tx, err := s.userRepo.BeginTx(ctx)
	if err != nil {
		return err
	}

	// Always ensure only one active token for this user/type
	if err := s.userRepo.DeleteTokenByData(ctx, tx, "confirm-email", "user_id", user.ID); err != nil {
		_ = tx.Rollback()
		return err
	}

	// Insert new token
	newToken, err := s.userRepo.InsertToken(ctx, tx, "confirm-email", "user_id", user.ID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	// Commit before sending email
	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Send email after commit
	if s.mailer != nil {
		if err := s.mailer.SendConfirmationEmail(user.Email, user.DisplayName, newToken.TokenValue); err != nil {
			return err
		}
	}

	return nil
}

func (s *AuthService) dispatchPasswordResetEmail(ctx context.Context, user *models.User) error {
	tx, err := s.userRepo.BeginTx(ctx)
	if err != nil {
		return err
	}

	// Always ensure only one active token for this user/type
	if err := s.userRepo.DeleteTokenByData(ctx, tx, "password-reset", "user_id", user.ID); err != nil {
		_ = tx.Rollback()
		return err
	}

	// Insert new token
	newToken, err := s.userRepo.InsertToken(ctx, tx, "password-reset", "user_id", user.ID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	// Commit before sending email
	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Send email after commit
	if s.mailer != nil {
		if err := s.mailer.SendPasswordResetEmail(user.Email, user.DisplayName, newToken.TokenValue); err != nil {
			return err
		}
	}
	return nil
}

func (s *AuthService) ValidateLogin(ctx context.Context, email, password, userAgent, ip string) (*models.User, error) {
	user, err := s.userRepo.FindUserByEmail(ctx, nil, email)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		desc := "user does not exist"
		logErr := s.log(ctx, "login", email, userAgent, ip, "fail", &desc, nil)
		if logErr != nil {
			return nil, logErr
		}
		return nil, ErrInvalidCredentials
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password))
	if err != nil {
		desc := "incorrect_password"
		logErr := s.log(ctx, "login", email, userAgent, ip, "fail", &desc, nil)
		if logErr != nil {
			return nil, logErr
		}
		return nil, ErrInvalidCredentials
	}

	logErr := s.log(ctx, "login", email, userAgent, ip, "success", nil, &user.ID)
	if logErr != nil {
		return nil, logErr
	}

	return user, nil
}

func (s *AuthService) GetCurrentUser(ctx context.Context, userID int64) (*models.User, error) {
	user, repoError := s.userRepo.FindUserByID(ctx, nil, userID)
	if repoError != nil {
		return nil, apperr.Wrap(apperr.Internal, "failed to find current session user", repoError)
	}

	features, err := s.flagRepo.FindEnabledKeys(ctx, nil, userID)
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "failed to find feature flags for current user", err)
	}
	user.Features = features

	return user, nil
}

func (s *AuthService) CompleteSetup(ctx context.Context, userID int64, req models.CompleteSetupReq) error {
	user, err := s.userRepo.FindUserByID(ctx, nil, userID)
	if err != nil {
		return err
	}

	if user.HasCompletedSetup {
		return ErrSetupAlreadyDone
	}

	tx, err := s.userRepo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	accent := req.Accent
	settings := models.SettingsUser{
		Theme:           req.Theme,
		Accent:          &accent,
		Language:        req.Language,
		Timezone:        req.Timezone,
		DefaultCurrency: req.DefaultCurrency,
	}

	if err := s.settingsRepo.UpdateUserSettings(ctx, tx, userID, settings); err != nil {
		tx.Rollback()
		return err
	}

	if err := s.userRepo.MarkSetupComplete(ctx, tx, userID); err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit().Error
}

func (s *AuthService) ValidateInvitation(ctx context.Context, hash string) error {
	if hash == "" {
		return apperr.New(apperr.Invalid, "A validation token is required")
	}

	// Do additional validation if needed, for now, confirming it exists is enough
	_, err := s.userRepo.FindUserInvitationByHash(ctx, nil, hash)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidToken
		}
		return err
	}

	return nil
}

func (s *AuthService) SignUp(ctx context.Context, form models.RegisterForm, userAgent, ip string) (int64, error) {
	// Validation
	signupsAllowed, err := s.flagRepo.IsEnabled(ctx, nil, models.FeatureAllowSignups, 0)
	if err != nil {
		return 0, err
	}

	if !signupsAllowed {
		return 0, ErrSignupsDisabled
	}

	if form.Password != form.PasswordConfirmation {
		return 0, ErrPasswordMismatch
	}

	form.Email = utils.NormalizeEmail(form.Email)
	existingUser, err := s.userRepo.FindUserByEmail(ctx, nil, form.Email)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, err
	}

	password, passwordErr := utils.ValidatePasswordStrength(form.Password)
	if passwordErr != nil {
		return 0, apperr.Wrap(apperr.Validation, passwordErr.Error(), passwordErr)
	}

	hashedPass, err := utils.HashAndSaltPassword(password)
	if err != nil {
		return 0, err
	}
	var userID int64

	if existingUser == nil {

		tx, err := s.userRepo.BeginTx(ctx)
		if err != nil {
			return 0, err
		}

		var invitation *models.Invitation
		var role *models.Role

		if form.InvitationID != nil {

			invitation, err = s.userRepo.FindInvitationByID(ctx, tx, *form.InvitationID)
			if err != nil {
				tx.Rollback()
				return 0, err
			}

			// Validate email matches invitation
			if !strings.EqualFold(invitation.Email, form.Email) {
				tx.Rollback()
				s.logger.Warn("signup rejected: email does not match invitation",
					zap.String("email", form.Email), zap.Int64("invitation_id", invitation.ID))
				return 0, ErrEmailNotInvited
			}

			role, err = s.roleRepo.FindRoleByID(ctx, tx, invitation.RoleID, false)
			if err != nil {
				tx.Rollback()
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return 0, ErrInvalidRoleID
				}
				return 0, err
			}
		} else {
			role, err = s.roleRepo.FindRoleByName(ctx, tx, "member")
			if err != nil {
				tx.Rollback()
				return 0, err
			}
		}

		user := &models.User{
			DisplayName: form.DisplayName,
			Email:       form.Email,
			Password:    hashedPass,
			RoleID:      role.ID,
			CreatedAt:   time.Now().UTC(),
			UpdatedAt:   time.Now().UTC(),
		}

		// In dev without a mailer, no confirmation email can be sent, so
		// auto-confirm the user to keep local signup usable.
		if !s.release && s.mailer == nil {
			now := time.Now().UTC()
			user.EmailConfirmed = &now
			s.logger.Info("auto-confirming user email: mailer disabled in dev mode",
				zap.String("email", user.Email))
		}

		userID, err = s.userRepo.InsertUser(ctx, tx, user)
		if err != nil {
			tx.Rollback()
			return 0, err
		}

		settings := &models.SettingsUser{
			UserID:    userID,
			Theme:     "system",
			Accent:    nil,
			Language:  "en",
			Timezone:  "UTC",
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}

		_, err = s.userRepo.InsertUserSettings(ctx, tx, userID, settings)
		if err != nil {
			tx.Rollback()
			return 0, err
		}

		if invitation != nil {
			err = s.userRepo.DeleteInvitation(ctx, tx, invitation.ID)
			if err != nil {
				tx.Rollback()
				return 0, err
			}
		}

		if err := tx.Commit().Error; err != nil {
			return 0, err
		}

		desc := "Via open signup"
		if invitation != nil {
			desc = "Via invitation"
		}
		logErr := s.log(ctx, "register", user.Email, userAgent, ip, "success", &desc, &user.ID)
		if logErr != nil {
			return 0, logErr
		}

		err = s.dispatchConfirmationEmail(ctx, user)
		if err != nil {
			return 0, err
		}

	}

	return userID, nil
}

func (s *AuthService) ResendConfirmationEmail(ctx context.Context, email, userAgent, ip string) error {
	user, err := s.userRepo.FindUserByEmail(ctx, nil, email)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrEmailNotFound
		}
		return err
	}

	err = s.dispatchConfirmationEmail(ctx, user)
	if err != nil {
		return err
	}

	desc := "Requested a resend"
	logErr := s.log(ctx, "confirm-email", user.Email, userAgent, ip, "success", &desc, &user.ID)
	if logErr != nil {
		return logErr
	}

	return nil
}

func (s *AuthService) ConfirmEmail(ctx context.Context, tokenValue, userAgent, ip string) error {
	tx, err := s.userRepo.BeginTx(ctx)
	if err != nil {
		return err
	}

	token, err := s.userRepo.FindTokenByValue(ctx, tx, "confirm-email", tokenValue)
	if err != nil {
		_ = tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			s.logger.Warn("confirm email rejected: invalid or expired token")
			return ErrInvalidToken
		}
		return err
	}

	raw, err := utils.UnwrapToken(token, "user_id")
	if err != nil {
		_ = tx.Rollback()
		s.logger.Warn("confirm email rejected: malformed token payload", zap.Error(err))
		return ErrInvalidToken
	}

	num := raw.(json.Number)
	userID, err := num.Int64()
	if err != nil {
		_ = tx.Rollback()
		s.logger.Warn("confirm email rejected: malformed token payload", zap.Error(err))
		return ErrInvalidToken
	}

	user, err := s.userRepo.FindUserByID(ctx, tx, userID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	_, err = s.userRepo.ValidateUser(ctx, tx, userID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := s.userRepo.DeleteTokenByData(ctx, tx, "confirm-email", "user_id", userID); err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	logErr := s.log(ctx, "confirm-email", user.Email, userAgent, ip, "success", nil, &user.ID)
	if logErr != nil {
		return logErr
	}

	return nil
}

func (s *AuthService) RequestPasswordReset(ctx context.Context, email, userAgent, ip string) error {
	user, err := s.userRepo.FindUserByEmail(ctx, nil, email)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// Report success for an unknown email too, so the response cannot confirm who holds an account.
			desc := "No account for that email"
			return s.log(ctx, "password-reset", email, userAgent, ip, "fail", &desc, nil)
		}
		return err
	}

	err = s.dispatchPasswordResetEmail(ctx, user)
	if err != nil {
		return err
	}

	desc := "Requested a password reset"
	logErr := s.log(ctx, "password-reset", user.Email, userAgent, ip, "success", &desc, &user.ID)
	if logErr != nil {
		return logErr
	}

	return nil
}

func (s *AuthService) resolvePasswordResetToken(ctx context.Context, tx *gorm.DB, tokenValue string) (*models.User, error) {
	token, err := s.userRepo.FindTokenByValue(ctx, tx, "password-reset", tokenValue)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidToken
		}
		return nil, err
	}
	if time.Since(token.CreatedAt) > passwordResetTTL {
		return nil, ErrInvalidToken
	}

	raw, err := utils.UnwrapToken(token, "user_id")
	if err != nil {
		return nil, ErrInvalidToken
	}

	num, ok := raw.(json.Number)
	if !ok {
		return nil, ErrInvalidToken
	}
	userID, err := num.Int64()
	if err != nil {
		return nil, ErrInvalidToken
	}

	user, err := s.userRepo.FindUserByID(ctx, tx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidToken
		}
		return nil, err
	}

	return user, nil
}

func (s *AuthService) ValidatePasswordReset(ctx context.Context, tokenValue string) (string, error) {
	if _, err := s.resolvePasswordResetToken(ctx, nil, tokenValue); err != nil {
		return "", err
	}

	return tokenValue, nil
}

func (s *AuthService) ResetPassword(ctx context.Context, form models.ResetPasswordForm, userAgent, ip string) error {
	if form.Password != form.PasswordConfirmation {
		return ErrPasswordMismatch
	}

	password, passwordErr := utils.ValidatePasswordStrength(form.Password)
	if passwordErr != nil {
		return apperr.Wrap(apperr.Validation, passwordErr.Error(), passwordErr)
	}

	hashedPass, err := utils.HashAndSaltPassword(password)
	if err != nil {
		return err
	}

	tx, err := s.userRepo.BeginTx(ctx)
	if err != nil {
		return err
	}

	// The token, not the submitted email, decides whose password changes.
	user, err := s.resolvePasswordResetToken(ctx, tx, form.Token)
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	if !strings.EqualFold(user.Email, form.Email) {
		_ = tx.Rollback()
		s.logger.Warn("password reset rejected: email does not match token",
			zap.Int64("user_id", user.ID), zap.String("email", form.Email))
		return ErrInvalidToken
	}

	err = s.userRepo.UpdateUserPassword(ctx, tx, user.ID, hashedPass)
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := s.userRepo.DeleteTokenByData(ctx, tx, "password-reset", "user_id", user.ID); err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	if err := s.sessionStore.DeleteAllForUser(ctx, user.ID); err != nil {
		s.logger.Warn("password reset: old sessions not ended",
			zap.Int64("user_id", user.ID), zap.Error(err))
	}

	desc := "Reset password successfully"
	logErr := s.log(ctx, "password-reset", user.Email, userAgent, ip, "success", &desc, &user.ID)
	if logErr != nil {
		return logErr
	}

	return nil
}
