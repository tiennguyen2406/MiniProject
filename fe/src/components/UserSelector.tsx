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
    <div className="grid gap-3 sm:grid-cols-2">
      {SAMPLE_USERS.map((u) => {
        const active = selected === u.id;
        return (
          <button
            key={u.id}
            type="button"
            onClick={() => handleSelect(u.id)}
            className={`cursor-pointer rounded-xl border p-4 text-left transition ${
              active
                ? "border-brand bg-brand-soft"
                : "border-border bg-surface hover:border-brand"
            }`}
          >
            <div className="text-base font-semibold text-ink">{u.label}</div>
            <div className="mt-1 text-sm text-muted">Quyền: {u.caps}</div>
          </button>
        );
      })}
    </div>
  );
}
