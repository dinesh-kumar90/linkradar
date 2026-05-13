"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

// Helper to keep API base consistent
const defaultAPI = process.env.NEXT_PUBLIC_API_BASE || "/api";
const deriveAPI = () => process.env.NEXT_PUBLIC_API_BASE || "/api";

export type View =
  | "auth"
  | "dashboard"
  | "scans"
  | "report"
  | "keys"
  | "seo"
  | "perf"
  | "plans";

export function useAppState(initialAuthTab: "login" | "register" = "login") {
  const [apiBase, setApiBase] = useState(defaultAPI);
  const [token, setToken] = useState<string | null>(null);
  const [user, setUser] = useState<any>(null);
  const router = useRouter();
  const pathname = usePathname();
  const [view, setView] = useState<View>("auth");
  const [authTab, setAuthTab] = useState<"login" | "register">(initialAuthTab);
  const [loading, setLoading] = useState(false);
  const [scans, setScans] = useState<any[]>([]);
  const [currentScan, setCurrentScan] = useState<any | null>(null);
  const [currentResults, setCurrentResults] = useState<any[]>([]);
  const [reportTab, setReportTab] = useState("all");
  const [scanForm, setScanForm] = useState({ url: "", maxDepth: 3, concurrency: 10, platform: "web" });
  const [keyForm, setKeyForm] = useState({ label: "", platform: "web" });
  const [apiKeys, setApiKeys] = useState<any[]>([]);
  const [seoForm, setSeoForm] = useState({ url: "" });
  const [seoResults, setSeoResults] = useState<any[]>([]);
  const [seoRuns, setSeoRuns] = useState<any[]>([]);
  const [seoLoading, setSeoLoading] = useState(false);
  const [perfForm, setPerfForm] = useState({ url: "", maxDepth: 2, maxPages: 10, strategy: "mobile" });
  const [perfScans, setPerfScans] = useState<any[]>([]);
  const [perfCurrent, setPerfCurrent] = useState<any | null>(null);
  const [perfResults, setPerfResults] = useState<any[]>([]);
  const [perfLoading, setPerfLoading] = useState(false);
  const [planLoading, setPlanLoading] = useState(false);
  const searchParams = useSearchParams();
  const planConfirming = useRef(false);
  const [toast, setToast] = useState<{ msg: string; type: "success" | "error" } | null>(null);

  const isAuthed = !!token;

  useEffect(() => {
    if (typeof window === "undefined") return;
    const t = localStorage.getItem("lr_token");
    const u = localStorage.getItem("lr_user");
    if (t) setToken(t);
    if (u) setUser(JSON.parse(u));
    if (t && u) setView("dashboard");
    setApiBase(deriveAPI());
  }, []);

  useEffect(() => {
    if (!token) {
      setView("auth");
      setAuthTab(initialAuthTab);
      return;
    }
    if (pathname === "/scans") setView("scans");
    else if (pathname === "/seo") setView("seo");
    else if (pathname === "/perf") setView("perf");
    else if (pathname === "/plans") setView("plans");
    else if (pathname === "/keys") setView("keys");
    else setView("dashboard");
  }, [pathname, token]);

  useEffect(() => {
    if (!token) return;
    if ((view === "dashboard" || view === "scans") && scans.length === 0) {
      loadScans();
      loadPerfScans();
    }
    if (view === "keys" && apiKeys.length === 0) {
      loadKeys();
    }
    if (view === "perf" && perfScans.length === 0) {
      loadPerfScans();
    }
    if (view === "plans") {
      const sid = searchParams.get("session_id");
      const planParam = searchParams.get("plan");
      if (sid && planParam && !planConfirming.current) {
        planConfirming.current = true;
        confirmPlan(planParam, sid).finally(() => {
          planConfirming.current = false;
        });
      }
    }
  }, [token, view]);

  useEffect(() => {
    if (!token) return;
    if ((view === "dashboard" || view === "scans") && scans.length === 0) {
      loadScans();
      loadPerfScans();
    }
    if (view === "keys" && apiKeys.length === 0) {
      loadKeys();
    }
    if (view === "perf" && perfScans.length === 0) {
      loadPerfScans();
    }
  }, [token, view]);

  useEffect(() => {
    if (toast) {
      const timer = setTimeout(() => setToast(null), 3000);
      return () => clearTimeout(timer);
    }
  }, [toast]);

  async function api(path: string, method = "GET", body?: any, auth = true) {
    const headers: Record<string, string> = { "Content-Type": "application/json" };
    if (auth && token) headers["Authorization"] = `Bearer ${token}`;
    const res = await fetch(apiBase + path, {
      method,
      headers,
      body: body ? JSON.stringify(body) : undefined,
    });
    const json = await res.json();
    if (!res.ok) throw new Error(json.error || "Request failed");
    return json.data;
  }

  async function doAuth(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const email = String(form.get("email") || "");
    const password = String(form.get("password") || "");
    setLoading(true);
    try {
      const path = authTab === "login" ? "/v1/auth/login" : "/v1/auth/register";
      const data = await api(path, "POST", { email, password }, false);
      localStorage.setItem("lr_token", data.token);
      localStorage.setItem("lr_user", JSON.stringify(data.user));
      setToken(data.token);
      setUser(data.user);
      setView("dashboard");
      setToast({ msg: "Signed in", type: "success" });
      loadScans();
    } catch (err: any) {
      setToast({ msg: err.message, type: "error" });
    } finally {
      setLoading(false);
    }
  }

  async function loadScans() {
    try {
      const data = await api("/v1/scans");
      setScans(data || []);
    } catch (err: any) {
      setToast({ msg: err.message, type: "error" });
    }
  }

  async function startScan() {
    if (!scanForm.url) return setToast({ msg: "Enter a URL", type: "error" });
    setLoading(true);
    try {
      const scan = await api("/v1/scans", "POST", {
        url: scanForm.url,
        max_depth: Number(scanForm.maxDepth),
        concurrency: Number(scanForm.concurrency),
        platform: scanForm.platform,
      });
      setScans([scan, ...scans]);
      setScanForm({ ...scanForm, url: "" });
      setToast({ msg: "Scan started", type: "success" });
    } catch (err: any) {
      setToast({ msg: err.message, type: "error" });
    } finally {
      setLoading(false);
    }
  }

  async function openReport(scan: any) {
    setCurrentScan(scan);
    setView("report");
    try {
      const res = await api(`/v1/scans/${scan.id}/results`);
      setCurrentResults(res || []);
    } catch (err: any) {
      setToast({ msg: err.message, type: "error" });
    }
  }

  function openCombinedReport(scan: any) {
    if (scan.type === "perf") {
      openPerfReport(scan);
      setView("perf");
      return;
    }
    if (scan.type === "seo") {
      setSeoResults(scan.results || []);
      setSeoForm({ ...seoForm, url: scan.url });
      setView("seo");
      return;
    }
    openReport(scan);
  }

  async function loadKeys() {
    try {
      const res = await api("/v1/auth/api-keys");
      setApiKeys(res || []);
    } catch (err: any) {
      setToast({ msg: err.message, type: "error" });
    }
  }

  async function loadPerfScans() {
    try {
      const res = await api("/v1/perf/scans");
      setPerfScans(res || []);
    } catch (err: any) {
      setToast({ msg: err.message, type: "error" });
    }
  }

  async function startPerfScan() {
    if (!perfForm.url) return setToast({ msg: "Enter a URL", type: "error" });
    setPerfLoading(true);
    try {
      const scan = await api("/v1/perf/scans", "POST", {
        url: perfForm.url,
        max_depth: Number(perfForm.maxDepth),
        max_pages: Number(perfForm.maxPages),
        strategy: perfForm.strategy,
      });
      setPerfScans([scan, ...perfScans]);
      setPerfForm({ ...perfForm, url: "" });
      setToast({ msg: "Performance scan started", type: "success" });
    } catch (err: any) {
      setToast({ msg: err.message, type: "error" });
    } finally {
      setPerfLoading(false);
    }
  }

  async function openPerfReport(scan: any) {
    setPerfCurrent(scan);
    setPerfLoading(true);
    try {
      const res = await api(`/v1/perf/scans/${scan.id}`);
      setPerfCurrent(res.scan);
      setPerfResults(res.results || []);
    } catch (err: any) {
      setToast({ msg: err.message, type: "error" });
    } finally {
      setPerfLoading(false);
    }
  }

  async function createKey() {
    if (!keyForm.label) return setToast({ msg: "Label required", type: "error" });
    setLoading(true);
    try {
      const key = await api("/v1/auth/api-keys", "POST", keyForm);
      setApiKeys([...apiKeys, key]);
      setKeyForm({ label: "", platform: "web" });
      setToast({ msg: "API key created", type: "success" });
    } catch (err: any) {
      setToast({ msg: err.message, type: "error" });
    } finally {
      setLoading(false);
    }
  }

  async function runSEO() {
    if (!seoForm.url) return setToast({ msg: "Enter a page URL", type: "error" });
    setSeoLoading(true);
    setSeoResults([]);
    try {
      const res = await api("/v1/seo/analyze", "POST", { url: seoForm.url });
      const checks = res.checks || [];
      setSeoResults(checks);
      const run = {
        id: Date.now(),
        url: seoForm.url,
        status: "completed",
        created_at: new Date().toISOString(),
        type: "seo",
        results: checks,
      };
      setSeoRuns([run, ...seoRuns]);
      setToast({ msg: "SEO check done", type: "success" });
    } catch (err: any) {
      setToast({ msg: err.message, type: "error" });
    } finally {
      setSeoLoading(false);
    }
  }

  async function confirmPlan(plan: string, sessionId?: string | null) {
    setPlanLoading(true);
    try {
      const res = await api("/v1/auth/plan/confirm", "POST", { plan, session_id: sessionId });
      if (res.token) {
        localStorage.setItem("lr_token", res.token);
        setToken(res.token);
      }
      if (res.user) {
        localStorage.setItem("lr_user", JSON.stringify(res.user));
        setUser(res.user);
      }
      setToast({ msg: `Plan set to ${plan}`, type: "success" });
    } catch (err: any) {
      setToast({ msg: err.message, type: "error" });
    } finally {
      setPlanLoading(false);
    }
  }

  async function startCheckout(plan: string) {
    if (plan === "free") {
      return confirmPlan("free", null);
    }
    setPlanLoading(true);
    try {
      const success = `${window.location.origin}/plans?plan=${plan}&session_id={CHECKOUT_SESSION_ID}`;
      const cancel = `${window.location.origin}/plans`;
      const res = await api("/v1/auth/checkout", "POST", { plan, success_url: success, cancel_url: cancel });
      if (res.checkout_url) {
        window.location.href = res.checkout_url;
      } else {
        throw new Error("No checkout URL returned");
      }
    } catch (err: any) {
      setToast({ msg: err.message, type: "error" });
    } finally {
      setPlanLoading(false);
    }
  }

  function logout() {
    localStorage.removeItem("lr_token");
    localStorage.removeItem("lr_user");
    setToken(null);
    setUser(null);
    setView("auth");
    router.push("/");
  }

  const totals = useMemo(() => {
    const totalLinks = scans.reduce((a, s) => a + (s.total_links || 0), 0);
    const total404 = scans.reduce((a, s) => a + (s.links_404 || 0), 0);
    const totalRedirects = scans.reduce((a, s) => a + ((s.links_301 || 0) + (s.links_302 || 0)), 0);
    const totalOK = scans.reduce((a, s) => a + (s.links_ok || 0), 0);
    return { totalLinks, total404, totalRedirects, totalOK };
  }, [scans]);

  const combinedScans = useMemo(() => {
    const crawl = scans.map((s) => ({
      ...s,
      type: "crawl",
      created_at: s.created_at || s.started_at || s.updated_at || "",
    }));
    const perf = perfScans.map((s) => ({
      ...s,
      type: "perf",
      created_at: s.created_at || s.started_at || s.updated_at || "",
    }));
    const seo = seoRuns;
    return [...crawl, ...perf, ...seo].sort((a, b) => {
      const da = new Date(a.created_at || 0).getTime();
      const db = new Date(b.created_at || 0).getTime();
      return db - da;
    });
  }, [scans, perfScans, seoRuns]);

  return {
    state: {
      token,
      user,
      view,
      authTab,
      loading,
      scans,
      currentScan,
      currentResults,
      reportTab,
      scanForm,
      keyForm,
      apiKeys,
      seoForm,
      seoResults,
      seoRuns,
      seoLoading,
      perfForm,
      perfScans,
      perfCurrent,
      perfResults,
      perfLoading,
      planLoading,
      toast,
      totals,
      combinedScans,
    },
    setters: {
      setView,
      setAuthTab,
      setReportTab,
      setScanForm,
      setKeyForm,
      setSeoForm,
      setSeoResults,
      setPerfForm,
      setToast,
    },
    actions: {
      api,
      doAuth,
      loadScans,
      startScan,
      openReport,
      openCombinedReport,
      loadKeys,
      loadPerfScans,
      startPerfScan,
      openPerfReport,
      createKey,
      runSEO,
      confirmPlan,
      startCheckout,
      logout,
    },
    helpers: { isAuthed, router, pathname },
  };
}
