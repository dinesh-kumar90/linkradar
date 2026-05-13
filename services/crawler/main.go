package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/linkradar/shared/middleware"
	"github.com/linkradar/shared/models"
	"golang.org/x/net/html"
)

var (
	db   *sql.DB
	port = getEnv("CRAWLER_PORT", "8082")
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// ─────────────────────────────────────────
// Plan limits
// ─────────────────────────────────────────

type planQuota struct {
	ScansPerMonth int
}

func quotaForPlan(plan string) planQuota {
	switch strings.ToLower(plan) {
	case "starter":
		return planQuota{ScansPerMonth: 10}
	case "pro":
		return planQuota{ScansPerMonth: 30}
	default:
		return planQuota{ScansPerMonth: 1}
	}
}

func monthScanCount(userID string) int {
	var count int
	_ = db.QueryRow(
		`SELECT COUNT(*) FROM scans WHERE user_id=$1 AND created_at >= date_trunc('month', now())`,
		userID,
	).Scan(&count)
	return count
}

// ─────────────────────────────────────────
// Database Setup
// ─────────────────────────────────────────

func initDB() {
	dsn := getEnv("DATABASE_URL", "postgres://linkradar:secret@localhost:5432/linkradar?sslmode=disable")
	var err error
	db, err = sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("DB connect failed: %v", err)
	}
	runMigrations()
	log.Println("✅ Crawler service connected to database")
}

