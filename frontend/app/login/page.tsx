"use client";

import { Suspense } from "react";
import { useAppState } from "@/hooks/useAppState";
import { AuthCard } from "@/components/app/ui";

function LoginInner() {
  const { state, setters, actions } = useAppState("login");
  return <AuthCard onSubmit={actions.doAuth} loading={state.loading} tab={state.authTab} onTab={setters.setAuthTab} />;
}

export default function LoginPage() {
  return (
    <Suspense fallback={null}>
      <LoginInner />
    </Suspense>
  );
}
