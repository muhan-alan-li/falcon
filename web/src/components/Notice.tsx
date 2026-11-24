import type { ReactNode } from "react";

interface NoticeProps {
  kind?: "error" | "ok";
  title?: string;
  children: ReactNode;
}

export function Notice({ kind = "error", title, children }: NoticeProps) {
  const label = title ?? (kind === "ok" ? "Saved." : "Error.");
  return (
    <div
      className={kind === "ok" ? "notice notice-ok" : "notice"}
      role={kind === "ok" ? "status" : "alert"}
    >
      <strong>{label}</strong> {children}
    </div>
  );
}