func runMigrations() {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS scans (
			id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id      UUID NOT NULL,
			url          TEXT NOT NULL,
			platform     TEXT NOT NULL DEFAULT 'web',
			status       TEXT NOT NULL DEFAULT 'pending',
			total_links  INT DEFAULT 0,
			links_404    INT DEFAULT 0,
			links_301    INT DEFAULT 0,
			links_302    INT DEFAULT 0,
			links_ok     INT DEFAULT 0,
			max_depth    INT DEFAULT 3,
			concurrency  INT DEFAULT 10,
			error        TEXT,
			started_at   TIMESTAMPTZ,
			finished_at  TIMESTAMPTZ,
			created_at   TIMESTAMPTZ DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS link_results (
			id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			scan_id          UUID REFERENCES scans(id) ON DELETE CASCADE,
			source_url       TEXT NOT NULL,
			dest_url         TEXT NOT NULL,
			status_code      INT NOT NULL,
			redirect_to      TEXT,
			link_text        TEXT,
			response_time_ms BIGINT NOT NULL DEFAULT 0,
			depth            INT NOT NULL DEFAULT 0,
			created_at       TIMESTAMPTZ DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_link_results_scan ON link_results(scan_id)`,
		`CREATE INDEX IF NOT EXISTS idx_link_results_status ON link_results(scan_id, status_code)`,
		`CREATE INDEX IF NOT EXISTS idx_scans_user ON scans(user_id)`,
	}
	for _, q := range queries {
		if _, err := db.Exec(q); err != nil {
			log.Printf("migration: %v", err)
		}
	}
}

// ─────────────────────────────────────────
// HTTP Client (no auto-redirect follow for 301/302 detection)
// ─────────────────────────────────────────

func noRedirectClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse // Don't follow redirects — we want to catch them
		},
	}
}

// ─────────────────────────────────────────
// Crawler Engine
// ─────────────────────────────────────────

type CrawlJob struct {
	URL   string
	Depth int
	From  string // source page URL
	Text  string // link anchor text
}

type CrawlerEngine struct {
	ScanID      string
	BaseURL     *url.URL
	MaxDepth    int
	Concurrency int
	Client      *http.Client
	Visited     map[string]bool
	mu          sync.Mutex
	Results     []models.LinkResult
	wg          sync.WaitGroup
	queue       chan CrawlJob
	ctx         context.Context
	cancel      context.CancelFunc
}

func NewCrawlerEngine(scanID, rawURL string, maxDepth, concurrency int) (*CrawlerEngine, error) {
	base, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	return &CrawlerEngine{
		ScanID:      scanID,
		BaseURL:     base,
		MaxDepth:    maxDepth,
		Concurrency: concurrency,
		Client:      noRedirectClient(),
		Visited:     make(map[string]bool),
		queue:       make(chan CrawlJob, 10000),
		ctx:         ctx,
		cancel:      cancel,
	}, nil
}

func (e *CrawlerEngine) Run() []models.LinkResult {
	defer e.cancel()

	// Seed with root URL
	e.queue <- CrawlJob{URL: e.BaseURL.String(), Depth: 0, From: "", Text: "ROOT"}

	// Start workers
	for i := 0; i < e.Concurrency; i++ {
		go e.worker()
	}

	// Drain queue (with idle detection)
	active := 0
	for {
		select {
		case job, ok := <-e.queue:
			if !ok {
				return e.Results
			}
			e.mu.Lock()
			if e.Visited[job.URL] {
				e.mu.Unlock()
				continue
			}
			e.Visited[job.URL] = true
			active++
			e.mu.Unlock()
			e.wg.Add(1)
			go func(j CrawlJob) {
				defer func() {
					e.wg.Done()
					e.mu.Lock()
					active--
					e.mu.Unlock()
				}()
				e.processJob(j)
			}(job)

		case <-e.ctx.Done():
			return e.Results
		default:
			e.mu.Lock()
			idle := active == 0 && len(e.queue) == 0
			e.mu.Unlock()
			if idle {
				e.wg.Wait()
				return e.Results
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
}

func (e *CrawlerEngine) worker() {
	// Workers are started as goroutines per job above
}

func (e *CrawlerEngine) processJob(job CrawlJob) {
	start := time.Now()

	req, err := http.NewRequestWithContext(e.ctx, "GET", job.URL, nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "LinkRadar-Bot/1.0 (+https://linkradar.io/bot)")

	resp, err := e.Client.Do(req)
	if err != nil {
		// Record as error (treat as 0 status)
		e.saveResult(models.LinkResult{
			ID:           uuid.New().String(),
			ScanID:       e.ScanID,
			SourceURL:    job.From,
			DestURL:      job.URL,
			StatusCode:   0,
			LinkText:     job.Text,
			ResponseTime: time.Since(start).Milliseconds(),
			Depth:        job.Depth,
		})
		return
	}
	defer resp.Body.Close()

	elapsed := time.Since(start).Milliseconds()
	result := models.LinkResult{
		ID:           uuid.New().String(),
		ScanID:       e.ScanID,
		SourceURL:    job.From,
		DestURL:      job.URL,
		StatusCode:   resp.StatusCode,
		ResponseTime: elapsed,
		Depth:        job.Depth,
		LinkText:     job.Text,
	}

	// Capture redirect location for 3xx responses
	if resp.StatusCode == 301 || resp.StatusCode == 302 || resp.StatusCode == 307 || resp.StatusCode == 308 {
		result.RedirectTo = resp.Header.Get("Location")
	}

	e.saveResult(result)

	// Only follow internal links that returned 200 and haven't exceeded max depth
	if resp.StatusCode == 200 && job.Depth < e.MaxDepth && e.isInternal(job.URL) {
		links := e.extractLinks(resp, job.URL)
		for _, link := range links {
			if !e.isInternal(link.URL) {
				continue // only crawl links that stay on the same domain
			}
			e.mu.Lock()
			alreadyVisited := e.Visited[link.URL]
			e.mu.Unlock()
			if !alreadyVisited {
				select {
				case e.queue <- CrawlJob{URL: link.URL, Depth: job.Depth + 1, From: job.URL, Text: link.Text}:
				default:
					// Queue full, skip
				}
			}
		}
	}
}

type linkInfo struct {
	URL  string
	Text string
}

func (e *CrawlerEngine) extractLinks(resp *http.Response, base string) []linkInfo {
	baseURL, _ := url.Parse(base)
	var links []linkInfo
	seen := map[string]bool{}

	doc, err := html.Parse(resp.Body)
	if err != nil {
		return links
	}

	var traverse func(*html.Node)
	traverse = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			href := ""
			text := ""
			for _, attr := range n.Attr {
				if attr.Key == "href" {
					href = attr.Val
				}
			}
			if n.FirstChild != nil {
				text = strings.TrimSpace(n.FirstChild.Data)
			}
			if href != "" && !strings.HasPrefix(href, "#") && !strings.HasPrefix(href, "mailto:") && !strings.HasPrefix(href, "tel:") {
				resolved := baseURL.ResolveReference(mustParse(href))
				clean := resolved.Scheme + "://" + resolved.Host + resolved.Path
				if resolved.RawQuery != "" {
					clean += "?" + resolved.RawQuery
				}
				if !seen[clean] {
					seen[clean] = true
					links = append(links, linkInfo{URL: clean, Text: text})
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}
	traverse(doc)
	return links
}

func (e *CrawlerEngine) isInternal(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return u.Hostname() == e.BaseURL.Hostname()
}

func (e *CrawlerEngine) saveResult(r models.LinkResult) {
	e.mu.Lock()
	e.Results = append(e.Results, r)
	e.mu.Unlock()
}

func mustParse(s string) *url.URL {
	u, _ := url.Parse(s)
	if u == nil {
		return &url.URL{}
	}
	return u
}

// ─────────────────────────────────────────
// Scan Handlers
// ─────────────────────────────────────────

func handleCreateScan(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)
	plan, _ := r.Context().Value(middleware.UserPlanKey).(string)

	var req models.CreateScanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.Err("invalid request body"))
		return
	}
	if req.URL == "" {
		writeJSON(w, http.StatusBadRequest, models.Err("url is required"))
		return
	}
	if req.MaxDepth <= 0 || req.MaxDepth > 10 {
		req.MaxDepth = 3
	}
	if req.Concurrency <= 0 || req.Concurrency > 50 {
		req.Concurrency = 10
	}

	quota := quotaForPlan(plan)
	current := monthScanCount(userID)
	if quota.ScansPerMonth > 0 && current >= quota.ScansPerMonth {
		writeJSON(w, http.StatusPaymentRequired, models.Err(fmt.Sprintf("plan limit reached: %d scans/month", quota.ScansPerMonth)))
		return
	}

	// Create scan record
	scan := models.Scan{}
	err := db.QueryRow(
		`INSERT INTO scans (user_id, url, platform, status, max_depth, concurrency)
		 VALUES ($1, $2, $3, 'pending', $4, $5)
		 RETURNING id, user_id, url, platform, status, max_depth, concurrency, created_at`,
		userID, req.URL, req.Platform, req.MaxDepth, req.Concurrency,
	).Scan(&scan.ID, &scan.UserID, &scan.URL, &scan.Platform, &scan.Status,
		&scan.MaxDepth, &scan.Concurrency, &scan.CreatedAt)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to create scan"))
		return
	}

	// Run crawl asynchronously
	go runCrawl(scan)

	writeJSON(w, http.StatusCreated, models.OK(scan))
}

func runCrawl(scan models.Scan) {
	now := time.Now()
	db.Exec(`UPDATE scans SET status='running', started_at=$1 WHERE id=$2`, now, scan.ID)

	engine, err := NewCrawlerEngine(scan.ID, scan.URL, scan.MaxDepth, scan.Concurrency)
	if err != nil {
		db.Exec(`UPDATE scans SET status='failed', error=$1 WHERE id=$2`, err.Error(), scan.ID)
		return
	}

	results := engine.Run()

	// Persist results
	total := len(results)
	counts := map[int]int{}
	for _, r := range results {
		counts[r.StatusCode]++
		db.Exec(
			`INSERT INTO link_results (id, scan_id, source_url, dest_url, status_code, redirect_to, link_text, response_time_ms, depth)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			r.ID, r.ScanID, r.SourceURL, r.DestURL, r.StatusCode,
			r.RedirectTo, r.LinkText, r.ResponseTime, r.Depth,
		)
	}

	finishedAt := time.Now()
	db.Exec(
		`UPDATE scans SET status='completed', finished_at=$1, total_links=$2,
		 links_404=$3, links_301=$4, links_302=$5, links_ok=$6 WHERE id=$7`,
		finishedAt, total, counts[404], counts[301], counts[302], counts[200], scan.ID,
	)
	log.Printf("✅ Scan %s completed: %d links checked", scan.ID, total)
}

