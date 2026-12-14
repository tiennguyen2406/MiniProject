import { TopNav } from "@/components/TopNav";
import { UserSelector } from "@/components/UserSelector";
import { getMe } from "@/lib/data/bff";
import { getDevUserFromCookie } from "@/lib/data/session";

export default async function HomePage() {
  const devUser = await getDevUserFromCookie();
  const meRes = devUser ? await getMe(devUser) : null;
  const me = meRes?.ok ? meRes.data : null;

  return (
    <div className="min-h-screen">
      <TopNav me={me} />
      <main className="mx-auto max-w-6xl space-y-6 px-6 py-8">
        <div className="rounded-2xl border border-border bg-surface p-6 shadow-xs">
          <span className="inline-block rounded-full border border-brand-border bg-brand-soft px-3 py-0.5 text-xs font-semibold text-brand">
            Demo đa tenant (RLS + Outbox + Saga)
          </span>
          <h1 className="mt-3 text-2xl font-bold tracking-tight text-ink">
            Chọn tài khoản làm việc
          </h1>
          <p className="mt-1 text-sm text-muted">
            Chọn một tài khoản mẫu để lưu phiên làm việc cục bộ và kiểm tra phân quyền, cách ly dữ liệu theo công ty.
          </p>
        </div>

        <UserSelector currentUser={devUser} />
      </main>
    </div>
  );
}
