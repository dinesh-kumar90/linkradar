"use client";

import { Suspense } from "react";
import { useAppState } from "@/hooks/useAppState";
import { AuthCard } from "@/components/app/ui";

function RegisterInner() {
  const { state, setters, actions } = useAppState("register");
  return <AuthCard onSubmit={actions.doAuth} loading={state.loading} tab={state.authTab} onTab={setters.setAuthTab} />;
}

export default function RegisterPage() {
  return (
    <Suspense fallback={null}>
      <RegisterInner />
    </Suspense>
  );
}
