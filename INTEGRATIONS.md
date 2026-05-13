# LinkRadar Platform Integration Guide

## How the API Key Auth Works

All platform integrations authenticate using the `X-API-Key` header.
The Gateway validates the key against the Auth service, then forwards
the request to the appropriate microservice.

```
Your Shopify App
    │  X-API-Key: lr_abc123...
    ▼
API Gateway (:8080)
    │  validates key → gets user_id → generates short-lived JWT
    ▼
Crawler Service (:8082) → scans your site
    ▼
Reporter Service (:8083) → returns report
```

---

## Shopify App Integration

### 1. Create a Shopify App that calls LinkRadar on install

```javascript
// shopify-app/webhooks/app_installed.js
const LINKRADAR_API = process.env.LINKRADAR_API_URL;
const LINKRADAR_KEY = process.env.LINKRADAR_API_KEY;

export async function handleAppInstalled(shop) {
  // Trigger a scan of the merchant's store
  const response = await fetch(`${LINKRADAR_API}/v1/scans`, {
    method: 'POST',
    headers: {
      'X-API-Key': LINKRADAR_KEY,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      url: `https://${shop}`,
      platform: 'shopify',
      max_depth: 3,
      concurrency: 10,
    }),
  });
  const { data: scan } = await response.json();
  return scan; // { id, status: 'running', ... }
}
```

### 2. Poll for results

```javascript
async function getScanResults(scanId) {
  const r = await fetch(`${LINKRADAR_API}/v1/scans/${scanId}`, {
    headers: { 'X-API-Key': LINKRADAR_KEY },
  });
  return r.json();
}

async function getLinks(scanId, statusFilter) {
  const url = `${LINKRADAR_API}/v1/scans/${scanId}/results${statusFilter ? `?status=${statusFilter}` : ''}`;
  const r = await fetch(url, { headers: { 'X-API-Key': LINKRADAR_KEY } });
  return r.json();
}

// Get only 404s:
const broken = await getLinks(scanId, '404');

// Get only redirects:
const redirects301 = await getLinks(scanId, '301');
const redirects302 = await getLinks(scanId, '302');
```

### 3. Embed in Shopify Admin (App Bridge)

```jsx
// pages/LinkAudit.jsx
import { Page, DataTable, Badge, Button } from '@shopify/polaris';
import { useState, useEffect } from 'react';

export default function LinkAudit() {
  const [scan, setScan] = useState(null);
  const [links, setLinks] = useState([]);

  async function startAudit() {
    const res = await fetch('/api/start-scan'); // your Shopify app backend
    const data = await res.json();
    setScan(data);
    pollUntilComplete(data.id);
  }

  async function pollUntilComplete(scanId) {
    const interval = setInterval(async () => {
      const res = await fetch(`/api/scan-status/${scanId}`);
      const data = await res.json();
      setScan(data);
      if (data.status === 'completed') {
        clearInterval(interval);
        const linkRes = await fetch(`/api/scan-links/${scanId}`);
        setLinks(await linkRes.json());
      }
    }, 3000);
  }

  return (
    <Page title="Link Audit">
      <Button onClick={startAudit}>Start New Audit</Button>
      {scan && <Badge status={scan.status === 'completed' ? 'success' : 'info'}>{scan.status}</Badge>}
      <DataTable
        columnContentTypes={['text', 'text', 'numeric', 'numeric']}
        headings={['URL', 'Status', 'Response Time', 'Depth']}
        rows={links.map(l => [l.dest_url, l.status_code, l.response_time_ms + 'ms', l.depth])}
      />
    </Page>
  );
}
```

---

## BigCommerce App Integration

### 1. Trigger scan on BigCommerce store

```javascript
// bigcommerce-app/handlers/scan.js
async function scanBigCommerceStore(storeHash, apiKey) {
  const storeUrl = `https://store-${storeHash}.mybigcommerce.com`;

  const res = await fetch(`${process.env.LINKRADAR_API}/v1/scans`, {
    method: 'POST',
    headers: {
      'X-API-Key': apiKey,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      url: storeUrl,
      platform: 'bigcommerce',
      max_depth: 4,
      concurrency: 15,
    }),
  });

  return res.json();
}
```

### 2. Export CSV report

```javascript
async function downloadReport(scanId, apiKey) {
  const res = await fetch(
    `${process.env.LINKRADAR_API}/v1/reports/${scanId}/csv`,
    { headers: { 'X-API-Key': apiKey } }
  );
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  // trigger download...
}
```

---

## REST API Reference

### Authentication
All endpoints accept either:
- `Authorization: Bearer <jwt>` — for dashboard/web users
- `X-API-Key: lr_<key>` — for platform integrations

### Endpoints

| Method | Path | Description |
|--------|------|-------------|
| POST | `/v1/auth/register` | Register new account |
| POST | `/v1/auth/login` | Login, receive JWT |
| GET | `/v1/auth/me` | Get current user |
| POST | `/v1/auth/api-keys` | Create API key |
| GET | `/v1/auth/api-keys` | List API keys |
| DELETE | `/v1/auth/api-keys/:id` | Delete API key |
| POST | `/v1/scans` | Start new scan |
| GET | `/v1/scans` | List all scans |
| GET | `/v1/scans/:id` | Get scan status |
| GET | `/v1/scans/:id/results` | Get link results (`?status=404\|301\|302`) |
| GET | `/v1/reports/:id` | Get full scan report with stats |
| GET | `/v1/reports/:id/csv` | Download CSV report |
| GET | `/v1/reports/stats` | Get dashboard stats |
| GET | `/health` | Gateway health check |

### Scan Object

```json
{
  "id": "uuid",
  "url": "https://example.com",
  "platform": "shopify",
  "status": "completed",
  "total_links": 142,
  "links_404": 3,
  "links_301": 8,
  "links_302": 2,
  "links_ok": 129,
  "max_depth": 3,
  "concurrency": 10,
  "started_at": "2026-03-18T10:00:00Z",
  "finished_at": "2026-03-18T10:02:34Z"
}
```

### Link Result Object

```json
{
  "id": "uuid",
  "scan_id": "uuid",
  "source_url": "https://example.com/page",
  "dest_url": "https://example.com/broken-link",
  "status_code": 404,
  "redirect_to": "",
  "link_text": "Learn More",
  "response_time_ms": 142,
  "depth": 2
}
```
