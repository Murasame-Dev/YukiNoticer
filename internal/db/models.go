package db

import "time"

type Route struct {
	ID               int64     `json:"id"`
	Code             string    `json:"code"`
	Name             *string   `json:"name"`
	Path             string    `json:"path"`
	Token            string    `json:"token"`
	VerifyToken      string    `json:"verify_token"`
	Users            []string  `json:"users"`
	Groups           []string  `json:"groups"`
	Domains          []string  `json:"domains"`
	DMView           bool      `json:"dmview"`
	RateLimit        *string   `json:"ratelimit"`
	Template         *string   `json:"template"`
	AllowedTemplates []string  `json:"allowed_templates"`
	ForceTemplate    bool      `json:"force_template"`
	SendAsImage      bool      `json:"send_as_image"`
	ImageStyle       string    `json:"image_style"`
	TotalCalls       int64     `json:"total_calls"`
	FailedCalls      int64     `json:"failed_calls"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`

	// Extension fields stored in yn_route_extensions
	Enabled         bool     `json:"enabled"`
	Description     string   `json:"description"`
	Tags            []string `json:"tags"`
	OneBotConnIDs   []string `json:"onebot_conn_ids"`
	ExtraChannelIDs []string `json:"extra_channel_ids"`
	WorkspaceID     string   `json:"workspace_id"`
	HMACSecret      string   `json:"hmac_secret,omitempty"`
	HasHMACSecret   bool     `json:"has_hmac_secret"`
}

const (
	JobStatusPending    = "pending"
	JobStatusProcessing = "processing"
	JobStatusSucceeded  = "succeeded"
	JobStatusDeadLetter = "dead_letter"
)

type DeliveryJob struct {
	ID              int64     `json:"id"`
	RouteCode       string    `json:"route_code"`
	Payload         string    `json:"payload"`
	TemplateContent *string   `json:"template_content,omitempty"`
	ClientIP        string    `json:"client_ip"`
	Status          string    `json:"status"`
	Attempts        int       `json:"attempts"`
	MaxAttempts     int       `json:"max_attempts"`
	NextRunAt       time.Time `json:"next_run_at"`
	LastError       string    `json:"last_error"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type NotificationChannel struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"` // feishu | dingtalk | wecom | discord | telegram | bark | generic
	Enabled    bool      `json:"enabled"`
	WebhookURL string    `json:"webhook_url"`
	Secret     string    `json:"secret,omitempty"`
	HasSecret   bool      `json:"has_secret"`
	ExtraJSON   string    `json:"extra_json"`
	WorkspaceID string    `json:"workspace_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type MessageTemplate struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Content     string    `json:"content"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type AuditLog struct {
	ID        int64     `json:"id"`
	RouteCode string    `json:"route_code"`
	Payload   string    `json:"payload"`
	Status    string    `json:"status"`
	Message   *string   `json:"message"`
	ClientIP  *string   `json:"client_ip"`
	CalledAt  time.Time `json:"called_at"`
}

type FieldMap struct {
	ID          int64  `json:"id"`
	RawField    string `json:"raw_field"`
	MappedField string `json:"mapped_field"`
}

type BlackWord struct {
	ID        int64     `json:"id"`
	Word      string    `json:"word"`
	Mapped    string    `json:"mapped"`
	MatchType string    `json:"match_type"`
	CreatedAt time.Time `json:"created_at"`
}

type User struct {
	ID           string     `json:"id"`
	Username     string     `json:"username"`
	DisplayName  string     `json:"display_name"`
	Email        *string    `json:"email"`
	PasswordHash string     `json:"-"`
	Role         string     `json:"role"`
	Status       string     `json:"status"`
	Department   string     `json:"department"`
	LastActiveAt *time.Time `json:"last_active_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type Session struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"user_agent"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type PasskeyCredential struct {
	ID             string     `json:"id"` // Unpadded Base64URL credential ID
	UserID         string     `json:"user_id"`
	Name           string     `json:"name"`
	AAGUID         string     `json:"aaguid"`
	DeviceType     string     `json:"device_type"`
	BackedUp       bool       `json:"backed_up"`
	Transports     []string   `json:"transports"`
	SignCount      uint32     `json:"sign_count"`
	CredentialJSON string     `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
	LastUsedAt     *time.Time `json:"last_used_at"`
}

type OAuthProvider struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Kind            string    `json:"kind"` // github | google | oidc | custom
	Enabled         bool      `json:"enabled"`
	ClientID        string    `json:"client_id"`
	ClientSecret    string    `json:"-"`
	HasClientSecret bool      `json:"has_client_secret"`
	IssuerURL       string    `json:"issuer_url"`
	AuthURL         string    `json:"auth_url"`
	TokenURL        string    `json:"token_url"`
	UserInfoURL     string    `json:"userinfo_url"`
	RedirectURL     string    `json:"redirect_url"`
	Scopes          []string  `json:"scopes"`
	UsernameClaim   string    `json:"username_claim"`
	EmailClaim      string    `json:"email_claim"`
	AllowSignup     bool      `json:"allow_signup"`
	AutoLinkByEmail bool      `json:"auto_link_by_email"`
	DefaultRole     string    `json:"default_role"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type UserOAuthIdentity struct {
	ID         string    `json:"id"`
	UserID     string    `json:"user_id"`
	ProviderID string    `json:"provider_id"`
	Subject    string    `json:"subject"`
	Email      string    `json:"email"`
	Username   string    `json:"username"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type OneBotConnection struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Mode              string    `json:"mode"` // ws_server | ws_client | http_post
	Enabled           bool      `json:"enabled"`
	Endpoint          string    `json:"endpoint"`
	AccessToken       string    `json:"access_token"`
	Secret            string    `json:"secret"`
	SelfID            string    `json:"self_id"`
	HeartbeatInterval int       `json:"heartbeat_interval"`
	ReconnectInterval int       `json:"reconnect_interval"`
	IsDefault         bool      `json:"is_default"`
	WorkspaceID       string    `json:"workspace_id"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type Workspace struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	ItemCount   int64     `json:"item_count"`
	IsDefault   bool      `json:"is_default"`
	CreatedAt   time.Time `json:"created_at"`
}

type Wallpaper struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Source    string    `json:"source"` // builtin | upload | url
	URL       string    `json:"url"`
	Filename  *string   `json:"filename,omitempty"`
	SortOrder int       `json:"sort_order"`
	Builtin   bool      `json:"builtin"`
	CreatedAt time.Time `json:"created_at"`
}

type TrendPoint struct {
	Time    string `json:"time"`
	Total   int64  `json:"total"`
	Success int64  `json:"success"`
	Failed  int64  `json:"failed"`
}

type TopRouteStat struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	WorkspaceID string `json:"workspace_id"`
	TotalCalls  int64  `json:"total_calls"`
	FailedCalls int64  `json:"failed_calls"`
	Enabled     bool   `json:"enabled"`
}

type DashboardStats struct {
	RouteCount    int64          `json:"route_count"`
	EnabledRoutes int64          `json:"enabled_routes"`
	TotalCalls    int64          `json:"total_calls"`
	FailedCalls   int64          `json:"failed_calls"`
	SuccessRate   float64        `json:"success_rate"`
	Trend         []TrendPoint   `json:"trend"`
	TopRoutes     []TopRouteStat `json:"top_routes"`
	RecentLogs    []AuditLog     `json:"recent_logs"`
}
