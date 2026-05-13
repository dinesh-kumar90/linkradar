"use client";

import { Suspense } from "react";
import { useAppState, type View } from "@/hooks/useAppState";
import { Sidebar, AuthCard, KeysPage } from "@/components/app/ui";

function KeysInner() {
  const { state, setters, actions, helpers } = useAppState();
  const { isAuthed, router } = helpers;

  if (!isAuthed) return <AuthCard onSubmit={actions.doAuth} loading={state.loading} tab={state.authTab} onTab={setters.setAuthTab} />;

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
        <KeysPage apiKeys={state.apiKeys} keyForm={state.keyForm} setKeyForm={setters.setKeyForm} loading={state.loading} onCreate={actions.createKey} />
      </main>
    </div>
  );
}

export default function Page() {
  return (
    <Suspense fallback={null}>
      <KeysInner />
    </Suspense>
  );
}
