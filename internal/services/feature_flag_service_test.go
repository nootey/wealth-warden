//go:build integration

package services_test

import (
	"testing"
	"wealth-warden/internal/models"
	"wealth-warden/internal/services"
	"wealth-warden/internal/tests"

	"github.com/stretchr/testify/suite"
)

const testFlag = "test_flag"

type FeatureFlagServiceTestSuite struct {
	tests.ServiceIntegrationSuite
}

func TestIntegrationFeatureFlagServiceSuite(t *testing.T) {
	suite.Run(t, new(FeatureFlagServiceTestSuite))
}

func (s *FeatureFlagServiceTestSuite) SetupTest() {
	s.ServiceIntegrationSuite.SetupTest()
	s.Require().NoError(s.TC.DB.Exec("INSERT INTO feature_flags (key) VALUES (?) ON CONFLICT DO NOTHING", testFlag).Error)
	s.setFlag(testFlag, models.FeatureFlagOff)
	s.setFlag(models.FeatureAllowSignups, models.FeatureFlagOn)
}

func (s *FeatureFlagServiceTestSuite) setFlag(key string, mode models.FeatureFlagMode, userIDs ...int64) {
	s.Require().NoError(s.TC.App.FeatureFlagService.UpdateFlag(s.Ctx, 1, key, models.FeatureFlagReq{Mode: mode, UserIDs: userIDs}))
}

func (s *FeatureFlagServiceTestSuite) insertUser(email string) int64 {
	user := models.User{Email: email, Password: "x", DisplayName: "flag user", RoleID: 1}
	s.Require().NoError(s.TC.DB.Create(&user).Error)
	return user.ID
}

func (s *FeatureFlagServiceTestSuite) flag(key string) models.FeatureFlag {
	flags, err := s.TC.App.FeatureFlagService.FetchAllFlags(s.Ctx)
	s.Require().NoError(err)
	for _, f := range flags {
		if f.Key == key {
			return f
		}
	}
	s.Require().Fail("flag not found", key)
	return models.FeatureFlag{}
}

func (s *FeatureFlagServiceTestSuite) TestIsEnabled_PerMode() {
	chosen := s.insertUser("flag.chosen@example.com")
	other := s.insertUser("flag.other@example.com")

	cases := []struct {
		mode                models.FeatureFlagMode
		chosen, other, anon bool
	}{
		{models.FeatureFlagOff, false, false, false},
		{models.FeatureFlagOn, true, true, true},
		{models.FeatureFlagUsers, true, false, false},
	}
	for _, tc := range cases {
		s.setFlag(testFlag, tc.mode, chosen)
		for userID, want := range map[int64]bool{chosen: tc.chosen, other: tc.other, 0: tc.anon} {
			got, err := s.TC.App.FeatureFlagService.IsEnabled(s.Ctx, testFlag, userID)
			s.Require().NoError(err)
			s.Equal(want, got, "mode %s, user %d", tc.mode, userID)
		}
	}

	got, err := s.TC.App.FeatureFlagService.IsEnabled(s.Ctx, "no_such_flag", chosen)
	s.Require().NoError(err)
	s.False(got)
}

func (s *FeatureFlagServiceTestSuite) TestGetCurrentUser_ListsEnabledFeatures() {
	chosen := s.insertUser("flag.current@example.com")
	other := s.insertUser("flag.current.other@example.com")
	s.setFlag(testFlag, models.FeatureFlagUsers, chosen)

	user, err := s.TC.App.AuthService.GetCurrentUser(s.Ctx, chosen)
	s.Require().NoError(err)
	s.Equal([]string{models.FeatureAllowSignups, testFlag}, user.Features)

	user, err = s.TC.App.AuthService.GetCurrentUser(s.Ctx, other)
	s.Require().NoError(err)
	s.Equal([]string{models.FeatureAllowSignups}, user.Features)
}

func (s *FeatureFlagServiceTestSuite) TestUpdateFlag_ReplacesUsersAndKeepsThemWhenOff() {
	first := s.insertUser("flag.first@example.com")
	second := s.insertUser("flag.second@example.com")

	s.setFlag(testFlag, models.FeatureFlagUsers, first, first)
	s.Equal([]models.UserLookup{{ID: first, Email: "flag.first@example.com"}}, s.flag(testFlag).Users)

	s.setFlag(testFlag, models.FeatureFlagOff, second)
	flag := s.flag(testFlag)
	s.Equal(models.FeatureFlagOff, flag.Mode)
	s.Equal([]models.UserLookup{{ID: second, Email: "flag.second@example.com"}}, flag.Users)

	s.setFlag(testFlag, models.FeatureFlagOff)
	s.Empty(s.flag(testFlag).Users)
}

func (s *FeatureFlagServiceTestSuite) TestUpdateFlag_Rejects() {
	svc := s.TC.App.FeatureFlagService

	err := svc.UpdateFlag(s.Ctx, 1, "no_such_flag", models.FeatureFlagReq{Mode: models.FeatureFlagOn})
	s.Require().ErrorIs(err, services.ErrFeatureFlagNotFound)

	err = svc.UpdateFlag(s.Ctx, 1, testFlag, models.FeatureFlagReq{Mode: models.FeatureFlagOn, UserIDs: []int64{999999}})
	s.Require().ErrorIs(err, services.ErrUnknownFlagUser)
	s.Equal(models.FeatureFlagOff, s.flag(testFlag).Mode)
}

func (s *FeatureFlagServiceTestSuite) TestSignUp_FollowsFlag() {
	signUp := func(email string) error {
		_, err := s.TC.App.AuthService.SignUp(s.Ctx, models.RegisterForm{
			AuthForm:             models.AuthForm{Email: email, Password: "SecurePassword123!"},
			DisplayName:          "Flag Signup",
			PasswordConfirmation: "SecurePassword123!",
		}, "test-agent", "127.0.0.1")
		return err
	}

	for _, mode := range []models.FeatureFlagMode{models.FeatureFlagOff, models.FeatureFlagUsers} {
		s.setFlag(models.FeatureAllowSignups, mode, 1)
		s.Require().ErrorIs(signUp("flag.signup@example.com"), services.ErrSignupsDisabled, string(mode))
	}

	s.setFlag(models.FeatureAllowSignups, models.FeatureFlagOn)
	s.NoError(signUp("flag.signup@example.com"))
}

func (s *FeatureFlagServiceTestSuite) TestProviderFeatures_AreOffByDefault() {
	s.Equal(models.FeatureFlagOff, s.flag(models.FeatureReceiptScanning).Mode)
	s.Equal(models.FeatureFlagOff, s.flag(models.FeatureVehicleValuations).Mode)
}
