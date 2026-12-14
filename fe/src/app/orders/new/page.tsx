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
      <main className="mx-auto max-w-5xl space-y-6 px-6 py-8">
        <div className="flex items-center justify-between">
          <h1 className="text-2xl font-bold text-ink">Tạo đơn hàng mới</h1>
          <Link href="/orders" className="text-sm font-medium text-brand">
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
          <div className="rounded-xl border border-border bg-surface p-8 text-center text-sm text-muted">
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
