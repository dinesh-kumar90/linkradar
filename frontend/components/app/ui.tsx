"use client";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { cn } from "@/lib/utils";
import {
  Activity,
  CreditCard,
  FileText,
  Gauge,
  KeyRound,
  Link2,
  Loader2,
  LogOut,
  Search,
  ShieldCheck,
  Sparkles,
} from "lucide-react";

// Shared UI pieces used across pages

export function Sidebar({ view, onNav, user, onLogout }: any) {
  const navItem = (v: string, icon: any, label: string) => (
    <button
      onClick={() => onNav(v)}
      className={cn(
        "flex w-full items-center gap-3 rounded-md px-3 py-2 text-sm font-semibold text-muted hover:bg-surface2",
        view === v && "border border-accent/40 bg-accent/10 text-accent"
      )}
    >
      {icon}
      {label}
    </button>
  );
  return (
    <aside className="sticky top-0 h-screen w-64 border-r border-border bg-surface p-4 space-y-4">
      <div className="flex items-center gap-2 text-lg font-bold">
        <div className="flex h-9 w-9 items-center justify-center rounded-md bg-gradient-to-br from-accent to-accent2 text-black">LR</div>
        <div>LinkRadar</div>
      </div>
      <div className="space-y-2">
        <div className="text-xs uppercase text-muted">Main</div>
        {navItem("dashboard", <Gauge size={16} />, "Dashboard")}
        {navItem("scans", <Link2 size={16} />, "Scans")}
        {navItem("seo", <Search size={16} />, "On-page SEO")}
        {navItem("perf", <Activity size={16} />, "Performance")}
        {navItem("plans", <CreditCard size={16} />, "Plans")}
      </div>
      <div className="space-y-2">
        <div className="text-xs uppercase text-muted">Account</div>
        {navItem("keys", <KeyRound size={16} />, "API Keys")}
      </div>
      <div className="mt-auto rounded-md border border-border bg-surface2 p-3 text-sm">
        <div className="font-semibold">{user?.email}</div>
        <div className="text-xs text-muted">{(user?.plan || "free").toUpperCase()}</div>
        <Button variant="ghost" size="sm" className="mt-2 w-full" onClick={onLogout}>
          <LogOut size={14} className="mr-1" /> Logout
        </Button>
      </div>
    </aside>
  );
}

export function AuthCard({ onSubmit, loading, tab, onTab }: any) {
  return (
    <div className="flex min-h-screen items-center justify-center px-4">
      <Card className="w-full max-w-md border-border bg-surface p-8">
        <div className="mb-6 text-center">
          <div className="mx-auto mb-3 flex h-12 w-12 items-center justify-center rounded-lg bg-gradient-to-br from-accent to-accent2 text-black text-xl font-bold">
            LR
          </div>
          <h1 className="text-2xl font-bold">LinkRadar</h1>
          <p className="text-sm text-muted">Broken link & SEO auditor</p>
        </div>
        <Tabs value={tab} onValueChange={onTab} className="w-full">
          <TabsList className="mb-4 w-full justify-between">
            <TabsTrigger value="login" className="flex-1">
              Sign In
            </TabsTrigger>
            <TabsTrigger value="register" className="flex-1">
              Create Account
            </TabsTrigger>
          </TabsList>
          <TabsContent value="login">
            <form className="space-y-4" onSubmit={onSubmit}>
              <div className="space-y-2">
                <Label>Email</Label>
                <Input name="email" type="email" placeholder="you@example.com" required />
              </div>
              <div className="space-y-2">
                <Label>Password</Label>
                <Input name="password" type="password" placeholder="••••••••" required />
              </div>
              <Button type="submit" className="w-full" disabled={loading}>
                {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : "Sign In"}
              </Button>
            </form>
          </TabsContent>
          <TabsContent value="register">
            <form className="space-y-4" onSubmit={onSubmit}>
              <div className="space-y-2">
                <Label>Email</Label>
                <Input name="email" type="email" placeholder="you@example.com" required />
              </div>
              <div className="space-y-2">
                <Label>Password</Label>
                <Input name="password" type="password" placeholder="••••••••" required />
              </div>
              <Button type="submit" className="w-full" disabled={loading}>
                {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : "Create Account"}
              </Button>
            </form>
          </TabsContent>
        </Tabs>
      </Card>
    </div>
  );
}