func handleGetScan(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)
	scanID := r.PathValue("id")

	scan := models.Scan{}
	err := db.QueryRow(
		`SELECT id, user_id, url, platform, status, total_links, links_404, links_301, links_302, links_ok,
		        max_depth, concurrency, error, started_at, finished_at, created_at
		 FROM scans WHERE id=$1 AND user_id=$2`, scanID, userID,
	).Scan(&scan.ID, &scan.UserID, &scan.URL, &scan.Platform, &scan.Status,
		&scan.TotalLinks, &scan.Links404, &scan.Links301, &scan.Links302, &scan.LinksOK,
		&scan.MaxDepth, &scan.Concurrency, &scan.Error, &scan.StartedAt, &scan.FinishedAt, &scan.CreatedAt)
	if err != nil {
		writeJSON(w, http.StatusNotFound, models.Err("scan not found"))
		return
	}
	writeJSON(w, http.StatusOK, models.OK(scan))
}

func handleListScans(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)

	rows, err := db.Query(
		`SELECT id, user_id, url, platform, status, total_links, links_404, links_301, links_302, links_ok,
		        max_depth, concurrency, error, started_at, finished_at, created_at
		 FROM scans WHERE user_id=$1 ORDER BY created_at DESC LIMIT 50`, userID,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to fetch scans"))
		return
	}
	defer rows.Close()

	scans := []models.Scan{}
	for rows.Next() {
		s := models.Scan{}
		rows.Scan(&s.ID, &s.UserID, &s.URL, &s.Platform, &s.Status,
			&s.TotalLinks, &s.Links404, &s.Links301, &s.Links302, &s.LinksOK,
			&s.MaxDepth, &s.Concurrency, &s.Error, &s.StartedAt, &s.FinishedAt, &s.CreatedAt)
		scans = append(scans, s)
	}
	writeJSON(w, http.StatusOK, models.OK(scans))
}

