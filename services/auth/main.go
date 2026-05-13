package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/linkradar/shared/middleware"
	"github.com/linkradar/shared/models"
	"golang.org/x/crypto/bcrypt"

	"database/sql"
	_ "github.com/lib/pq"
)

var (
	db        *sql.DB
	jwtSecret = getEnv("JWT_SECRET", "change-me-in-production-please")
	port      = getEnv("AUTH_PORT", "8081")
)

type planInfo struct {
	Name        string
	ScanLimit   int
	ReportLimit int
}

func planDetails(plan string) planInfo {
	switch strings.ToLower(plan) {
	case "starter":
		return planInfo{Name: "starter", ScanLimit: 10, ReportLimit: 10}
	case "pro":
		return planInfo{Name: "pro", ScanLimit: 30, ReportLimit: 30}
	default:
		return planInfo{Name: "free", ScanLimit: 1, ReportLimit: 1}
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// ─────────────────────────────────────────
// Database Setup
// ─────────────────────────────────────────

func initDB() {
	dsn := getEnv("DATABASE_URL", "postgres://linkradar:secret@localhost:5432/linkradar?sslmode=disable")
	var err error
	db, err = sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	if err = db.Ping(); err != nil {
		log.Fatalf("failed to ping database: %v", err)
	}
	runMigrations()
	log.Println("✅ Auth service connected to database")
}

func runMigrations() {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			email        TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			plan         TEXT NOT NULL DEFAULT 'free',
			created_at   TIMESTAMPTZ DEFAULT NOW(),
			updated_at   TIMESTAMPTZ DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS api_keys (
			id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id    UUID REFERENCES users(id) ON DELETE CASCADE,
			key        TEXT UNIQUE NOT NULL,
			label      TEXT NOT NULL DEFAULT 'Default',
			platform   TEXT NOT NULL DEFAULT 'web',
			last_used  TIMESTAMPTZ,
			created_at TIMESTAMPTZ DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_api_keys_key ON api_keys(key)`,
		`CREATE INDEX IF NOT EXISTS idx_api_keys_user ON api_keys(user_id)`,
	}
	for _, q := range queries {
		if _, err := db.Exec(q); err != nil {
			log.Printf("migration warning: %v", err)
		}
	}
}

// ─────────────────────────────────────────
// Handlers
// ─────────────────────────────────────────

func handleRegister(w http.ResponseWriter, r *http.Request) {
	var req models.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.Err("invalid request body"))
		return
	}
	if req.Email == "" || req.Password == "" {
		writeJSON(w, http.StatusBadRequest, models.Err("email and password required"))
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to hash password"))
		return
	}

	user := models.User{}
	err = db.QueryRow(
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id, email, plan, created_at`,
		req.Email, string(hash),
	).Scan(&user.ID, &user.Email, &user.Plan, &user.CreatedAt)

	if err != nil {
		writeJSON(w, http.StatusConflict, models.Err("email already registered"))
		return
	}

	token, err := middleware.GenerateJWT(jwtSecret, user.ID, user.Email, user.Plan)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to generate token"))
		return
	}

	writeJSON(w, http.StatusCreated, models.OK(models.AuthResponse{Token: token, User: user}))
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	var req models.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.Err("invalid request body"))
		return
	}

	user := models.User{}
	err := db.QueryRow(
		`SELECT id, email, password_hash, plan, created_at FROM users WHERE email = $1`,
		req.Email,
	).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.Plan, &user.CreatedAt)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, models.Err("invalid email or password"))
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		writeJSON(w, http.StatusUnauthorized, models.Err("invalid email or password"))
		return
	}

	token, err := middleware.GenerateJWT(jwtSecret, user.ID, user.Email, user.Plan)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to generate token"))
		return
	}

	writeJSON(w, http.StatusOK, models.OK(models.AuthResponse{Token: token, User: user}))
}

func handleMe(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)
	user := models.User{}
	err := db.QueryRow(
		`SELECT id, email, plan, created_at FROM users WHERE id = $1`, userID,
	).Scan(&user.ID, &user.Email, &user.Plan, &user.CreatedAt)
	if err != nil {
		writeJSON(w, http.StatusNotFound, models.Err("user not found"))
		return
	}
	writeJSON(w, http.StatusOK, models.OK(user))
}

// ─────────────────────────────────────────
// Plan + Billing (Stripe)
// ─────────────────────────────────────────

type checkoutRequest struct {
	Plan       string `json:"plan"`
	SuccessURL string `json:"success_url"`
	CancelURL  string `json:"cancel_url"`
}

