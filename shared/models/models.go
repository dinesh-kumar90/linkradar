package models

import (
	"time"
)

// ─────────────────────────────────────────
// Auth Models
// ─────────────────────────────────────────

type User struct {
	ID           string    `json:"id" db:"id"`
	Email        string    `json:"email" db:"email"`
	PasswordHash string    `json:"-" db:"password_hash"`
	Plan         string    `json:"plan" db:"plan"` // free | pro | enterprise
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time `json:"updated_at" db:"updated_at"`
}

type APIKey struct {
	ID        string     `json:"id" db:"id"`
	UserID    string     `json:"user_id" db:"user_id"`
	Key       string     `json:"key" db:"key"`
	Label     string     `json:"label" db:"label"`
	Platform  string     `json:"platform" db:"platform"` // shopify | bigcommerce | web | custom
	LastUsed  *time.Time `json:"last_used" db:"last_used"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
}

type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=8"`
}

type RegisterRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=8"`
}

type AuthResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

// ─────────────────────────────────────────
// Scan / Crawler Models
// ─────────────────────────────────────────

type ScanStatus string

const (
	ScanStatusPending   ScanStatus = "pending"
	ScanStatusRunning   ScanStatus = "running"
	ScanStatusCompleted ScanStatus = "completed"
	ScanStatusFailed    ScanStatus = "failed"
)

type Scan struct {
	ID          string     `json:"id" db:"id"`
	UserID      string     `json:"user_id" db:"user_id"`
	URL         string     `json:"url" db:"url"`
	Platform    string     `json:"platform" db:"platform"` // shopify | bigcommerce | web
	Status      ScanStatus `json:"status" db:"status"`
	TotalLinks  int        `json:"total_links" db:"total_links"`
	Links404    int        `json:"links_404" db:"links_404"`
	Links301    int        `json:"links_301" db:"links_301"`
	Links302    int        `json:"links_302" db:"links_302"`
	LinksOK     int        `json:"links_ok" db:"links_ok"`
	MaxDepth    int        `json:"max_depth" db:"max_depth"`
	Concurrency int        `json:"concurrency" db:"concurrency"`
	Error       string     `json:"error,omitempty" db:"error"`
	StartedAt   *time.Time `json:"started_at" db:"started_at"`
	FinishedAt  *time.Time `json:"finished_at" db:"finished_at"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
}

type LinkResult struct {
	ID           string    `json:"id" db:"id"`
	ScanID       string    `json:"scan_id" db:"scan_id"`
	SourceURL    string    `json:"source_url" db:"source_url"`
	DestURL      string    `json:"dest_url" db:"dest_url"`
	StatusCode   int       `json:"status_code" db:"status_code"`
	RedirectTo   string    `json:"redirect_to,omitempty" db:"redirect_to"`
	LinkText     string    `json:"link_text,omitempty" db:"link_text"`
	ResponseTime int64     `json:"response_time_ms" db:"response_time_ms"`
	Depth        int       `json:"depth" db:"depth"`
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
}

type CreateScanRequest struct {
	URL         string `json:"url" validate:"required,url"`
	Platform    string `json:"platform"` // optional
	MaxDepth    int    `json:"max_depth"`
	Concurrency int    `json:"concurrency"`
}

type ScanSummary struct {
	Scan     Scan         `json:"scan"`
	Links    []LinkResult `json:"links"`
	ByStatus map[int]int  `json:"by_status"`
}

// ─────────────────────────────────────────
// Report Models
// ─────────────────────────────────────────

type Report struct {
	ID          string    `json:"id" db:"id"`
	ScanID      string    `json:"scan_id" db:"scan_id"`
	UserID      string    `json:"user_id" db:"user_id"`
	Format      string    `json:"format" db:"format"` // json | csv | pdf
	StoragePath string    `json:"storage_path" db:"storage_path"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
}

// ─────────────────────────────────────────
// Performance / Lighthouse Models
// ─────────────────────────────────────────

type PerfScanStatus string

const (
	PerfStatusPending   PerfScanStatus = "pending"
	PerfStatusRunning   PerfScanStatus = "running"
	PerfStatusCompleted PerfScanStatus = "completed"
	PerfStatusFailed    PerfScanStatus = "failed"
)

type PerfScan struct {
	ID         string         `json:"id" db:"id"`
	UserID     string         `json:"user_id" db:"user_id"`
	BaseURL    string         `json:"base_url" db:"base_url"`
	Status     PerfScanStatus `json:"status" db:"status"`
	MaxDepth   int            `json:"max_depth" db:"max_depth"`
	MaxPages   int            `json:"max_pages" db:"max_pages"`
	TotalPages int            `json:"total_pages" db:"total_pages"`
	Strategy   string         `json:"strategy" db:"strategy"`
	Error      string         `json:"error,omitempty" db:"error"`
	StartedAt  *time.Time     `json:"started_at" db:"started_at"`
	FinishedAt *time.Time     `json:"finished_at" db:"finished_at"`
	CreatedAt  time.Time      `json:"created_at" db:"created_at"`
}

type PerfResult struct {
	ID              string    `json:"id" db:"id"`
	ScanID          string    `json:"scan_id" db:"scan_id"`
	URL             string    `json:"url" db:"url"`
	LCPMs           float64   `json:"lcp_ms" db:"lcp_ms"`
	SpeedIndexMs    float64   `json:"speed_index_ms" db:"speed_index_ms"`
	TotalByteWeight float64   `json:"total_byte_weight" db:"total_byte_weight"`
	NetworkRequests int       `json:"network_requests" db:"network_requests"`
	RuntimeMs       int64     `json:"runtime_ms" db:"runtime_ms"`
	CreatedAt       time.Time `json:"created_at" db:"created_at"`
}

type PerfScanSummary struct {
	Scan    PerfScan     `json:"scan"`
	Results []PerfResult `json:"results"`
}

// ─────────────────────────────────────────
// API Response Wrappers
// ─────────────────────────────────────────

type APIResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
	Meta    *Meta       `json:"meta,omitempty"`
}

type Meta struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

func OK(data interface{}) APIResponse {
	return APIResponse{Success: true, Data: data}
}

func Err(msg string) APIResponse {
	return APIResponse{Success: false, Error: msg}
}
