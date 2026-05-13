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
	"time"

	_ "github.com/lib/pq"
	"github.com/linkradar/shared/middleware"
	"github.com/linkradar/shared/models"
	"golang.org/x/net/html"
)

type analyzeRequest struct {
	URL string `json:"url"`
}

type checkResult struct {
	Name        string `json:"name"`
	Status      string `json:"status"`
	Details     string `json:"details"`
	Explanation string `json:"explanation"`
	Example     string `json:"example"`
}

var db *sql.DB

func main() {
	port := getEnv("SEO_PORT", "8084")
	jwtSecret := getEnv("JWT_SECRET", "change-me-in-production-please")

	if err := initDB(); err != nil {
		log.Fatalf("db init failed: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("POST /v1/seo/analyze", middleware.JWTMiddleware(jwtSecret)(http.HandlerFunc(handleAnalyze)))
	mux.Handle("GET /v1/seo/reports", middleware.JWTMiddleware(jwtSecret)(http.HandlerFunc(handleListReports)))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, models.OK(map[string]string{"status": "ok"}))
	})

	addr := ":" + port
	log.Printf("🧭 SEO service listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, middleware.JSONContentType(mux)))
}

func handleAnalyze(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)

	var req analyzeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.Err("invalid request body"))
		return
	}

	target := strings.TrimSpace(req.URL)
	if target == "" {
		writeJSON(w, http.StatusBadRequest, models.Err("url is required"))
		return
	}
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		writeJSON(w, http.StatusBadRequest, models.Err("url must include http/https and host"))
		return
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(u.String())
	if err != nil {
		saveReport(r.Context(), userID, target, "error", []checkResult{{Name: "fetch", Status: "fail", Details: err.Error(), Explanation: "Could not reach the page", Example: "Check DNS, SSL, or network"}})
		writeJSON(w, http.StatusBadGateway, models.Err("failed to fetch page"))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		saveReport(r.Context(), userID, target, "error", []checkResult{{Name: "http_status", Status: "fail", Details: fmt.Sprintf("status %d", resp.StatusCode), Explanation: "Non-OK response", Example: "Ensure the page responds with 200 OK"}})
		writeJSON(w, http.StatusBadGateway, models.Err(fmt.Sprintf("page returned status %d", resp.StatusCode)))
		return
	}

	doc, err := html.Parse(resp.Body)
	if err != nil {
		saveReport(r.Context(), userID, target, "error", []checkResult{{Name: "html_parse", Status: "fail", Details: "unable to parse HTML", Explanation: "HTML not well-formed", Example: "Validate markup with W3C validator"}})
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to parse HTML"))
		return
	}

	results := runChecks(doc)
	saveReport(r.Context(), userID, target, "ok", results)
	writeJSON(w, http.StatusOK, models.OK(map[string]interface{}{
		"url":     u.String(),
		"checks":  results,
		"checked": time.Now().UTC(),
	}))
}

func runChecks(doc *html.Node) []checkResult {
	var results []checkResult

	// Collect basic nodes
	title := findFirst(doc, "title")
	metaDesc := findMeta(doc, "description")
	metaViewport := findMeta(doc, "viewport")
	metaRobots := findMeta(doc, "robots")
	canonical := findLinkRel(doc, "canonical")
	htmlLang := findLang(doc)
	h1Count := countElements(doc, "h1")
	imgWithoutAlt := countImagesMissingAlt(doc)

	// Title
	if title == "" {
		results = append(results, checkResult{"Title tag", "fail", "Missing <title> element", "Search engines need a title for indexing and SERP display", "<title>Your concise page title</title>"})
	} else if l := len(title); l < 10 || l > 70 {
		results = append(results, checkResult{"Title tag", "warn", fmt.Sprintf("Length %d chars (recommended 10-70)", l), "Too short or too long can hurt CTR", "<title>Get 70% Faster – LinkRadar</title>"})
	} else {
		results = append(results, checkResult{"Title tag", "pass", fmt.Sprintf("Length %d chars", len(title)), "Good length for SERP display", ""})
	}

	// Meta description
	if metaDesc == "" {
		results = append(results, checkResult{"Meta description", "fail", "Missing meta description", "Meta description is shown in SERP snippets", `<meta name="description" content="Describe the page in ~150 characters">`})
	} else if l := len(metaDesc); l < 50 || l > 160 {
		results = append(results, checkResult{"Meta description", "warn", fmt.Sprintf("Length %d chars (recommended 50-160)", l), "Too short/long may truncate or look thin", ""})
	} else {
		results = append(results, checkResult{"Meta description", "pass", fmt.Sprintf("Length %d chars", len(metaDesc)), "Healthy snippet length", ""})
	}

	// H1 count
	if h1Count == 0 {
		results = append(results, checkResult{"H1 headings", "fail", "No <h1> found", "H1 conveys primary topic for accessibility and SEO", "<h1>Primary topic of the page</h1>"})
	} else if h1Count > 1 {
		results = append(results, checkResult{"H1 headings", "warn", fmt.Sprintf("%d <h1> tags found; recommended 1", h1Count), "Multiple H1s can dilute hierarchy", ""})
	} else {
		results = append(results, checkResult{"H1 headings", "pass", "Single <h1> present", "Good semantic structure", ""})
	}

	// Canonical
	if canonical == "" {
		results = append(results, checkResult{"Canonical link", "warn", "Missing <link rel=\"canonical\">", "Canonical prevents duplicate content issues", `<link rel="canonical" href="https://example.com/page">`})
	} else {
		results = append(results, checkResult{"Canonical link", "pass", canonical, "Canonical URL present", ""})
	}

	// Language
	if htmlLang == "" {
		results = append(results, checkResult{"Language", "warn", "<html lang> not set", "Screen readers and search engines use lang for locale", `<html lang="en">`})
	} else {
		results = append(results, checkResult{"Language", "pass", "lang=\"" + htmlLang + "\"", "Language declared", ""})
	}

	// Viewport
	if metaViewport == "" {
		results = append(results, checkResult{"Viewport", "warn", "Missing responsive viewport meta", "Necessary for mobile rendering", `<meta name="viewport" content="width=device-width, initial-scale=1">`})
	} else {
		results = append(results, checkResult{"Viewport", "pass", "Viewport meta present", "Responsive hint present", ""})
	}

	// Robots
	if strings.Contains(strings.ToLower(metaRobots), "noindex") {
		results = append(results, checkResult{"Robots", "warn", "Robots meta contains noindex", "Page may be excluded from search", `<meta name="robots" content="index,follow">`})
	} else {
		results = append(results, checkResult{"Robots", "pass", "Indexable", "Robots allow indexing", ""})
	}

	// Images alt
	if imgWithoutAlt > 0 {
		results = append(results, checkResult{"Images alt", "warn", fmt.Sprintf("%d images missing alt text", imgWithoutAlt), "Alt text is required for accessibility and image SEO", `<img src=\"...\" alt=\"Descriptive text\">`})
	} else {
		results = append(results, checkResult{"Images alt", "pass", "All images have alt text", "Good accessibility compliance", ""})
	}

	return results
}