func handleCheckout(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)
	var req checkoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.Err("invalid request body"))
		return
	}

	targetPlan := strings.ToLower(strings.TrimSpace(req.Plan))
	if targetPlan != "starter" && targetPlan != "pro" {
		writeJSON(w, http.StatusBadRequest, models.Err("plan must be starter or pro"))
		return
	}

	secret := getEnv("STRIPE_SECRET", "")
	priceStarter := getEnv("STRIPE_PRICE_STARTER", "")
	pricePro := getEnv("STRIPE_PRICE_PRO", "")
	if secret == "" || priceStarter == "" || pricePro == "" {
		writeJSON(w, http.StatusInternalServerError, models.Err("stripe not configured"))
		return
	}

	priceID := priceStarter
	if targetPlan == "pro" {
		priceID = pricePro
	}

	successURL := req.SuccessURL
	if successURL == "" {
		successURL = "http://localhost:3000/plans?session_id={CHECKOUT_SESSION_ID}&plan=" + targetPlan
	}
	cancelURL := req.CancelURL
	if cancelURL == "" {
		cancelURL = successURL
	}

	checkoutURL, sessionID, err := createStripeCheckoutSession(secret, priceID, successURL, cancelURL)
	if err != nil {
		log.Printf("stripe checkout error for user %s: %v", userID, err)
		writeJSON(w, http.StatusBadGateway, models.Err("failed to create checkout session"))
		return
	}

	writeJSON(w, http.StatusOK, models.OK(map[string]string{
		"checkout_url": checkoutURL,
		"session_id":   sessionID,
		"plan":         targetPlan,
	}))
}

type confirmPlanRequest struct {
	Plan      string `json:"plan"`
	SessionID string `json:"session_id"`
}

func handleConfirmPlan(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)
	userEmail := r.Context().Value(middleware.UserEmailKey).(string)

	var req confirmPlanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.Err("invalid request body"))
		return
	}
	targetPlan := strings.ToLower(strings.TrimSpace(req.Plan))
	if targetPlan != "free" && targetPlan != "starter" && targetPlan != "pro" {
		writeJSON(w, http.StatusBadRequest, models.Err("invalid plan"))
		return
	}

	// Free plan doesn't need checkout verification
	if targetPlan != "free" {
		secret := getEnv("STRIPE_SECRET", "")
		if secret == "" {
			writeJSON(w, http.StatusInternalServerError, models.Err("stripe not configured"))
			return
		}
		if req.SessionID == "" {
			writeJSON(w, http.StatusBadRequest, models.Err("session_id required"))
			return
		}
		status, err := fetchStripeSessionStatus(secret, req.SessionID)
		if err != nil || status != "complete" {
			writeJSON(w, http.StatusPaymentRequired, models.Err("checkout not completed yet"))
			return
		}
	}

	user, err := updateUserPlan(userID, targetPlan)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to update plan"))
		return
	}

	token, err := middleware.GenerateJWT(jwtSecret, userID, userEmail, targetPlan)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to generate token"))
		return
	}

	writeJSON(w, http.StatusOK, models.OK(map[string]interface{}{
		"user":  user,
		"token": token,
	}))
}

func createStripeCheckoutSession(secret, price, successURL, cancelURL string) (string, string, error) {
	body := url.Values{}
	body.Set("mode", "payment")
	body.Set("success_url", successURL)
	body.Set("cancel_url", cancelURL)
	body.Set("line_items[0][price]", price)
	body.Set("line_items[0][quantity]", "1")

	req, _ := http.NewRequest("POST", "https://api.stripe.com/v1/checkout/sessions", strings.NewReader(body.Encode()))
	req.SetBasicAuth(secret, "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("stripe error: %s", string(b))
	}
	var out struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return "", "", err
	}
	return out.URL, out.ID, nil
}

func fetchStripeSessionStatus(secret, sessionID string) (string, error) {
	url := "https://api.stripe.com/v1/checkout/sessions/" + sessionID
	req, _ := http.NewRequest("GET", url, nil)
	req.SetBasicAuth(secret, "")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("stripe status %d: %s", resp.StatusCode, string(b))
	}
	var out struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return "", err
	}
	return out.Status, nil
}

func updateUserPlan(userID, plan string) (models.User, error) {
	user := models.User{}
	err := db.QueryRow(
		`UPDATE users SET plan=$1, updated_at=NOW() WHERE id=$2 RETURNING id, email, plan, created_at, updated_at`,
		plan, userID,
	).Scan(&user.ID, &user.Email, &user.Plan, &user.CreatedAt, &user.UpdatedAt)
	return user, err
}

