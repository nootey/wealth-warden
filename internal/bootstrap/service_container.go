package bootstrap

import (
	"time"
	"wealth-warden/internal/config"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/repositories"
	"wealth-warden/internal/services"
	"wealth-warden/internal/sessions"
	"wealth-warden/internal/ws"
	"wealth-warden/pkg/authz"
	"wealth-warden/pkg/finance"
	"wealth-warden/pkg/mailer"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type ServiceContainer struct {
	Config                  *config.Config
	DB                      *gorm.DB
	SessionStore            *sessions.Store
	AuthzService            *authz.Service
	BackofficeService       *services.BackofficeService
	FeatureFlagService      *services.FeatureFlagService
	JobService              *services.JobService
	AuthService             *services.AuthService
	UserService             *services.UserService
	LoggingService          *services.LoggingService
	AccountService          *services.AccountService
	BalanceService          *services.BalanceService
	TransactionService      *services.TransactionService
	SettingsService         *services.SettingsService
	RoleService             *services.RolePermissionService
	ImportService           *services.ImportService
	ExportService           *services.ExportService
	InvestmentService       *services.InvestmentService
	NotesService            *services.NotesService
	RulesService            *services.RulesService
	AnalyticsService        *services.AnalyticsService
	SavingsService          *services.SavingsService
	NotificationService     *services.NotificationService
	NotifDispatcher         jobqueue.NotificationDispatcher
	ReceiptScanService      *services.ReceiptScanService
	VehicleValuationService *services.VehicleValuationService
	JobDispatcher           jobqueue.Dispatcher
	SessionsService         *services.SessionsService
	Hub                     *ws.Hub
}

func NewServiceContainer(cfg *config.Config, db *gorm.DB, rdb *redis.Client, logger *zap.Logger, jobDispatcher jobqueue.Dispatcher, jobManager jobqueue.JobManager, priceFetcher finance.PriceFetcher) (*ServiceContainer, error) {
	if priceFetcher == nil {
		var err error
		priceFetcher, err = finance.NewPriceFetchClient(cfg.FinanceAPIBaseURL, logger.Named("price_fetch"))
		if err != nil {
			logger.Warn("Failed to create price fetch client", zap.Error(err))
		}
	}

	// Initialize mailer
	mail := mailer.NewMailer(cfg, &mailer.MailConfig{From: cfg.Mailer.Username, FromName: "Wealth Warden Support"})

	// Initialize permission gating
	authzSvc := authz.NewService(db, 5*time.Minute)

	// Initialize session store
	sessionStore := sessions.NewStore(rdb, cfg.Session)

	// Initialize websocket hub
	hub := ws.NewHub(logger.Named("ws"))

	// Initialize repositories
	backOfficeRepo := repositories.NewBackofficeRepository(db)
	featureFlagRepo := repositories.NewFeatureFlagRepository(db)
	jobRepo := repositories.NewJobRepository(db)
	loggingRepo := repositories.NewLoggingRepository(db)
	userRepo := repositories.NewUserRepository(db)
	roleRepo := repositories.NewRolePermissionRepositoryRepository(db)
	accountRepo := repositories.NewAccountRepository(db)
	balanceRepo := repositories.NewBalanceRepository(db)
	transactionRepo := repositories.NewTransactionRepository(db)
	settingsRepo := repositories.NewSettingsRepository(db)
	importRepo := repositories.NewImportRepository(db)
	exportRepo := repositories.NewExportRepository(db)
	investmentRepo := repositories.NewInvestmentRepository(db)
	notesRepo := repositories.NewNotesRepository(db)
	rulesRepo := repositories.NewRulesRepository(db)
	analyticsRepo := repositories.NewAnalyticsRepository(db)
	savingsRepo := repositories.NewSavingsRepository(db)
	notificationRepo := repositories.NewNotificationRepository(db)
	receiptScanRepo := repositories.NewReceiptScanRepository(db)
	vehicleRepo := repositories.NewVehicleRepository(db)

	// Initialize services
	loggingService := services.NewLoggingService(loggingRepo)
	authService := services.NewAuthService(logger.Named("auth_srv"), userRepo, roleRepo, settingsRepo, featureFlagRepo, jobDispatcher, mail, sessionStore, cfg.Release)
	roleService := services.NewRolePermissionService(logger.Named("role_srv"), roleRepo, jobDispatcher, authzSvc)
	userService := services.NewUserService(logger.Named("user_srv"), userRepo, roleRepo, jobDispatcher, mail, sessionStore, authzSvc)
	accountService := services.NewAccountService(logger.Named("account_srv"), accountRepo, balanceRepo, transactionRepo, settingsRepo, savingsRepo, investmentRepo, vehicleRepo, jobDispatcher, priceFetcher)
	balanceService := services.NewBalanceService(logger.Named("balance_srv"), balanceRepo)
	transactionService := services.NewTransactionService(logger.Named("transaction_srv"), transactionRepo, accountRepo, balanceRepo, settingsRepo, savingsRepo, rulesRepo, jobDispatcher)
	settingsService := services.NewSettingsService(cfg, logger.Named("settings_srv"), settingsRepo, userRepo, accountRepo, jobDispatcher, sessionStore)
	importService := services.NewImportService(logger.Named("import_srv"), importRepo, transactionRepo, accountRepo, balanceRepo, investmentRepo, settingsRepo, rulesRepo, jobDispatcher, priceFetcher)
	exportService := services.NewExportService(logger.Named("export_srv"), exportRepo, transactionRepo, accountRepo, balanceRepo, settingsRepo, rulesRepo, jobDispatcher)
	investmentService := services.NewInvestmentService(logger.Named("investment_sev"), investmentRepo, accountRepo, balanceRepo, transactionRepo, settingsRepo, jobDispatcher, priceFetcher)
	notesService := services.NewNotesService(notesRepo, jobDispatcher)
	rulesService := services.NewRulesService(rulesRepo, transactionRepo, jobDispatcher)
	analyticsService := services.NewAnalyticsService(analyticsRepo, accountRepo, transactionRepo, settingsRepo, savingsRepo, investmentRepo, jobDispatcher)
	backOfficeService := services.NewBackofficeService(logger.Named("backoffice_srv"), jobDispatcher, backOfficeRepo, investmentService)
	featureFlagService := services.NewFeatureFlagService(featureFlagRepo, jobDispatcher)
	jobService := services.NewJobService(logger.Named("job_srv"), jobRepo, jobManager, jobDispatcher, hub)
	savingsService := services.NewSavingsService(savingsRepo, accountRepo, balanceRepo, jobDispatcher)
	notificationService := services.NewNotificationService(notificationRepo)
	notifDispatcher := jobqueue.NewNotificationDispatcher(jobDispatcher)
	receiptScanService := services.NewReceiptScanService(cfg, logger.Named("receipt_scan_srv"), receiptScanRepo, settingsRepo, accountRepo, balanceRepo, transactionRepo, rulesRepo, transactionService, jobDispatcher, hub)
	vehicleValuationService := services.NewVehicleValuationService(cfg, logger.Named("vehicle_valuation_srv"), vehicleRepo, accountRepo, balanceRepo, transactionRepo, savingsRepo, settingsRepo, featureFlagRepo, jobDispatcher, hub)
	sessionsService := services.NewSessionsService(sessionStore, hub)

	return &ServiceContainer{
		Config:                  cfg,
		DB:                      db,
		SessionStore:            sessionStore,
		BackofficeService:       backOfficeService,
		FeatureFlagService:      featureFlagService,
		JobService:              jobService,
		AuthzService:            authzSvc,
		AuthService:             authService,
		UserService:             userService,
		LoggingService:          loggingService,
		AccountService:          accountService,
		BalanceService:          balanceService,
		TransactionService:      transactionService,
		SettingsService:         settingsService,
		RoleService:             roleService,
		ImportService:           importService,
		ExportService:           exportService,
		InvestmentService:       investmentService,
		NotesService:            notesService,
		RulesService:            rulesService,
		AnalyticsService:        analyticsService,
		SavingsService:          savingsService,
		NotificationService:     notificationService,
		NotifDispatcher:         notifDispatcher,
		ReceiptScanService:      receiptScanService,
		VehicleValuationService: vehicleValuationService,
		JobDispatcher:           jobDispatcher,
		SessionsService:         sessionsService,
		Hub:                     hub,
	}, nil
}