export function StatCard({ icon, label, value, tone = "" }: any) {
  return (
    <Card className="p-4 transition duration-200 hover:-translate-y-0.5 hover:shadow-lg">
      <div className="mb-2 text-lg">{icon}</div>
      <div className="text-3xl font-bold" style={{ color: tone }}>
        {value}
      </div>
      <div className="text-xs uppercase tracking-wide text-muted mt-1">{label}</div>
    </Card>
  );
}

export function ScanForm({ scanForm, setScanForm, onStart, loading }: any) {
  return (
    <Card className="p-4">
      <div className="flex flex-col gap-4 md:flex-row md:items-end">
        <div className="flex-1 space-y-2">
          <Label>Website URL</Label>
          <Input value={scanForm.url} onChange={(e) => setScanForm({ ...scanForm, url: e.target.value })} placeholder="https://your-site.com" />
        </div>
        <div className="w-32 space-y-2">
          <Label>Depth</Label>
          <Input type="number" min={1} max={10} value={scanForm.maxDepth} onChange={(e) => setScanForm({ ...scanForm, maxDepth: Number(e.target.value) })} />
        </div>
        <div className="w-32 space-y-2">
          <Label>Concurrency</Label>
          <Input type="number" min={1} max={50} value={scanForm.concurrency} onChange={(e) => setScanForm({ ...scanForm, concurrency: Number(e.target.value) })} />
        </div>
        <div className="w-40 space-y-2">
          <Label>Platform</Label>
          <select
            className="h-10 w-full rounded-md border border-border bg-surface2 px-3 text-sm"
            value={scanForm.platform}
            onChange={(e) => setScanForm({ ...scanForm, platform: e.target.value })}
          >
            <option value="web">Web</option>
            <option value="shopify">Shopify</option>
            <option value="bigcommerce">BigCommerce</option>
            <option value="custom">Custom</option>
          </select>
        </div>
        <Button onClick={onStart} disabled={loading} className="md:w-40">
          {loading ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : "Start scan"}
        </Button>
      </div>
    </Card>
  );
}

