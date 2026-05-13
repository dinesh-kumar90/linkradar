package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/linkradar/shared/middleware"
	"github.com/linkradar/shared/models"
	"golang.org/x/net/html"
)

var (
	db         *sql.DB
	chromePath string
)

// plan quotas per month
type planQuota struct {
	PerfPerMonth int
}

func quotaForPlan(plan string) planQuota {
	switch strings.ToLower(plan) {
	case "starter":
		return planQuota{PerfPerMonth: 10}
	case "pro":
		return planQuota{PerfPerMonth: 30}
	default:
		return planQuota{PerfPerMonth: 1}
	}
}

func monthPerfCount(userID string) int {
	var count int
	_ = db.QueryRow(
		`SELECT COUNT(*) FROM perf_scans WHERE user_id=$1 AND created_at >= date_trunc('month', now())`,
		userID,
	).Scan(&count)
	return count
}

type createScanRequest struct {
	URL      string `json:"url"`
	MaxDepth int    `json:"max_depth"`
	MaxPages int    `json:"max_pages"`
	Strategy string `json:"strategy"` // mobile | desktop
}

func main() {
	port := getEnv("LIGHTHOUSE_PORT", "8085")
	chromePath = getEnv("CHROME_PATH", "/usr/bin/chromium-browser")
	jwtSecret := getEnv("JWT_SECRET", "change-me-in-production-please")

	if err := initDB(); err != nil {
		log.Fatalf("db init failed: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("POST /v1/perf/scans", middleware.JWTMiddleware(jwtSecret)(http.HandlerFunc(handleCreateScan)))
	mux.Handle("GET /v1/perf/scans", middleware.JWTMiddleware(jwtSecret)(http.HandlerFunc(handleListScans)))
	mux.Handle("GET /v1/perf/scans/{id}", middleware.JWTMiddleware(jwtSecret)(http.HandlerFunc(handleGetScan)))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, models.OK(map[string]string{"status": "ok"}))
	})

	addr := ":" + port
	log.Printf("Lighthouse service listening on %s", addr)
	log.Printf("   chrome path: %s", chromePath)
	log.Fatal(http.ListenAndServe(addr, middleware.JSONContentType(mux)))
}

// ─────────────────────────────────────────
// Handlers
// ─────────────────────────────────────────

func handleCreateScan(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)
	plan, _ := r.Context().Value(middleware.UserPlanKey).(string)

	var req createScanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.Err("invalid request body"))
		return
	}

	target := strings.TrimSpace(req.URL)
	if target == "" {
		writeJSON(w, http.StatusBadRequest, models.Err("url is required"))
		return
	}
	parsed, err := url.Parse(target)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		writeJSON(w, http.StatusBadRequest, models.Err("url must include http/https and host"))
		return
	}

	// sane defaults and safety caps
	if req.MaxDepth <= 0 {
		req.MaxDepth = 2
	} else if req.MaxDepth > 4 {
		req.MaxDepth = 4
	}
	if req.MaxPages <= 0 {
		req.MaxPages = 10
	} else if req.MaxPages > 50 {
		req.MaxPages = 50
	}

	strategy := strings.ToLower(strings.TrimSpace(req.Strategy))
	if strategy != "desktop" {
		strategy = "mobile"
	}

	quota := quotaForPlan(plan)
	current := monthPerfCount(userID)
	if quota.PerfPerMonth > 0 && current >= quota.PerfPerMonth {
		writeJSON(w, http.StatusPaymentRequired, models.Err(fmt.Sprintf("plan limit reached: %d performance reports/month", quota.PerfPerMonth)))
		return
	}

	scanID := uuid.New().String()
	now := time.Now().UTC()
	_, err = db.Exec(`INSERT INTO perf_scans (id, user_id, base_url, status, max_depth, max_pages, total_pages, strategy, created_at)
        VALUES ($1,$2,$3,$4,$5,$6,0,$7,$8)`,
		scanID, userID, parsed.String(), models.PerfStatusPending, req.MaxDepth, req.MaxPages, strategy, now,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to create scan"))
		return
	}

	go runScan(scanID, parsed, req.MaxDepth, req.MaxPages, strategy)

	writeJSON(w, http.StatusAccepted, models.OK(map[string]interface{}{
		"scan_id":   scanID,
		"status":    models.PerfStatusPending,
		"base_url":  parsed.String(),
		"max_depth": req.MaxDepth,
		"max_pages": req.MaxPages,
		"strategy":  strategy,
	}))
}

