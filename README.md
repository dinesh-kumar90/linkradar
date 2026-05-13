# LinkRadar

LinkRadar is a SaaS-style website audit platform I built to help teams monitor technical website health from a single dashboard.

It combines:
- Link integrity audits (404, 301, 302, latency, crawl depth)
- SEO checks (metadata, structure, semantics)
- Lighthouse-based performance scans (LCP, speed index, request weight)

This project demonstrates end-to-end product engineering across backend architecture, data modeling, API design, async workloads, and frontend integration.

## Why I Built It

Website quality issues are often spread across multiple tools and reports. LinkRadar centralizes those checks in one API-first platform that supports both web dashboards and external integrations (such as e-commerce apps).

## Core Features

- Multi-tenant authentication with JWT and API keys
- Flexible auth at the gateway (`Bearer` JWT or `X-API-Key`)
- Async crawler that scans internal pages and stores link-level results
- Scan history, drill-down results, and CSV exports
- SEO analysis service with actionable checks
- Performance auditing service backed by Lighthouse + Chromium
- Plan/quota logic for usage control
- Dockerized local environment with Postgres + Redis + microservices

## System Architecture

```text
Client / Integrations
        |
        v
   API Gateway (:8080)
   - routing
   - CORS / rate limiting
   - auth orchestration
        |
        +--> Auth Service (:8081)
        +--> Crawler Service (:8082)
        +--> Reporter Service (:8083)
        +--> SEO Service (:8084)
        +--> Lighthouse Service (:8085)
```

### Service Responsibilities

| Service | Port | Responsibility |
|---|---:|---|
| Gateway | 8080 | Entry point, routing, auth enforcement, upstream health |
| Auth | 8081 | Register/login, JWT issuing, API key lifecycle, plan handling |
| Crawler | 8082 | Async crawl engine, link extraction, status classification |
| Reporter | 8083 | Report aggregation, stats endpoints, CSV export |
| SEO | 8084 | On-page SEO checks and report persistence |
| Lighthouse | 8085 | Performance scans and metric persistence |

## Tech Stack

- Backend: Go (`net/http`, service-per-domain architecture)
- Frontend: Next.js/React dashboard (`frontend/`)
- Data: PostgreSQL
- Cache/queue utility: Redis
- Containerization: Docker + Docker Compose
- Performance runtime: Lighthouse + Chromium

## Project Structure

```text
linkradar/
├── services/
│   ├── gateway/
│   ├── auth/
│   ├── crawler/
│   ├── reporter/
│   ├── seo/
│   └── lighthouse/
├── shared/
│   ├── middleware/
│   └── models/
├── frontend/
├── docker-compose.yml
└── INTEGRATIONS.md
```

## Local Setup

### Prerequisites

- Docker + Docker Compose
- Go 1.22+ (for running services without Docker)
- Node.js 18+ (for frontend local development)

### Run Everything with Docker

```bash
docker-compose up --build
```

### Service Endpoints

- Gateway: `http://localhost:8080`
- Auth: `http://localhost:8081`
- Crawler: `http://localhost:8082`
- Reporter: `http://localhost:8083`
- SEO: `http://localhost:8084`
- Lighthouse: `http://localhost:8085`
- Frontend: `http://localhost:3000`

## API Highlights

- `POST /v1/auth/register`
- `POST /v1/auth/login`
- `POST /v1/scans`
- `GET /v1/scans/{id}`
- `GET /v1/scans/{id}/results`
- `GET /v1/reports/{id}`
- `GET /v1/reports/{id}/csv`
- `POST /v1/seo/analyze`
- `POST /v1/perf/scans`

Detailed integration examples are documented in [`INTEGRATIONS.md`](./INTEGRATIONS.md).

## Portfolio Notes

If you are evaluating this project as part of my work, key things to notice:
- Clear service boundaries and shared contracts (`shared/models`)
- API-first design suitable for third-party integrations
- Background processing pattern for long-running scans
- Practical production concerns: auth layering, quotas, exports, health checks
- Full-stack delivery: backend platform plus usable frontend surface
