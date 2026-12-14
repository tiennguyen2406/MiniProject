"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { SAMPLE_USERS } from "@/lib/types";

export function UserSelector({ currentUser }: { currentUser?: string }) {
  const router = useRouter();
  const [selected, setSelected] = useState(currentUser || "");

  function handleSelect(userId: string) {
    setSelected(userId);
    document.cookie = `dev_user=${encodeURIComponent(userId)}; path=/; max-age=86400; SameSite=Lax`;
    router.push("/orders");
    router.refresh();
  }

  return (
    <div className="grid gap-4 sm:grid-cols-2">
      {SAMPLE_USERS.map((u) => {
        const active = selected === u.id;
        const isTenantB = u.tenant === "Công ty B";
        return (
          <button
            key={u.id}
            type="button"
            onClick={() => handleSelect(u.id)}
            className={`group cursor-pointer rounded-2xl border p-5 text-left shadow-xs transition ${
              active
                ? "border-brand bg-brand-soft/60 ring-2 ring-brand/20"
                : "border-border bg-surface hover:border-brand hover:shadow-sm"
            }`}
          >
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-3">
                <span className="inline-flex h-10 w-10 items-center justify-center rounded-xl bg-subtle text-sm font-bold uppercase text-ink transition group-hover:bg-brand group-hover:text-surface">
                  {u.label.slice(0, 1)}
                </span>
                <div>
                  <div className="text-base font-bold text-ink">{u.label}</div>
                  <div className="text-xs font-medium text-muted">{u.role}</div>
                </div>
              </div>

              <span
                className={`rounded-full border px-2.5 py-0.5 text-xs font-semibold ${
                  isTenantB
                    ? "border-warning-border bg-warning-soft text-warning"
                    : "border-brand-border bg-brand-soft text-brand"
                }`}
              >
                {u.tenant}
              </span>
            </div>

            <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-border/70 pt-3">
              <div className="flex flex-wrap gap-1.5">
                {u.caps.map((cap) => (
                  <span
                    key={cap}
                    className="rounded-md bg-subtle px-2 py-0.5 text-xs font-medium text-ink"
                  >
                    {cap}
                  </span>
                ))}
              </div>
              <span className="text-xs font-semibold text-brand">
                {active ? "Đang chọn" : "Đăng nhập →"}
              </span>
            </div>
          </button>
        );
      })}
    </div>
  );
}
