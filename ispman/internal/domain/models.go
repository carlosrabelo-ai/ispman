package domain

import "time"

const (
	RadiusModePlain  = "plain"
	RadiusModePrefix = "prefix"
	RadiusModeRealm  = "realm"
)

const (
	StatusActive   = "active"
	StatusBlocked  = "blocked"
	StatusCanceled = "canceled"
)

const (
	RoleViewer     = "viewer"
	RoleAttendant  = "attendant"
	RoleManager    = "manager"
	RoleAdmin      = "admin"
	RoleSuperAdmin = "superadmin"
)

// Provider represents a tenant ISP with dynamic branding and RADIUS identity rules.
type Provider struct {
	ID                 int64     `json:"id"`
	Slug               string    `json:"slug"`
	Name               string    `json:"name"`
	Domain             string    `json:"domain"`
	PanelHost          string    `json:"panel_host,omitempty"`
	RadiusUsernameMode string    `json:"radius_username_mode"`
	RadiusPrefix       string    `json:"radius_prefix"`
	RadiusRealm        string    `json:"radius_realm"`
	LogoURL            string    `json:"logo_url"`
	SupportPhone       string    `json:"support_phone"`
	DialPhone          string    `json:"dial_phone"`
	PrimaryDNS         string    `json:"primary_dns"`
	SecondaryDNS       string    `json:"secondary_dns"`
	SMTPHost           string    `json:"smtp_host"`
	POPHost            string    `json:"pop_host"`
	WebsiteURL         string    `json:"website_url"`
	DownloadsURL       string    `json:"downloads_url"`
	LegalName          string    `json:"legal_name"`
	Address            string    `json:"address"`
	ZipCode            string    `json:"zip_code"`
	ContactEmail       string    `json:"contact_email"`
	Active             bool      `json:"active"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// Plan represents a bandwidth/service plan belonging to a provider.
type Plan struct {
	ID           int64     `json:"id"`
	ProviderID   int64     `json:"provider_id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	RadiusGroup  string    `json:"radius_group"`
	DownloadKbps int       `json:"download_kbps"`
	UploadKbps   int       `json:"upload_kbps"`
	MonthlyPrice float64   `json:"monthly_price"`
	SyncRadius   bool      `json:"sync_radius"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Area represents a tower, building, or POP belonging to a provider.
type Area struct {
	ID         int64     `json:"id"`
	ProviderID int64     `json:"provider_id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// NAS represents a FreeRADIUS network access server row.
type NAS struct {
	ID          int     `json:"id"`
	NASName     string  `json:"nasname"`
	ShortName   string  `json:"shortname"`
	Type        string  `json:"type"`
	Ports       *int    `json:"ports,omitempty"`
	Secret      string  `json:"secret,omitempty"`
	Server      string  `json:"server,omitempty"`
	Community   string  `json:"community,omitempty"`
	Description string  `json:"description,omitempty"`
	ProviderIDs []int64 `json:"provider_ids,omitempty"`
}

// PaymentMethod defines billing behavior for subscribers and reports.
type PaymentMethod struct {
	Code      string `json:"code"`
	Label     string `json:"label"`
	Category  string `json:"category"`
	IsPayer   bool   `json:"is_payer"`
	SortOrder int    `json:"sort_order"`
}

// Subscriber represents a customer account scoped to a provider.
type Subscriber struct {
	ID                  int64      `json:"id"`
	ProviderID          int64      `json:"provider_id"`
	Username            string     `json:"username"`
	RadiusUsername      string     `json:"radius_username"`
	PasswordPlain       string     `json:"password_plain,omitempty"`
	ContractNumber      string     `json:"contract_number"`
	PersonType          string     `json:"person_type"`
	Name                string     `json:"name"`
	Address1            string     `json:"address1"`
	Address2            string     `json:"address2"`
	Neighborhood        string     `json:"neighborhood"`
	ZipCode             string     `json:"zip_code"`
	City                string     `json:"city"`
	State               string     `json:"state"`
	Phone1              string     `json:"phone1"`
	Phone2              string     `json:"phone2"`
	Phone3              string     `json:"phone3"`
	Doc1                string     `json:"doc1"`
	Doc2                string     `json:"doc2"`
	StaticIP            string     `json:"static_ip"`
	AreaID              *int64     `json:"area_id,omitempty"`
	AreaName            string     `json:"area_name,omitempty"`
	PlanID              *int64     `json:"plan_id,omitempty"`
	PlanCode            string     `json:"plan_code,omitempty"`
	PlanName            string     `json:"plan_name,omitempty"`
	PaymentMethodCode   string     `json:"payment_method_code"`
	PaymentMethodLabel  string     `json:"payment_method_label,omitempty"`
	PartnerSubscriberID *int64     `json:"partner_subscriber_id,omitempty"`
	PartnerName         string     `json:"partner_name,omitempty"`
	Status              string     `json:"status"`
	EnrolledAt          time.Time  `json:"enrolled_at"`
	BlockedAt           *time.Time `json:"blocked_at,omitempty"`
	CanceledAt          *time.Time `json:"canceled_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// Operator represents a dashboard/API user account.
type Operator struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	Name         string    `json:"name"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	ProviderID   *int64    `json:"provider_id,omitempty"`
	ProviderName string    `json:"provider_name,omitempty"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// OnlineSession represents an active session from FreeRADIUS radacct.
type OnlineSession struct {
	RadAcctID    int64     `json:"radacctid"`
	Username     string    `json:"username"`
	RadiusUser   string    `json:"radius_username"`
	SubscriberID int64     `json:"subscriber_id"`
	Subscriber   string    `json:"subscriber_name"`
	NASIPAddress string    `json:"nas_ip_address"`
	FramedIP     string    `json:"framed_ip_address"`
	CallingID    string    `json:"calling_station_id"`
	StartTime    time.Time `json:"acct_start_time"`
	SessionTime  int64     `json:"acct_session_time"`
	InputOctets  int64     `json:"acct_input_octets"`
	OutputOctets int64     `json:"acct_output_octets"`
}

// StaticIPEntry represents a Framed-IP-Address entry in radreply.
type StaticIPEntry struct {
	SubscriberID   int64  `json:"subscriber_id"`
	Username       string `json:"username"`
	RadiusUsername string `json:"radius_username"`
	Name           string `json:"name"`
	Status         string `json:"status"`
	IP             string `json:"ip"`
}

// DashboardStats holds summary counts for a provider.
type DashboardStats struct {
	ActivePayers   int     `json:"active_payers"`
	ActiveTotal    int     `json:"active_total"`
	BlockedCount   int     `json:"blocked_count"`
	CanceledCount  int     `json:"canceled_count"`
	OnlineCount    int     `json:"online_count"`
	MonthlyRevenue float64 `json:"monthly_revenue"`
}

// ReportRow represents a generic grouped aggregation row in reports.
type ReportRow struct {
	Key        string  `json:"key"`
	Label      string  `json:"label"`
	Count      int     `json:"count"`
	Extra      string  `json:"extra,omitempty"`
	TotalValue float64 `json:"total_value,omitempty"`
	FilterName string  `json:"filter_name,omitempty"`
	FilterVal  string  `json:"filter_val,omitempty"`
}

// ReportResult holds a full report dataset.
type ReportResult struct {
	Type        string      `json:"type"`
	Title       string      `json:"title"`
	Rows        []ReportRow `json:"rows"`
	TotalCount  int         `json:"total_count"`
	Average     float64     `json:"average,omitempty"`
	TotalValue  float64     `json:"total_value,omitempty"`
	HasValue    bool        `json:"has_value,omitempty"`
	HasAverage  bool        `json:"has_average,omitempty"`
	BlockedSum  int         `json:"blocked_sum,omitempty"`
	CanceledSum int         `json:"canceled_sum,omitempty"`
}
