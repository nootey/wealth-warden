package http

import (
	"net/http"
	"wealth-warden/internal/bootstrap"
	httpHandlers "wealth-warden/internal/http/handlers"
	"wealth-warden/internal/middleware"
	"wealth-warden/internal/models"
	"wealth-warden/pkg/validators"

	"github.com/gin-gonic/gin"
)

const wsRoutePath = "/api/ws"

type RouteInitializerHTTP struct {
	Router    *gin.Engine
	Container *bootstrap.ServiceContainer
}

func NewRouteInitializerHTTP(r *gin.Engine, container *bootstrap.ServiceContainer) *RouteInitializerHTTP {
	return &RouteInitializerHTTP{
		Router:    r,
		Container: container,
	}
}

func (r *RouteInitializerHTTP) InitEndpoints(wm *middleware.WebClientMiddleware) {
	api := r.Router.Group("/api")

	r.Router.GET("/", rootHandler)
	r.initV1Routes(api, wm)
}

func (r *RouteInitializerHTTP) initV1Routes(_v1 *gin.RouterGroup, wm *middleware.WebClientMiddleware) {
	validator := validators.NewValidator()

	// Register handlers
	authHandler := httpHandlers.NewAuthHandler(r.Container.Config, wm, r.Container.AuthService, validator)
	backOfficeHandler := httpHandlers.NewBackofficeHandler(r.Container.BackofficeService, validator)
	featureFlagHandler := httpHandlers.NewFeatureFlagHandler(r.Container.FeatureFlagService, validator)
	jobHandler := httpHandlers.NewJobHandler(r.Container.JobService)
	userHandler := httpHandlers.NewUserHandler(r.Container.UserService, validator)
	loggingHandler := httpHandlers.NewLoggingHandler(r.Container.LoggingService)
	accountHandler := httpHandlers.NewAccountHandler(r.Container.AccountService, validator)
	transactionHandler := httpHandlers.NewTransactionHandler(r.Container.TransactionService, validator)
	settingsHandler := httpHandlers.NewSettingsHandler(r.Container.SettingsService, validator)
	roleHandler := httpHandlers.NewRolePermissionHandler(r.Container.RoleService, validator)
	importHandler := httpHandlers.NewImportHandler(r.Container.ImportService, validator)
	exportHandler := httpHandlers.NewExportHandler(r.Container.ExportService, validator)
	investmentHandler := httpHandlers.NewInvestmentHandler(r.Container.InvestmentService, validator)
	notesHandler := httpHandlers.NewNotesHandler(r.Container.NotesService, validator)
	rulesHandler := httpHandlers.NewRulesHandler(r.Container.RulesService, validator)
	analyticsHandler := httpHandlers.NewAnalyticsHandler(r.Container.AnalyticsService, validator)
	savingsHandler := httpHandlers.NewSavingsHandler(r.Container.SavingsService, validator)
	notificationHandler := httpHandlers.NewNotificationHandler(r.Container.NotificationService)
	websocketHandler := httpHandlers.NewWebsocketHandler(r.Container.Hub, r.Container.Config)
	receiptScanHandler := httpHandlers.NewReceiptScanHandler(r.Container.ReceiptScanService, validator)
	vehicleValuationHandler := httpHandlers.NewVehicleValuationHandler(r.Container.VehicleValuationService)
	sessionsHandler := httpHandlers.NewSessionsHandler(r.Container.SessionsService)

	// Register routes

	// Auth only routes
	authenticated := _v1.Group("",
		wm.WebClientAuthentication(),
	)

	// Auth + Permission gated routes
	protected := authenticated.Group("",
		middleware.InjectPerms(r.Container.AuthzService),
	)

	// Public routes
	public := _v1.Group("")
	{
		authHandler.PublicRoutes(public.Group("/auth"))
		userHandler.PublicRoutes(public.Group("/users"))
		receiptScanHandler.PublicRoutes(public.Group("/receipt-scans"))
		vehicleValuationHandler.PublicRoutes(public.Group("/vehicle-valuations"))
	}

	authHandler.Routes(authenticated.Group("/auth"))
	sessionsHandler.Routes(authenticated.Group("/auth/sessions"))
	websocketHandler.Routes(authenticated.Group("/ws"))
	backOfficeHandler.Routes(protected.Group("/backoffice"))
	featureFlagHandler.Routes(protected.Group("/backoffice/features"))
	jobHandler.Routes(protected.Group("/jobs"))
	accountHandler.Routes(protected.Group("/accounts"))
	analyticsHandler.Routes(protected.Group("/analytics"))
	exportHandler.Routes(protected.Group("/exports"))
	importHandler.Routes(protected.Group("/imports"))
	investmentHandler.Routes(protected.Group("/investments"))
	loggingHandler.Routes(protected.Group("/logs"))
	notesHandler.Routes(protected.Group("/notes"))
	rulesHandler.Routes(protected.Group("/rules"))
	roleHandler.Routes(protected.Group("/users/roles"))
	receiptScanHandler.Routes(protected.Group("/receipt-scans",
		middleware.RequireFeature(r.Container.FeatureFlagService, models.FeatureReceiptScanning),
	))
	vehicleValuationHandler.Routes(protected.Group("/vehicle-valuations",
		middleware.RequireFeature(r.Container.FeatureFlagService, models.FeatureVehicleValuations),
	))
	settingsHandler.Routes(protected.Group("/settings"))
	savingsHandler.Routes(protected.Group("/savings"))
	notificationHandler.Routes(protected.Group("/notifications"))
	transactionHandler.Routes(protected.Group("/transactions"))
	userHandler.Routes(protected.Group("/users"))
}

func rootHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"message": "Wealth Warden server is running!"})
}