func handleGetScan(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)
	scanID := r.PathValue("id")

	scan := models.PerfScan{}
	err := db.QueryRow(`SELECT id, user_id, base_url, status, max_depth, max_pages, total_pages, strategy, error, started_at, finished_at, created_at
        FROM perf_scans WHERE id=$1 AND user_id=$2`, scanID, userID).
		Scan(&scan.ID, &scan.UserID, &scan.BaseURL, &scan.Status, &scan.MaxDepth, &scan.MaxPages, &scan.TotalPages,
			&scan.Strategy, &scan.Error, &scan.StartedAt, &scan.FinishedAt, &scan.CreatedAt)
	if err != nil {
		writeJSON(w, http.StatusNotFound, models.Err("scan not found"))
		return
	}

	rows, err := db.Query(`SELECT id, scan_id, url, lcp_ms, speed_index_ms, total_byte_weight, network_requests, runtime_ms, created_at
        FROM perf_results WHERE scan_id=$1 ORDER BY created_at`, scanID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to load results"))
		return
	}
	defer rows.Close()

	results := []models.PerfResult{}
	for rows.Next() {
		r := models.PerfResult{}
		rows.Scan(&r.ID, &r.ScanID, &r.URL, &r.LCPMs, &r.SpeedIndexMs, &r.TotalByteWeight, &r.NetworkRequests, &r.RuntimeMs, &r.CreatedAt)
		results = append(results, r)
	}

	writeJSON(w, http.StatusOK, models.OK(models.PerfScanSummary{Scan: scan, Results: results}))
}

func handleListScans(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)

	rows, err := db.Query(`SELECT id, user_id, base_url, status, max_depth, max_pages, total_pages, strategy, error, started_at, finished_at, created_at
        FROM perf_scans WHERE user_id=$1 ORDER BY created_at DESC LIMIT 200`, userID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to load scans"))
		return
	}
	defer rows.Close()

	list := []models.PerfScan{}
	for rows.Next() {
		s := models.PerfScan{}
		rows.Scan(&s.ID, &s.UserID, &s.BaseURL, &s.Status, &s.MaxDepth, &s.MaxPages, &s.TotalPages, &s.Strategy, &s.Error, &s.StartedAt, &s.FinishedAt, &s.CreatedAt)
		list = append(list, s)
	}
	writeJSON(w, http.StatusOK, models.OK(list))
}

// ─────────────────────────────────────────
// Scan Engine
// ─────────────────────────────────────────