func handleGetScanResults(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)
	scanID := r.PathValue("id")

	// Verify ownership
	var ownerID string
	err := db.QueryRow(`SELECT user_id FROM scans WHERE id=$1`, scanID).Scan(&ownerID)
	if err != nil || ownerID != userID {
		writeJSON(w, http.StatusNotFound, models.Err("scan not found"))
		return
	}

	// Optional status filter: ?status=404 or ?status=301 or ?status=302
	statusFilter := r.URL.Query().Get("status")

	query := `SELECT id, scan_id, source_url, dest_url, status_code, redirect_to, link_text, response_time_ms, depth, created_at
	          FROM link_results WHERE scan_id=$1`
	args := []interface{}{scanID}

	if statusFilter != "" {
		query += ` AND status_code=$2`
		args = append(args, statusFilter)
	}
	query += ` ORDER BY status_code, dest_url LIMIT 5000`

	rows, err := db.Query(query, args...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to fetch results"))
		return
	}
	defer rows.Close()

	links := []models.LinkResult{}
	for rows.Next() {
		l := models.LinkResult{}
		rows.Scan(&l.ID, &l.ScanID, &l.SourceURL, &l.DestURL, &l.StatusCode,
			&l.RedirectTo, &l.LinkText, &l.ResponseTime, &l.Depth, &l.CreatedAt)
		links = append(links, l)
	}
	writeJSON(w, http.StatusOK, models.OK(links))
}

// ─────────────────────────────────────────
// Router & Main
// ─────────────────────────────────────────

func main() {
	initDB()

	jwtSecret := getEnv("JWT_SECRET", "change-me-in-production-please")
	authMW := middleware.JWTMiddleware(jwtSecret)

	mux := http.NewServeMux()
	mux.Handle("POST /v1/scans", authMW(http.HandlerFunc(handleCreateScan)))
	mux.Handle("GET /v1/scans", authMW(http.HandlerFunc(handleListScans)))
	mux.Handle("GET /v1/scans/{id}", authMW(http.HandlerFunc(handleGetScan)))
	mux.Handle("GET /v1/scans/{id}/results", authMW(http.HandlerFunc(handleGetScanResults)))

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "crawler"})
	})

	handler := middleware.CORSMiddleware(middleware.JSONContentType(mux))
	addr := fmt.Sprintf(":%s", port)
	log.Printf("🕷️  Crawler service listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, handler))
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
