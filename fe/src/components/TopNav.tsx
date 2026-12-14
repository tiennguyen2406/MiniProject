import Link from "next/link";
import type { MeResponse } from "@/lib/types";

interface TopNavProps {
  me?: MeResponse | null;
}

export function TopNav({ me }: TopNavProps) {
  return (
    <header className="sticky top-0 z-20 border-b border-border bg-surface/90 backdrop-blur">
      <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4 px-6 py-3.5">
        <div className="flex items-center gap-6">
          <Link href="/" className="flex items-center gap-2.5">
            <span className="inline-flex h-8 w-8 items-center justify-center rounded-lg bg-brand text-xs font-bold tracking-tight text-surface">
              NM
            </span>
            <span className="text-base font-bold tracking-tight text-ink">
              NEO Mini
            </span>
          </Link>

          <nav className="flex items-center gap-1 text-sm font-medium">
            <Link
              href="/orders"
              className="rounded-lg px-3 py-1.5 text-ink transition hover:bg-subtle hover:text-brand"
            >
              Đơn hàng & Kho
            </Link>
            <Link
              href="/orders/new"
              className="rounded-lg px-3 py-1.5 text-muted transition hover:bg-subtle hover:text-brand"
            >
              Tạo đơn
            </Link>
            <Link
              href="/"
              className="rounded-lg px-3 py-1.5 text-muted transition hover:bg-subtle hover:text-brand"
            >
              Đổi người dùng
            </Link>
          </nav>
        </div>

        {me ? (
          <div className="flex flex-wrap items-center gap-2.5 rounded-xl border border-border bg-subtle/70 px-3 py-1.5 text-sm">
            <span className="inline-flex h-6 w-6 items-center justify-center rounded-full bg-brand text-xs font-bold uppercase text-surface">
              {me.userId.slice(0, 1)}
            </span>
            <span className="font-semibold text-ink">{me.userId}</span>
            <span className="text-muted">· {me.tenantName}</span>
            <div className="flex flex-wrap gap-1">
              {me.capabilities.map((cap) => (
                <span
                  key={cap}
                  className="rounded-md border border-brand-border bg-brand-soft px-2 py-0.5 font-mono text-xs font-medium text-brand"
                >
                  {cap}
                </span>
              ))}
            </div>
          </div>
        ) : (
          <span className="rounded-lg border border-border bg-subtle px-3 py-1.5 text-xs font-medium text-muted">
            Chưa chọn người dùng
          </span>
        )}
      </div>
    </header>
  );
}