func runScan(scanID string, base *url.URL, maxDepth, maxPages int, strategy string) {
	start := time.Now().UTC()
	_, _ = db.Exec(`UPDATE perf_scans SET status=$1, started_at=$2 WHERE id=$3`, models.PerfStatusRunning, start, scanID)

	pages, err := crawlSite(base, maxDepth, maxPages)
	if err != nil || len(pages) == 0 {
		markFailed(scanID, fmt.Sprintf("crawl failed: %v", err))
		return
	}

	type pageErr struct {
		url string
		err error
	}

	errs := []pageErr{}
	inserted := 0

	for _, pageURL := range pages {
		res, lErr := runLighthouse(pageURL, strategy)
		if lErr != nil {
			errs = append(errs, pageErr{url: pageURL, err: lErr})
			continue
		}
		_, dbErr := db.Exec(`INSERT INTO perf_results (id, scan_id, url, lcp_ms, speed_index_ms, total_byte_weight, network_requests, runtime_ms)
            VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			uuid.New().String(), scanID, res.URL, res.LCPMs, res.SpeedIndexMs, res.TotalByteWeight, res.NetworkRequests, res.RuntimeMs,
		)
		if dbErr != nil {
			errs = append(errs, pageErr{url: pageURL, err: dbErr})
			continue
		}
		inserted++
	}

	finished := time.Now().UTC()
	status := models.PerfStatusCompleted
	errMsg := ""

	if inserted == 0 {
		status = models.PerfStatusFailed
		if len(errs) > 0 {
			errMsg = errs[0].err.Error()
		} else {
			errMsg = "no pages processed"
		}
	} else if len(errs) > 0 {
		status = models.PerfStatusCompleted
		errMsg = fmt.Sprintf("completed with %d/%d failures", len(errs), len(pages))
	}

	_, _ = db.Exec(`UPDATE perf_scans SET status=$1, total_pages=$2, error=$3, finished_at=$4 WHERE id=$5`,
		status, len(pages), errMsg, finished, scanID)
}

func crawlSite(base *url.URL, maxDepth, maxPages int) ([]string, error) {
	type job struct {
		u     *url.URL
		depth int
	}

	client := &http.Client{Timeout: 10 * time.Second}
	queue := []job{{u: base, depth: 0}}
	seen := map[string]bool{}
	pages := []string{}

	for len(queue) > 0 && len(pages) < maxPages {
		j := queue[0]
		queue = queue[1:]

		normalized := normalizeURL(j.u)
		if seen[normalized] {
			continue
		}
		seen[normalized] = true
		pages = append(pages, normalized)

		if j.depth >= maxDepth {
			continue
		}

		req, _ := http.NewRequest(http.MethodGet, normalized, nil)
		req.Header.Set("User-Agent", "LinkRadar-Lighthouse/1.0")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 400 {
			resp.Body.Close()
			continue
		}

		doc, err := html.Parse(resp.Body)
		resp.Body.Close()
		if err != nil {
			continue
		}

		for _, href := range extractLinks(doc) {
			cand, err := base.Parse(strings.TrimSpace(href))
			if err != nil || cand.Host != base.Host {
				continue
			}
			cand.Fragment = ""
			normalizedChild := normalizeURL(cand)
			if !seen[normalizedChild] {
				queue = append(queue, job{u: cand, depth: j.depth + 1})
			}
			if len(queue)+len(pages) >= maxPages*2 {
				// keep a small buffer but avoid exploding queue
				break
			}
		}
	}

	return pages, nil
}

func normalizeURL(u *url.URL) string {
	clone := *u
	if clone.Scheme == "" {
		clone.Scheme = "https"
	}
	clone.Fragment = ""
	// drop default ports for stability
	if (clone.Scheme == "http" && clone.Port() == "80") || (clone.Scheme == "https" && clone.Port() == "443") {
		clone.Host = clone.Hostname()
	}
	// trim trailing slash but keep root
	if clone.Path != "/" && strings.HasSuffix(clone.Path, "/") {
		clone.Path = strings.TrimSuffix(clone.Path, "/")
	}
	return clone.String()
}

func extractLinks(n *html.Node) []string {
	links := []string{}
	var walker func(*html.Node)
	walker = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "a" {
			for _, attr := range node.Attr {
				if strings.ToLower(attr.Key) == "href" && attr.Val != "" {
					links = append(links, attr.Val)
				}
			}
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walker(c)
		}
	}
	walker(n)
	return links
}

// ─────────────────────────────────────────
// Lighthouse runner
// ─────────────────────────────────────────

func runLighthouse(target string, strategy string) (*models.PerfResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	var stdout, stderr bytes.Buffer
	chromeFlags := "--headless --no-sandbox --disable-dev-shm-usage"
	args := []string{
		target,
		"--output=json",
		"--output-path=stdout",
		"--quiet",
		"--no-update-notifier",
		fmt.Sprintf("--chrome-flags=%s", chromeFlags),
	}
	if strategy == "desktop" {
		args = append(args, "--preset=desktop")
	}

	cmd := exec.CommandContext(ctx, "lighthouse", args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Env = append(os.Environ(), fmt.Sprintf("CHROME_PATH=%s", chromePath))

	start := time.Now()
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("lighthouse failed: %v | %s", err, stderr.String())
	}
	runtimeMs := time.Since(start).Milliseconds()

	type auditVal struct {
		NumericValue float64 `json:"numericValue"`
	}
	var lhr struct {
		RequestedURL string              `json:"requestedUrl"`
		Audits       map[string]auditVal `json:"audits"`
	}

	if err := json.Unmarshal(stdout.Bytes(), &lhr); err != nil {
		return nil, fmt.Errorf("failed to parse lighthouse output: %v", err)
	}

	get := func(key string) float64 {
		if v, ok := lhr.Audits[key]; ok {
			return v.NumericValue
		}
		return 0
	}

	return &models.PerfResult{
		URL:             lhr.RequestedURL,
		LCPMs:           get("largest-contentful-paint"),
		SpeedIndexMs:    get("speed-index"),
		TotalByteWeight: get("total-byte-weight"),
		NetworkRequests: int(get("network-requests")),
		RuntimeMs:       runtimeMs,
	}, nil
}

// ─────────────────────────────────────────
// Persistence helpers
// ─────────────────────────────────────────

func initDB() error {
	dsn := getEnv("DATABASE_URL", "postgres://linkradar:secret@localhost:5432/linkradar?sslmode=disable")
	var err error
	db, err = sql.Open("postgres", dsn)
	if err != nil {
		return err
	}
	if err := db.Ping(); err != nil {
		return err
	}
	return runMigrations()
}

func runMigrations() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS perf_scans (
            id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
            user_id UUID NOT NULL,
            base_url TEXT NOT NULL,
            status TEXT NOT NULL DEFAULT 'pending',
            max_depth INT DEFAULT 2,
            max_pages INT DEFAULT 10,
            total_pages INT DEFAULT 0,
            strategy TEXT NOT NULL DEFAULT 'mobile',
            error TEXT,
            started_at TIMESTAMPTZ,
            finished_at TIMESTAMPTZ,
            created_at TIMESTAMPTZ DEFAULT NOW()
        )`,
		`CREATE TABLE IF NOT EXISTS perf_results (
            id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
            scan_id UUID REFERENCES perf_scans(id) ON DELETE CASCADE,
            url TEXT NOT NULL,
            lcp_ms DOUBLE PRECISION,
            speed_index_ms DOUBLE PRECISION,
            total_byte_weight DOUBLE PRECISION,
            network_requests INT,
            runtime_ms BIGINT,
            created_at TIMESTAMPTZ DEFAULT NOW()
        )`,
		`CREATE INDEX IF NOT EXISTS idx_perf_scan_user ON perf_scans(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_perf_results_scan ON perf_results(scan_id)`,
	}

	for _, q := range queries {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	log.Println("✅ Lighthouse service connected to database")
	return nil
}

func markFailed(scanID, message string) {
	_, _ = db.Exec(`UPDATE perf_scans SET status=$1, error=$2, finished_at=$3 WHERE id=$4`,
		models.PerfStatusFailed, message, time.Now().UTC(), scanID)
}

// ─────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}
