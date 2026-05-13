# LinkRadar — Broken Link & Redirect Audit SaaS

A production-ready Go microservice platform for detecting 404s, 301s, and 302 redirects across any website. Designed to integrate with Shopify, BigCommerce, and other platforms.

## Architecture

```
linkradar/
├── services/
│   ├── gateway/        # API Gateway (port 8080) — routes + auth middleware
│   ├── auth/           # Auth Service (port 8081) — JWT login/register/API keys
│   ├── crawler/        # Crawler Service (port 8082) — async link crawling engine
│   └── reporter/       # Reporter Service (port 8083) — report generation + storage
├── shared/
│   ├── models/         # Shared structs (User, Scan, LinkResult, etc.)
│   └── middleware/     # JWT middleware, rate limiting, CORS
├── docker-compose.yml
└── frontend/           # React dashboard UI
```

## Microservices

| Service   | Port | Responsibility |
|-----------|------|----------------|
| Gateway   | 8080 | Route all traffic, enforce auth, rate limit |
| Auth      | 8081 | Register, login, JWT tokens, API key mgmt |
| Crawler   | 8082 | Crawl websites, detect 404/301/302 links |
| Reporter  | 8083 | Store results, generate reports, export CSV |

## Quick Start

```bash
# Start all services
docker-compose up --build

# Or run individually
cd services/auth && go run main.go
cd services/crawler && go run main.go
cd services/reporter && go run main.go
cd services/gateway && go run main.go
```

## Platform Integration

### Shopify App
Use your API key from the dashboard:
```
X-API-Key: lr_your_api_key_here
POST https://api.linkradar.io/v1/scans
{ "url": "https://your-store.myshopify.com", "platform": "shopify" }
```

### BigCommerce App
```
POST https://api.linkradar.io/v1/scans
{ "url": "https://your-store.mybigcommerce.com", "platform": "bigcommerce" }
```