// ── Persistence ──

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
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS seo_reports (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		user_id UUID NOT NULL,
		url TEXT NOT NULL,
		status TEXT NOT NULL,
		error TEXT,
		checks JSONB NOT NULL,
		created_at TIMESTAMPTZ DEFAULT NOW()
	)`)
	return err
}

func saveReport(ctx context.Context, userID, url, status string, checks []checkResult) {
	if db == nil {
		return
	}
	data, _ := json.Marshal(checks)
	_, _ = db.ExecContext(ctx, `INSERT INTO seo_reports (user_id, url, status, error, checks) VALUES ($1,$2,$3,$4,$5)`,
		userID, url, status, "", data)
}

func handleListReports(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(string)
	rows, err := db.QueryContext(r.Context(), `SELECT id, url, status, error, checks, created_at FROM seo_reports WHERE user_id=$1 ORDER BY created_at DESC LIMIT 50`, userID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.Err("failed to fetch reports"))
		return
	}
	defer rows.Close()
	type row struct {
		ID        string          `json:"id"`
		URL       string          `json:"url"`
		Status    string          `json:"status"`
		Error     string          `json:"error"`
		Checks    json.RawMessage `json:"checks"`
		CreatedAt time.Time       `json:"created_at"`
	}
	var list []row
	for rows.Next() {
		var r row
		rows.Scan(&r.ID, &r.URL, &r.Status, &r.Error, &r.Checks, &r.CreatedAt)
		list = append(list, r)
	}
	writeJSON(w, http.StatusOK, models.OK(list))
}

func findFirst(n *html.Node, tag string) string {
	if n.Type == html.ElementNode && n.Data == tag && n.FirstChild != nil {
		return strings.TrimSpace(n.FirstChild.Data)
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if val := findFirst(c, tag); val != "" {
			return val
		}
	}
	return ""
}

func findMeta(n *html.Node, name string) string {
	if n.Type == html.ElementNode && n.Data == "meta" {
		var metaName, content string
		for _, a := range n.Attr {
			if strings.EqualFold(a.Key, "name") || strings.EqualFold(a.Key, "property") {
				metaName = strings.ToLower(a.Val)
			}
			if strings.EqualFold(a.Key, "content") {
				content = a.Val
			}
		}
		if metaName == strings.ToLower(name) {
			return strings.TrimSpace(content)
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if val := findMeta(c, name); val != "" {
			return val
		}
	}
	return ""
}

func findLinkRel(n *html.Node, rel string) string {
	if n.Type == html.ElementNode && n.Data == "link" {
		var relVal, href string
		for _, a := range n.Attr {
			if strings.EqualFold(a.Key, "rel") {
				relVal = strings.ToLower(a.Val)
			}
			if strings.EqualFold(a.Key, "href") {
				href = a.Val
			}
		}
		if relVal == rel {
			return href
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if val := findLinkRel(c, rel); val != "" {
			return val
		}
	}
	return ""
}

func findLang(n *html.Node) string {
	if n.Type == html.ElementNode && n.Data == "html" {
		for _, a := range n.Attr {
			if strings.EqualFold(a.Key, "lang") {
				return strings.TrimSpace(a.Val)
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if val := findLang(c); val != "" {
			return val
		}
	}
	return ""
}

func countElements(n *html.Node, tag string) int {
	count := 0
	if n.Type == html.ElementNode && n.Data == tag {
		count++
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		count += countElements(c, tag)
	}
	return count
}

func countImagesMissingAlt(n *html.Node) int {
	count := 0
	if n.Type == html.ElementNode && n.Data == "img" {
		hasAlt := false
		for _, a := range n.Attr {
			if strings.EqualFold(a.Key, "alt") && strings.TrimSpace(a.Val) != "" {
				hasAlt = true
				break
			}
		}
		if !hasAlt {
			count++
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		count += countImagesMissingAlt(c)
	}
	return count
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