export function CombinedScanTable({ scans, onReport }: any) {
  if (!scans.length) return <div className="text-sm text-muted">No scans yet.</div>;
  return (
    <div className="overflow-auto">
      <table className="w-full text-sm">
        <thead className="text-left text-muted">
          <tr>
            <th className="py-2">URL</th>
            <th>Type</th>
            <th>User</th>
            <th>Status</th>
            <th>404</th>
            <th>301</th>
            <th>302</th>
            <th>OK</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {scans.map((s: any) => (
            <tr key={s.id || s.url + s.type} className="border-t border-border/60">
              <td className="py-2 font-mono text-xs max-w-xs truncate">{s.url}</td>
              <td className="text-xs">
                <Badge>{s.type || "crawl"}</Badge>
              </td>
              <td className="text-xs">{s.user_email || s.user_id || "—"}</td>
              <td>
                <Badge variant={s.status === "completed" ? "success" : s.status === "running" ? "warning" : "default"}>{s.status}</Badge>
              </td>
              <td>{s.links_404 ?? "—"}</td>
              <td>{s.links_301 ?? "—"}</td>
              <td>{s.links_302 ?? "—"}</td>
              <td>{s.links_ok ?? "—"}</td>
              <td>
                <Button variant="ghost" size="sm" onClick={() => onReport(s)}>
                  View
                </Button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function ReportView({ scan, results, onBack, tab, onTab }: any) {
  const filtered = results.filter((r: any) => {
    if (tab === "all") return true;
    if (tab === "404") return r.status_code === 404;
    if (tab === "301") return r.status_code === 301;
    if (tab === "302") return r.status_code === 302;
    if (tab === "200") return r.status_code === 200;
    return true;
  });
  return (
    <div className="space-y-4">
      <div className="flex items-center gap-3">
        <Button variant="ghost" size="sm" onClick={onBack}>
          ← Back
        </Button>
        <div>
          <div className="text-xs uppercase text-muted">Report for</div>
          <div className="font-semibold">{scan.url}</div>
        </div>
      </div>
      <Tabs value={tab} onValueChange={onTab}>
        <TabsList>
          <TabsTrigger value="all">All</TabsTrigger>
          <TabsTrigger value="404">404</TabsTrigger>
          <TabsTrigger value="301">301</TabsTrigger>
          <TabsTrigger value="302">302</TabsTrigger>
          <TabsTrigger value="200">OK</TabsTrigger>
        </TabsList>
        <TabsContent value={tab} className="mt-4">
          <Card className="p-4">
            {!filtered.length && <div className="text-sm text-muted">No results.</div>}
            {filtered.length > 0 && (
              <div className="space-y-3 max-h-[60vh] overflow-auto">
                {filtered.map((r: any) => (
                  <div key={r.id} className="border border-border/80 rounded-md p-3">
                    <div className="font-mono text-xs break-all text-text">{r.dest_url}</div>
                    <div className="text-xs text-muted">Source: {r.source_url}</div>
                    <div className="flex items-center gap-2 text-xs mt-2">
                      <Badge variant={r.status_code === 404 ? "destructive" : r.status_code === 200 ? "success" : "warning"}>{r.status_code}</Badge>
                      {r.redirect_to && <span className="text-amber-300">→ {r.redirect_to}</span>}
                      <span className="text-muted">{r.response_time_ms} ms</span>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </TabsContent>
      </Tabs>
    </div>
  );
}

export function KeysPage({ apiKeys, keyForm, setKeyForm, loading, onCreate }: any) {
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold">API Keys</h1>
          <p className="text-sm text-muted">Create and manage API keys</p>
        </div>
      </div>
      <Card className="p-4 space-y-3">
        <div className="grid gap-3 md:grid-cols-3">
          <div className="space-y-2">
            <Label>Label</Label>
            <Input value={keyForm.label} onChange={(e) => setKeyForm({ ...keyForm, label: e.target.value })} placeholder="My app" />
          </div>
          <div className="space-y-2">
            <Label>Platform</Label>
            <select
              className="h-10 w-full rounded-md border border-border bg-surface2 px-3 text-sm"
              value={keyForm.platform}
              onChange={(e) => setKeyForm({ ...keyForm, platform: e.target.value })}
            >
              <option value="web">Web</option>
              <option value="shopify">Shopify</option>
              <option value="bigcommerce">BigCommerce</option>
              <option value="custom">Custom</option>
            </select>
          </div>
          <div className="flex items-end justify-end">
            <Button onClick={onCreate} disabled={loading} className="w-full md:w-auto">
              {loading ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : "Create"}
            </Button>
          </div>
        </div>
      </Card>
      <Card className="p-4 space-y-3">
        {!apiKeys.length && <div className="text-sm text-muted">No keys yet.</div>}
        {apiKeys.map((k: any) => (
          <div key={k.id} className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border/70 bg-surface2 px-3 py-2">
            <div>
              <div className="font-semibold">{k.label}</div>
              <div className="text-xs text-muted">
                {k.platform} · {new Date(k.created_at).toLocaleString()}
              </div>
            </div>
            <div className="font-mono text-xs text-accent break-all">{k.key}</div>
          </div>
        ))}
      </Card>
    </div>
  );
}

export function SEOPage({ form, setForm, results, loading, onRun }: any) {
  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-2xl font-bold">On-page SEO (W3C basics)</h1>
        <p className="text-sm text-muted">Checks the single URL you provide – no site-wide crawl.</p>
      </div>
      <Card className="p-4 flex flex-col gap-3 md:flex-row md:items-end">
        <div className="flex-1 space-y-2">
          <Label>Page URL</Label>
          <Input value={form.url} onChange={(e) => setForm({ ...form, url: e.target.value })} placeholder="https://example.com/page" />
        </div>
        <Button onClick={onRun} disabled={loading} className="md:w-48">
          {loading ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : "Run check"}
        </Button>
      </Card>
      <div className="grid gap-3 md:grid-cols-2">
        {loading && <Card className="p-4 text-muted">Running…</Card>}
        {!loading &&
          results.map((r: any, idx: number) => (
            <Card key={idx} className="p-4 space-y-2">
              <div className="text-sm font-semibold">{r.name}</div>
              <Badge variant={r.status === "pass" ? "success" : r.status === "warn" ? "warning" : "destructive"}>{r.status}</Badge>
              <div className="text-sm text-muted">{r.details}</div>
              {r.explanation && <div className="text-xs text-muted/80">Why: {r.explanation}</div>}
              {r.example && <div className="text-xs text-accent break-all">Example: {r.example}</div>}
            </Card>
          ))}
        {!loading && results.length === 0 && <Card className="p-4 text-sm text-muted">Run a check to see results.</Card>}
      </div>
    </div>
  );
}

export function PerfPage({ form, setForm, scans, onStart, onReport, current, results, loading }: any) {
  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-2xl font-bold">Performance (Lighthouse)</h1>
        <p className="text-sm text-muted">Enter a base URL, we crawl same-domain pages and capture LCP, Speed Index, bytes, and request counts.</p>
      </div>
      <Card className="p-4 flex flex-col gap-3 md:flex-row md:items-end">
        <div className="flex-1 space-y-2">
          <Label>Base URL</Label>
          <Input value={form.url} onChange={(e) => setForm({ ...form, url: e.target.value })} placeholder="https://example.com" />
        </div>
        <div className="w-28 space-y-2">
          <Label>Depth</Label>
          <Input type="number" min={1} max={4} value={form.maxDepth} onChange={(e) => setForm({ ...form, maxDepth: Number(e.target.value) })} />
        </div>
        <div className="w-28 space-y-2">
          <Label>Max pages</Label>
          <Input type="number" min={1} max={50} value={form.maxPages} onChange={(e) => setForm({ ...form, maxPages: Number(e.target.value) })} />
        </div>
        <div className="w-32 space-y-2">
          <Label>Strategy</Label>
          <select
            className="h-10 w-full rounded-md border border-border bg-surface2 px-3 text-sm"
            value={form.strategy}
            onChange={(e) => setForm({ ...form, strategy: e.target.value })}
          >
            <option value="mobile">Mobile</option>
            <option value="desktop">Desktop</option>
          </select>
        </div>
        <Button onClick={onStart} disabled={loading} className="md:w-44">
          {loading ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : "Start performance scan"}
        </Button>
      </Card>

      <Card className="p-4">
        <div className="flex items-center justify-between mb-2">
          <h2 className="text-lg font-semibold">Recent perf scans</h2>
          <Button variant="outline" size="sm" onClick={onStart} disabled={loading}>
            Run new
          </Button>
        </div>
        {!scans.length && <div className="text-sm text-muted">No performance scans yet.</div>}
        {scans.length > 0 && (
          <div className="space-y-2">
            {scans.map((s: any) => (
              <div key={s.id} className="flex flex-col gap-1 rounded-md border border-border/70 bg-surface2 p-3">
                <div className="flex items-center justify-between text-sm">
                  <div className="font-semibold">{s.url}</div>
                  <Badge variant={s.status === "completed" ? "success" : "warning"}>{s.status}</Badge>
                </div>
                <div className="text-xs text-muted">{new Date(s.created_at || s.started_at || "").toLocaleString()}</div>
                <div className="text-xs">
                  LCP: {s.lcp_ms || "—"} ms · Speed Index: {s.speed_index_ms || "—"} ms · Requests: {s.req_count || "—"}
                </div>
                <Button variant="ghost" size="sm" onClick={() => onReport(s)}>
                  View
                </Button>
              </div>
            ))}
          </div>
        )}
      </Card>

      {current && (
        <Card className="p-4 space-y-2">
          <div className="flex items-center justify-between">
            <div>
              <div className="text-xs uppercase text-muted">Performance report</div>
              <div className="font-semibold">{current.url}</div>
            </div>
          </div>
          <div className="grid gap-2 md:grid-cols-2">
            {results.map((r: any) => (
              <div key={r.id} className="rounded-md border border-border/60 bg-surface2 p-3 text-xs space-y-1">
                <div className="font-semibold">{r.path}</div>
                <div>LCP: {r.lcp_ms} ms · SI: {r.speed_index_ms} ms</div>
                <div>Reqs: {r.req_count} · Bytes: {r.bytes_transfered}</div>
              </div>
            ))}
            {!results.length && <div className="text-sm text-muted">No results yet.</div>}
          </div>
        </Card>
      )}
    </div>
  );
}

export function PlansPage({ onSelectPlan, loading, currentPlan }: any) {
  const plans = [
    { id: "free", name: "Free", price: "$0", limits: "10 scans / month" },
    { id: "pro", name: "Pro", price: "$29", limits: "Unlimited scans" },
  ];
  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-2xl font-bold">Plans</h1>
        <p className="text-sm text-muted">Choose the plan that fits your team.</p>
      </div>
      <div className="grid gap-4 md:grid-cols-2">
        {plans.map((p) => (
          <Card key={p.id} className="p-4 space-y-2">
            <div className="flex items-center justify-between">
              <div className="text-lg font-semibold">{p.name}</div>
              {currentPlan === p.id && <Badge variant="success">Current</Badge>}
            </div>
            <div className="text-2xl font-bold">{p.price}</div>
            <div className="text-sm text-muted">{p.limits}</div>
            <Button onClick={() => onSelectPlan(p.id)} disabled={loading || currentPlan === p.id} className="w-full">
              {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : currentPlan === p.id ? "Selected" : "Choose plan"}
            </Button>
          </Card>
        ))}
      </div>
    </div>
  );
}

export function DashboardSection({ totals, scans, onStart, scanForm, setScanForm, loading, onReport }: any) {
  const recent = scans.slice(0, 6);
  const uptime = totals.totalLinks ? Math.max(0, Math.round((totals.totalOK / totals.totalLinks) * 100)) : 0;
  const redirectRate = totals.totalLinks ? Math.round((totals.totalRedirects / totals.totalLinks) * 100) : 0;
  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold">Dashboard</h1>
        <p className="text-sm text-muted">Overview of link audits</p>
      </div>
      <div className="grid grid-cols-1 gap-3 md:grid-cols-4">
        <StatCard icon={<Link2 />} label="Links Checked" value={totals.totalLinks} />
        <StatCard icon={<ShieldCheck />} label="OK" value={totals.totalOK} tone="#00cc88" />
        <StatCard icon={<FileText />} label="404s" value={totals.total404} tone="#ff4444" />
        <StatCard icon={<Sparkles />} label="Redirects" value={totals.totalRedirects} tone="#ffaa00" />
      </div>
      <Card className="p-4">
        <div className="grid gap-4 md:grid-cols-3">
          <div>
            <div className="text-sm text-muted mb-1">Uptime (200s)</div>
            <div className="h-2 rounded-full bg-surface2">
              <div className="h-2 rounded-full bg-emerald-400" style={{ width: `${uptime}%` }} />
            </div>
            <div className="mt-1 text-sm font-semibold">{uptime}% healthy</div>
          </div>
          <div>
            <div className="text-sm text-muted mb-1">Redirect rate</div>
            <div className="h-2 rounded-full bg-surface2">
              <div className="h-2 rounded-full bg-amber-400" style={{ width: `${redirectRate}%` }} />
            </div>
            <div className="mt-1 text-sm font-semibold">{redirectRate}% redirected</div>
          </div>
          <div className="rounded-md border border-border bg-surface2 p-3">
            <div className="text-xs uppercase text-muted">Plan</div>
            <div className="text-lg font-semibold">{(scans[0]?.plan || "free").toUpperCase()}</div>
            <div className="text-xs text-muted">Upgrade in Plans tab for higher limits.</div>
          </div>
        </div>
      </Card>
      <ScanForm onStart={onStart} scanForm={scanForm} setScanForm={setScanForm} loading={loading} />
      <Card className="p-4">
        <div className="flex items-center justify-between mb-2">
          <h2 className="text-lg font-semibold">Recent scans</h2>
          <Button variant="outline" size="sm" onClick={onStart}>
            Run new
          </Button>
        </div>
        <CombinedScanTable scans={recent} onReport={onReport} />
      </Card>
    </div>
  );
}

export function ScansSection(props: any) {
  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold">Scans</h1>
        <p className="text-sm text-muted">Manage and review recent crawls</p>
      </div>
      <div className="flex items-center justify-between">
        <div className="text-sm text-muted">Run new scans based on your plan limits.</div>
        <Button onClick={props.onStart} disabled={props.loading}>
          New scan
        </Button>
      </div>
      <ScanForm {...props} />
      <Card className="p-4">
        <CombinedScanTable scans={props.scans} onReport={props.onReport} />
      </Card>
    </div>
  );
}
