package config

type Config struct {
	Release                        bool            `mapstructure:"release"`
	FinanceAPIBaseURL              string          `mapstructure:"finance_api_base_url"`
	EncryptionKey                  string          `mapstructure:"encryption_key"`                    // base64 of 32 bytes; empty turns off features that store secrets
	ReceiptScanningWebhookSecret   string          `mapstructure:"receipt_scanning_webhook_secret"`   // the same as at the provider; empty turns off receipt scanning
	VehicleValuationsWebhookSecret string          `mapstructure:"vehicle_valuations_webhook_secret"` // the same as at the provider; empty turns off vehicle valuations
	WebClient                      WebClientConfig `mapstructure:"web_client"`
	Server                         ServerConfig    `mapstructure:"server"`
	Database                       DatabaseConfig  `mapstructure:"database"`
	Redis                          RedisConfig     `mapstructure:"redis"`
	Session                        SessionConfig   `mapstructure:"session"`
	CORS                           CorsConfig      `mapstructure:"cors"`
	Seed                           SeedConfig      `mapstructure:"seed"`
	Mailer                         MailerConfig    `mapstructure:"mailer"`
	Scheduler                      SchedulerConfig `mapstructure:"scheduler"`
	Otel                           OtelConfig      `mapstructure:"otel"`
	Queue                          QueueConfig     `mapstructure:"queue"`
}

type WebClientConfig struct {
	Domain string `mapstructure:"domain"`
	Port   string `mapstructure:"port"`
}

type ServerConfig struct {
	Host       string `mapstructure:"host"`
	Port       string `mapstructure:"port"`
	ReqTimeout int    `mapstructure:"request_timeout"`
}

type DatabaseConfig struct {
	Host     string `mapstructure:"host" validate:"required,hostname|ip"`
	Port     int    `mapstructure:"port" validate:"required"`
	DBName   string `mapstructure:"name" validate:"required"`
	User     string `mapstructure:"user" validate:"required"`
	Password string `mapstructure:"password" validate:"required"`
	MaxConns int    `mapstructure:"max_conns" validate:"min=1"`
}

type RedisConfig struct {
	Host     string `mapstructure:"host" validate:"required,hostname|ip"`
	Port     int    `mapstructure:"port" validate:"required"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

type SessionConfig struct {
	TTLHours           int `mapstructure:"ttl_hours" validate:"required,min=1"`
	RememberMeTTLHours int `mapstructure:"remember_me_ttl_hours" validate:"required,min=1"`
	MaxLifetimeHours   int `mapstructure:"max_lifetime_hours" validate:"required,min=1"`
}

type CorsConfig struct {
	AllowedOrigins   []string `mapstructure:"allowed_origins"`
	WildcardSuffixes []string `mapstructure:"wildcard_suffixes"`
	AllowedSchemes   []string `mapstructure:"allowed_schemes"`
}

type SeedConfig struct {
	SuperAdminEmail    string         `mapstructure:"super_admin_email" validate:"required"`
	SuperAdminPassword string         `mapstructure:"super_admin_password"`
	MemberUserEmail    string         `mapstructure:"member_user_email"`
	MemberUserPassword string         `mapstructure:"member_user_password"`
	Bulk               BulkSeedConfig `mapstructure:"bulk"`
}

type BulkSeedConfig struct {
	Users       int    `mapstructure:"users"`
	Years       int    `mapstructure:"years"`
	TxnsPerUser int    `mapstructure:"txns_per_user"`
	EmailDomain string `mapstructure:"email_domain"`
	Password    string `mapstructure:"password"`
	Lean        bool   `mapstructure:"lean"`
	RandSeed    int64  `mapstructure:"rand_seed"`
}

type MailerConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Username string `mapstructure:"username"`
	Password string `mapstructure:"password"`
}

type SchedulerConfig struct {
	ImmediateJobs      []string `mapstructure:"immediate_jobs"`
	ConcurrentWorkers  int      `mapstructure:"concurrent_workers"`
	BalanceBatchSize   int      `mapstructure:"balance_batch_size"`
	ReconcileBatchSize int      `mapstructure:"reconcile_batch_size"`
}

type OtelConfig struct {
	OTLPEndpoint string `mapstructure:"otlp_endpoint"`
	ServiceName  string `mapstructure:"service_name"`
}

type QueueConfig struct {
	Workers          int `mapstructure:"workers"`
	SchedulerWorkers int `mapstructure:"scheduler_workers"`
	MaxAttempts      int `mapstructure:"max_attempts"`
	PollIntervalMs   int `mapstructure:"poll_interval_ms"`
	JobTimeoutSec    int `mapstructure:"job_timeout_sec"` // past this, a job is cancelled; River's rescuer requeues it.
}
