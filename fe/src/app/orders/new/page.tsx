import Link from "next/link";
import { CreateOrderForm } from "@/components/CreateOrderForm";
import { ErrorAlert } from "@/components/ErrorAlert";
import { TopNav } from "@/components/TopNav";
import { getMe, listStockItems } from "@/lib/data/bff";
import { getDevUserFromCookie } from "@/lib/data/session";

export default async function NewOrderPage() {
  const devUser = await getDevUserFromCookie();
  const [meRes, stockRes] = await Promise.all([
    getMe(devUser),
    listStockItems(devUser),
  ]);

  const me = meRes.ok ? meRes.data : null;

  return (
    <div className="min-h-screen">
      <TopNav me={me} />
      <main className="mx-auto max-w-6xl space-y-6 px-6 py-8">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h1 className="text-2xl font-bold tracking-tight text-ink">
              Tạo đơn hàng mới
            </h1>
            <p className="mt-0.5 text-sm text-muted">
              Chọn số lượng cho các mặt hàng hiện có trong kho của {me ? me.tenantName : "công ty"}.
            </p>
          </div>
          <Link
            href="/orders"
            className="rounded-xl border border-border bg-surface px-3.5 py-2 text-sm font-medium text-ink transition hover:border-brand hover:text-brand"
          >
            ← Quay lại danh sách
          </Link>
        </div>

        {!meRes.ok && (
          <ErrorAlert code={meRes.error.code} message={meRes.error.message} />
        )}

        {meRes.ok && !stockRes.ok && (
          <ErrorAlert
            code={stockRes.error.code}
            message={stockRes.error.message}
          />
        )}

        {stockRes.ok && stockRes.data.items.length === 0 && (
          <div className="rounded-2xl border border-dashed border-border bg-surface p-10 text-center text-sm text-muted">
            Kho hiện tại chưa có mặt hàng nào.
          </div>
        )}

        {stockRes.ok && stockRes.data.items.length > 0 && (
          <CreateOrderForm items={stockRes.data.items} devUser={devUser} />
        )}
      </main>
    </div>
  );
}
