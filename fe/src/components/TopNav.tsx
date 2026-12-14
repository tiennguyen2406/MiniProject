import Link from "next/link";
import type { MeResponse } from "@/lib/types";

interface TopNavProps {
  me?: MeResponse | null;
}

export function TopNav({ me }: TopNavProps) {
  return (
    <header className="border-b border-border bg-surface">
      <div className="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-4 px-6 py-4">
        <div className="flex items-center gap-6">
          <Link href="/" className="text-lg font-bold text-brand">
            NEO Mini
          </Link>
          <nav className="flex items-center gap-4 text-sm font-medium">
            <Link href="/orders" className="text-ink hover:text-brand">
              Danh sách đơn
            </Link>
            <Link href="/" className="text-muted hover:text-brand">
              Đổi người dùng
            </Link>
          </nav>
        </div>

        {me ? (
          <div className="flex items-center gap-2 rounded-lg bg-subtle px-3 py-1.5 text-sm">
            <span className="font-semibold text-ink">{me.userId}</span>
            <span className="text-muted">· {me.tenantName}</span>
            <span className="rounded bg-brand-soft px-2 py-0.5 text-xs font-medium text-brand">
              {me.capabilities.join(", ")}
            </span>
          </div>
        ) : (
          <span className="text-sm text-muted">Chưa chọn người dùng</span>
        )}
      </div>
    </header>
  );
}