// ─────────────────────────────────────────
// API Key Management
// ─────────────────────────────────────────

func handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)

	var body struct {
		Label    string `json:"label"`
		Platform string `json:"platform"`
	}
	json.NewDecoder(r.Body).Decode(&body)

	if body.Label == "" {
		body.Label = "Default"
	}
	if body.Platform == "" {
		body.Platform = "web"
	}

	// Generate a secure random API key with lr_ prefix
	raw := make([]byte, 32)
	rand.Read(raw)
	key := "lr_" + hex.EncodeToString(raw)

	apiKey := models.APIKey{}
	err := db.QueryRow(
		`INSERT INTO api_keys (user_id, key, label, platform) VALUES ($1, $2, $3, $4) RETURNING id, user_id, key, label, platform, created_at`,
		userID, key, body.Label, body.Platform,
	).Scan(&apiKey.ID, &apiKey.UserID, &apiKey.Key, &apiKey.Label, &apiKey.Platform, &apiKey.CreatedAt)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to create API key"))
		return
	}

	writeJSON(w, http.StatusCreated, models.OK(apiKey))
}

func handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)

	rows, err := db.Query(
		`SELECT id, user_id, key, label, platform, last_used, created_at FROM api_keys WHERE user_id = $1 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to fetch API keys"))
		return
	}
	defer rows.Close()

	keys := []models.APIKey{}
	for rows.Next() {
		k := models.APIKey{}
		rows.Scan(&k.ID, &k.UserID, &k.Key, &k.Label, &k.Platform, &k.LastUsed, &k.CreatedAt)
		// Mask the key after the first 8 chars
		if len(k.Key) > 8 {
			k.Key = k.Key[:8] + strings.Repeat("*", len(k.Key)-8)
		}
		keys = append(keys, k)
	}
	writeJSON(w, http.StatusOK, models.OK(keys))
}

func handleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)
	keyID := r.PathValue("id")

	result, err := db.Exec(
		`DELETE FROM api_keys WHERE id = $1 AND user_id = $2`, keyID, userID,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to delete key"))
		return
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		writeJSON(w, http.StatusNotFound, models.Err("API key not found"))
		return
	}
	writeJSON(w, http.StatusOK, models.OK(map[string]string{"message": "API key deleted"}))
}

// ValidateAPIKey is called internally by the gateway to validate API key auth
func handleValidateAPIKey(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("X-API-Key")
	if key == "" {
		writeJSON(w, http.StatusUnauthorized, models.Err("missing API key"))
		return
	}

	var userID, platform string
	err := db.QueryRow(
		`UPDATE api_keys SET last_used = $1 WHERE key = $2 RETURNING user_id, platform`,
		time.Now(), key,
	).Scan(&userID, &platform)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, models.Err("invalid API key"))
		return
	}

	writeJSON(w, http.StatusOK, models.OK(map[string]string{
		"user_id":  userID,
		"platform": platform,
	}))
}

// ─────────────────────────────────────────
// Router
// ─────────────────────────────────────────

func main() {
	initDB()

	mux := http.NewServeMux()
	authMW := middleware.JWTMiddleware(jwtSecret)

	// Public routes
	mux.HandleFunc("POST /v1/auth/register", handleRegister)
	mux.HandleFunc("POST /v1/auth/login", handleLogin)
	mux.HandleFunc("POST /v1/auth/validate-key", handleValidateAPIKey) // internal

	// Protected routes
	mux.Handle("GET /v1/auth/me", authMW(http.HandlerFunc(handleMe)))
	mux.Handle("POST /v1/auth/checkout", authMW(http.HandlerFunc(handleCheckout)))
	mux.Handle("POST /v1/auth/plan/confirm", authMW(http.HandlerFunc(handleConfirmPlan)))
	mux.Handle("POST /v1/auth/api-keys", authMW(http.HandlerFunc(handleCreateAPIKey)))
	mux.Handle("GET /v1/auth/api-keys", authMW(http.HandlerFunc(handleListAPIKeys)))
	mux.Handle("DELETE /v1/auth/api-keys/{id}", authMW(http.HandlerFunc(handleDeleteAPIKey)))

	// Health check
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "auth"})
	})

	handler := middleware.CORSMiddleware(middleware.JSONContentType(mux))
	addr := fmt.Sprintf(":%s", port)
	log.Printf("🔐 Auth service listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, handler))
}

// ─────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// Suppress unused import (strings used inline in key masking)
var _ = uuid.New
