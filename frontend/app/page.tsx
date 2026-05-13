"use client";

import { Suspense } from "react";
import { useAppState, type View } from "@/hooks/useAppState";
import { Sidebar, AuthCard, DashboardSection } from "@/components/app/ui";

function DashboardInner() {
  const { state, setters, actions, helpers } = useAppState();
  const { isAuthed, router } = helpers;

  if (!isAuthed)
    return <AuthCard onSubmit={actions.doAuth} loading={state.loading} tab={state.authTab} onTab={setters.setAuthTab} />;

  const handleNav = (v: View) => {
    setters.setView(v);
    if (v === "dashboard" || v === "scans") {
      actions.loadScans();
      actions.loadPerfScans();
    }
    if (v === "keys") actions.loadKeys();
    if (v === "perf") actions.loadPerfScans();
    router.push(v === "dashboard" ? "/" : `/${v}`);
  };

  return (
    <div className="flex min-h-screen">
      <Sidebar view={state.view} onNav={handleNav} user={state.user} onLogout={actions.logout} />
      <main className="flex-1 p-8 space-y-6">
        <DashboardSection
          totals={state.totals}
          scans={state.combinedScans}
          onStart={actions.startScan}
          scanForm={state.scanForm}
          setScanForm={setters.setScanForm}
          loading={state.loading}
          onReport={actions.openCombinedReport}
        />
      </main>
    </div>
  );
}

export default function Page() {
  return (
    <Suspense fallback={null}>
      <DashboardInner />
    </Suspense>
  );
}
