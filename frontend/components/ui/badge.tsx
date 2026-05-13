import * as React from "react";
import { cn } from "@/lib/utils";

function Badge({ className, variant = "default", ...props }: {
  className?: string;
  variant?: "default" | "success" | "warning" | "destructive";
  children: React.ReactNode;
}) {
  const styles = {
    default: "bg-surface2 text-muted border border-border",
    success: "bg-green-500/15 text-green-400 border border-green-500/40",
    warning: "bg-amber-500/15 text-amber-300 border border-amber-500/40",
    destructive: "bg-red-500/15 text-red-400 border border-red-500/40",
  }[variant];

  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-semibold",
        styles,
        className
      )}
      {...props}
    />
  );
}

export { Badge };
