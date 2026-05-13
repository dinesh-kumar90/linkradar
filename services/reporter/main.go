package main

import (
	"bytes"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"

	_ "github.com/lib/pq"
	"github.com/linkradar/shared/middleware"
	"github.com/linkradar/shared/models"
)

var (
	db           *sql.DB
	crawlerURL   = getEnv("CRAWLER_SERVICE_URL", "http://localhost:8082")
	port         = getEnv("REPORTER_PORT", "8083")
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func initDB() {
	dsn := getEnv("DATABASE_URL", "postgres://linkradar:secret@localhost:5432/linkradar?sslmode=disable")
	var err error
	db, err = sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("DB connect failed: %v", err)
	}
	log.Println("✅ Reporter service connected to database")
}

// ─────────────────────────────────────────
// Report: Full summary with stats
// ─────────────────────────────────────────

func handleGetReport(w http.ResponseWriter, r *http.Request) {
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

	// Load link results
	rows, err := db.Query(
		`SELECT id, scan_id, source_url, dest_url, status_code, redirect_to, link_text, response_time_ms, depth, created_at
		 FROM link_results WHERE scan_id=$1 ORDER BY status_code, dest_url LIMIT 5000`, scanID,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to load results"))
		return
	}
	defer rows.Close()

	links := []models.LinkResult{}
	byStatus := map[int]int{}
	for rows.Next() {
		l := models.LinkResult{}
		rows.Scan(&l.ID, &l.ScanID, &l.SourceURL, &l.DestURL, &l.StatusCode,
			&l.RedirectTo, &l.LinkText, &l.ResponseTime, &l.Depth, &l.CreatedAt)
		links = append(links, l)
		byStatus[l.StatusCode]++
	}

	summary := models.ScanSummary{
		Scan:     scan,
		Links:    links,
		ByStatus: byStatus,
	}

	writeJSON(w, http.StatusOK, models.OK(summary))
}

// ─────────────────────────────────────────
// Report: CSV Export
// ─────────────────────────────────────────

func handleExportCSV(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)
	scanID := r.PathValue("id")

	var ownerID, siteURL string
	err := db.QueryRow(`SELECT user_id, url FROM scans WHERE id=$1`, scanID).Scan(&ownerID, &siteURL)
	if err != nil || ownerID != userID {
		writeJSON(w, http.StatusNotFound, models.Err("scan not found"))
		return
	}

	rows, err := db.Query(
		`SELECT source_url, dest_url, status_code, redirect_to, link_text, response_time_ms, depth
		 FROM link_results WHERE scan_id=$1 ORDER BY status_code, dest_url`, scanID,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to load results"))
		return
	}
	defer rows.Close()

	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)

	// Header
	cw.Write([]string{
		"Source URL", "Destination URL", "Status Code", "Issue Type",
		"Redirect To", "Link Text", "Response Time (ms)", "Depth",
	})

	for rows.Next() {
		var sourceURL, destURL, redirectTo, linkText string
		var statusCode, depth int
		var responseTime int64
		rows.Scan(&sourceURL, &destURL, &statusCode, &redirectTo, &linkText, &responseTime, &depth)

		issueType := "OK"
		switch statusCode {
		case 404:
			issueType = "Not Found (404)"
		case 301:
			issueType = "Permanent Redirect (301)"
		case 302:
			issueType = "Temporary Redirect (302)"
		case 0:
			issueType = "Connection Error"
		}

		cw.Write([]string{
			sourceURL, destURL, strconv.Itoa(statusCode), issueType,
			redirectTo, linkText, strconv.FormatInt(responseTime, 10), strconv.Itoa(depth),
		})
	}
	cw.Flush()

	filename := fmt.Sprintf("linkradar-report-%s.csv", scanID[:8])
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Write(buf.Bytes())
}

// ─────────────────────────────────────────
// Report: Dashboard Stats (all scans)
// ─────────────────────────────────────────

func handleDashboardStats(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)

	var totalScans, totalLinks, total404, total301, total302 int
	db.QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(total_links),0), COALESCE(SUM(links_404),0),
		        COALESCE(SUM(links_301),0), COALESCE(SUM(links_302),0)
		 FROM scans WHERE user_id=$1 AND status='completed'`, userID,
	).Scan(&totalScans, &totalLinks, &total404, &total301, &total302)

	// Recent 7 scans for chart
	rows, _ := db.Query(
		`SELECT id, url, links_404, links_301, links_302, total_links, created_at
		 FROM scans WHERE user_id=$1 AND status='completed'
		 ORDER BY created_at DESC LIMIT 7`, userID,
	)
	defer rows.Close()
	type scanPoint struct {
		ID         string `json:"id"`
		URL        string `json:"url"`
		Links404   int    `json:"links_404"`
		Links301   int    `json:"links_301"`
		Links302   int    `json:"links_302"`
		TotalLinks int    `json:"total_links"`
		CreatedAt  string `json:"created_at"`
	}
	recent := []scanPoint{}
	for rows.Next() {
		sp := scanPoint{}
		rows.Scan(&sp.ID, &sp.URL, &sp.Links404, &sp.Links301, &sp.Links302, &sp.TotalLinks, &sp.CreatedAt)
		recent = append(recent, sp)
	}

	writeJSON(w, http.StatusOK, models.OK(map[string]interface{}{
		"total_scans":  totalScans,
		"total_links":  totalLinks,
		"total_404":    total404,
		"total_301":    total301,
		"total_302":    total302,
		"recent_scans": recent,
	}))
}

// ─────────────────────────────────────────
// Router & Main
// ─────────────────────────────────────────

func main() {
	initDB()

	jwtSecret := getEnv("JWT_SECRET", "change-me-in-production-please")
	authMW := middleware.JWTMiddleware(jwtSecret)

	mux := http.NewServeMux()
	mux.Handle("GET /v1/reports/{id}", authMW(http.HandlerFunc(handleGetReport)))
	mux.Handle("GET /v1/reports/{id}/csv", authMW(http.HandlerFunc(handleExportCSV)))
	mux.Handle("GET /v1/reports/stats", authMW(http.HandlerFunc(handleDashboardStats)))

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "reporter"})
	})

	handler := middleware.CORSMiddleware(middleware.JSONContentType(mux))
	addr := fmt.Sprintf(":%s", port)
	log.Printf("📊 Reporter service listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, handler))
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
