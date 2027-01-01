//go:build integration

package services_test

import (
	"context"
	"testing"
	"wealth-warden/internal/config"
	"wealth-warden/internal/models"
	"wealth-warden/internal/services"
	"wealth-warden/internal/sessions"
	"wealth-warden/internal/tests"
	"wealth-warden/pkg/utils"

	"github.com/stretchr/testify/suite"
)

type SettingsServiceTestSuite struct {
	tests.ServiceIntegrationSuite
}

func TestIntegrationSettingsServiceSuite(t *testing.T) {
	suite.Run(t, new(SettingsServiceTestSuite))
}

func (s *SettingsServiceTestSuite) loginSuperAdmin() *models.User {
	cfg, err := config.LoadConfig()
	if err != nil {
		panic("Failed to load configuration: " + err.Error())
	}

	user, err := s.TC.App.AuthService.ValidateLogin(
		context.Background(),
		cfg.Seed.SuperAdminEmail,
		cfg.Seed.SuperAdminPassword,
		"test-agent",
		"127.0.0.1",
	)
	s.Require().NoError(err)
	s.Require().NotNil(user)
	return user
}

// Changing a user's own password must kill every other live session, or a
// stolen cookie survives the very action meant to revoke it.
func (s *SettingsServiceTestSuite) TestUpdateProfileSettings_PasswordChangeRevokesOtherSessions() {
	user := s.loginSuperAdmin()
	store := s.TC.App.SessionStore

	otherDevice, err := store.Create(s.Ctx, user.ID, false, "other-device", "10.0.0.5")
	s.Require().NoError(err)

	newPassword := "NewSecurePass123!"
	err = s.TC.App.SettingsService.UpdateProfileSettings(s.Ctx, user.ID, models.ProfileSettingsReq{
		DisplayName:          user.DisplayName,
		Email:                user.Email,
		EmailUpdated:         false,
		Password:             &newPassword,
		PasswordConfirmation: &newPassword,
	})
	s.Require().NoError(err)

	_, err = store.Validate(s.Ctx, otherDevice)
	s.Require().ErrorIs(err, sessions.ErrNotFound, "other session should have been revoked by the password change")

	// restore the seeded password so other tests/suites relying on it keep working;
	// written directly because the seed password fails the strength check
	hashed, err := utils.HashAndSaltPassword(s.TC.App.Config.Seed.SuperAdminPassword)
	s.Require().NoError(err)
	s.Require().NoError(s.TC.DB.Model(&models.User{}).Where("id = ?", user.ID).Update("password", hashed).Error)
}

// A display-name-only update must not disturb other active sessions.
func (s *SettingsServiceTestSuite) TestUpdateProfileSettings_NoPasswordChangeKeepsOtherSessions() {
	user := s.loginSuperAdmin()
	store := s.TC.App.SessionStore

	otherDevice, err := store.Create(s.Ctx, user.ID, false, "other-device", "10.0.0.5")
	s.Require().NoError(err)

	err = s.TC.App.SettingsService.UpdateProfileSettings(s.Ctx, user.ID, models.ProfileSettingsReq{
		DisplayName: user.DisplayName,
		Email:       user.Email,
	})
	s.Require().NoError(err)

	_, err = store.Validate(s.Ctx, otherDevice)
	s.NoError(err, "other session should survive a non-password profile update")
}

func (s *SettingsServiceTestSuite) TestUpdateProfileSettings_EmailTakenInOtherCase() {
	user := s.loginSuperAdmin()
	other := models.User{Email: "Settings.Taken@example.com", Password: "x", DisplayName: "other", RoleID: user.RoleID}
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Create(&other).Error)

	err := s.TC.App.SettingsService.UpdateProfileSettings(s.Ctx, user.ID, models.ProfileSettingsReq{
		DisplayName:  user.DisplayName,
		Email:        "settings.taken@example.com",
		EmailUpdated: true,
	})

	s.ErrorIs(err, services.ErrEmailTaken)
}

func (s *SettingsServiceTestSuite) TestUpdateGeneralSettings() {
	svc := s.TC.App.SettingsService

	s.Require().NoError(svc.UpdateGeneralSettings(s.Ctx, 1, models.GeneralSettingsReq{
		DefaultLocale:   "en",
		DefaultTZ:       "Europe/Ljubljana",
		MaxUserAccounts: 30,
	}))

	settings, err := svc.FetchGeneralSettings(s.Ctx)
	s.Require().NoError(err)
	s.Nil(settings.SupportEmail)
	s.Equal("Europe/Ljubljana", settings.DefaultTZ)
	s.Equal(30, settings.MaxUserAccounts)
}

func (s *SettingsServiceTestSuite) TestUpdateReceiptScanProvider() {
	svc := s.TC.App.SettingsService
	saved := func() *string {
		settings, err := svc.FetchGeneralSettings(s.Ctx)
		s.Require().NoError(err)
		s.Equal(models.ReceiptScanningProviderInvoicr, settings.ReceiptScanningProvider)
		return settings.ReceiptScanningProviderURL
	}

	s.Require().NoError(svc.UpdateReceiptScanProvider(s.Ctx, 1, models.ReceiptScanProviderReq{Provider: models.ReceiptScanningProviderInvoicr, URL: " http://localhost:8080/ "}))
	s.Equal("http://localhost:8080", utils.SafeString(saved()))

	for _, url := range []string{"ftp://invoicr", "invoicr:8080", "http://user:pass@invoicr"} {
		s.Require().Error(svc.UpdateReceiptScanProvider(s.Ctx, 1, models.ReceiptScanProviderReq{Provider: models.ReceiptScanningProviderInvoicr, URL: url}), url)
	}
	s.Equal("http://localhost:8080", utils.SafeString(saved()))

	s.Require().NoError(svc.UpdateReceiptScanProvider(s.Ctx, 1, models.ReceiptScanProviderReq{Provider: models.ReceiptScanningProviderInvoicr}))
	s.Nil(saved())
}
