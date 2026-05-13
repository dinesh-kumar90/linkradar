package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/linkradar/shared/middleware"
	"github.com/linkradar/shared/models"
)

var (
	authServiceURL       = getEnv("AUTH_SERVICE_URL", "http://localhost:8081")
	crawlerServiceURL    = getEnv("CRAWLER_SERVICE_URL", "http://localhost:8082")
	reporterServiceURL   = getEnv("REPORTER_SERVICE_URL", "http://localhost:8083")
	seoServiceURL        = getEnv("SEO_SERVICE_URL", "http://localhost:8084")
	lighthouseServiceURL = getEnv("LIGHTHOUSE_SERVICE_URL", "http://localhost:8085")
	port                 = getEnv("GATEWAY_PORT", "8080")
	jwtSecret            = getEnv("JWT_SECRET", "change-me-in-production-please")
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// ─────────────────────────────────────────
// Reverse Proxy
// ─────────────────────────────────────────

func newProxy(target string) *httputil.ReverseProxy {
	u, _ := url.Parse(target)
	proxy := httputil.NewSingleHostReverseProxy(u)
	proxy.ModifyResponse = func(resp *http.Response) error {
		resp.Header.Set("X-Powered-By", "LinkRadar-Gateway")
		return nil
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("proxy error for %s: %v", r.URL.Path, err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		json.NewEncoder(w).Encode(models.Err("upstream service unavailable"))
	}
	return proxy
}

// ─────────────────────────────────────────
// API Key Auth (calls auth service to validate)
// ─────────────────────────────────────────

func validateAPIKey(key string) (userID string, err error) {
	req, _ := http.NewRequest("POST", authServiceURL+"/v1/auth/validate-key", nil)
	req.Header.Set("X-API-Key", key)
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return "", fmt.Errorf("invalid API key")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var result struct {
		Data struct {
			UserID string `json:"user_id"`
		} `json:"data"`
	}
	json.Unmarshal(body, &result)
	return result.Data.UserID, nil
}

// ─────────────────────────────────────────
// Request Metrics
// ─────────────────────────────────────────

var (
	totalRequests  int64
	activeRequests int64
)

func metricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&totalRequests, 1)
		atomic.AddInt64(&activeRequests, 1)
		start := time.Now()
		defer func() {
			atomic.AddInt64(&activeRequests, -1)
			log.Printf("[%s] %s %s — %dms", r.Method, r.URL.Path,
				r.Header.Get("X-Forwarded-For"), time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(w, r)
	})
}

// ─────────────────────────────────────────
// Auth middleware that supports both JWT and API Key
// ─────────────────────────────────────────

func flexAuthMiddleware(next http.Handler) http.Handler {
	jwtMW := middleware.JWTMiddleware(jwtSecret)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// If API key present, validate it and inject a fake Authorization header
		if apiKey := r.Header.Get("X-API-Key"); apiKey != "" {
			userID, err := validateAPIKey(apiKey)
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(models.Err("invalid API key"))
				return
			}
			// Generate a short-lived JWT for this request so downstream services work normally
			token, _ := middleware.GenerateJWT(jwtSecret, userID, "api-key-user@platform", "pro")
			r.Header.Set("Authorization", "Bearer "+token)
		}
		jwtMW(next).ServeHTTP(w, r)
	})
}

// ─────────────────────────────────────────
// Route Handlers
// ─────────────────────────────────────────

func main() {
	authProxy := newProxy(authServiceURL)
	crawlerProxy := newProxy(crawlerServiceURL)
	reporterProxy := newProxy(reporterServiceURL)
	seoProxy := newProxy(seoServiceURL)
	lighthouseProxy := newProxy(lighthouseServiceURL)

	mux := http.NewServeMux()

	// ── Auth routes (public) ──
	mux.HandleFunc("/v1/auth/register", authProxy.ServeHTTP)
	mux.HandleFunc("/v1/auth/login", authProxy.ServeHTTP)

	// ── Auth routes (protected) ──
	mux.Handle("/v1/auth/me", flexAuthMiddleware(authProxy))
	mux.Handle("/v1/auth/api-keys", flexAuthMiddleware(authProxy))
	mux.Handle("/v1/auth/api-keys/", flexAuthMiddleware(authProxy))

	// ── Scan routes (protected) ──
	mux.Handle("/v1/scans", flexAuthMiddleware(crawlerProxy))
	mux.Handle("/v1/scans/", flexAuthMiddleware(crawlerProxy))

	// ── Report routes (protected) ──
	mux.Handle("/v1/reports/", flexAuthMiddleware(reporterProxy))
	mux.Handle("/v1/reports", flexAuthMiddleware(reporterProxy))

	// ── SEO routes (protected) ──
	mux.Handle("/v1/seo/analyze", flexAuthMiddleware(seoProxy))

	// ── Performance routes (protected) ──
	mux.Handle("/v1/perf/scans", flexAuthMiddleware(lighthouseProxy))
	mux.Handle("/v1/perf/scans/", flexAuthMiddleware(lighthouseProxy))

	// ── Health & metrics ──
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		services := checkUpstream(authServiceURL, crawlerServiceURL, reporterServiceURL, seoServiceURL, lighthouseServiceURL)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":          "ok",
			"service":         "gateway",
			"total_requests":  atomic.LoadInt64(&totalRequests),
			"active_requests": atomic.LoadInt64(&activeRequests),
			"upstreams":       services,
		})
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			writeJSON(w, http.StatusOK, map[string]string{
				"name":    "LinkRadar API",
				"version": "1.0.0",
				"docs":    "https://docs.linkradar.io",
			})
			return
		}
		http.NotFound(w, r)
	})

	handler := metricsMiddleware(
		middleware.CORSMiddleware(
			middleware.JSONContentType(mux),
		),
	)

	addr := fmt.Sprintf(":%s", port)
	log.Printf("🚀 API Gateway listening on %s", addr)
	log.Printf("   → Auth    : %s", authServiceURL)
	log.Printf("   → Crawler : %s", crawlerServiceURL)
	log.Printf("   → Reporter: %s", reporterServiceURL)
	log.Printf("   → SEO     : %s", seoServiceURL)
	log.Printf("   → Perf    : %s", lighthouseServiceURL)
	log.Fatal(http.ListenAndServe(addr, handler))
}

func checkUpstream(urls ...string) map[string]string {
	result := map[string]string{}
	client := &http.Client{Timeout: 2 * time.Second}
	for _, u := range urls {
		name := u[strings.LastIndex(u, ":")+1:]
		resp, err := client.Get(u + "/health")
		if err != nil || resp.StatusCode != 200 {
			result[name] = "down"
		} else {
			result[name] = "up"
		}
	}
	return result
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
