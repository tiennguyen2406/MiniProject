import Link from "next/link";
import { ErrorAlert } from "@/components/ErrorAlert";
import { StatusBadge } from "@/components/StatusBadge";
import { TopNav } from "@/components/TopNav";
import { getMe, listOrders } from "@/lib/data/bff";
import { getDevUserFromCookie } from "@/lib/data/session";
import { formatDateTime, formatMoney } from "@/lib/format";

export default async function OrdersPage() {
  const devUser = await getDevUserFromCookie();
  const [meRes, ordersRes] = await Promise.all([
    getMe(devUser),
    listOrders(devUser),
  ]);

  const me = meRes.ok ? meRes.data : null;
  const canCreate = me?.capabilities.includes("order.create") ?? false;

  return (
    <div className="min-h-screen">
      <TopNav me={me} />
      <main className="mx-auto max-w-5xl space-y-6 px-6 py-8">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <h1 className="text-2xl font-bold text-ink">Danh sách đơn hàng</h1>
          {canCreate && (
            <Link
              href="/orders/new"
              className="rounded-lg bg-brand px-4 py-2 text-sm font-semibold text-surface hover:bg-brand-hover"
            >
              Tạo đơn
            </Link>
          )}
        </div>

        {!meRes.ok && (
          <ErrorAlert code={meRes.error.code} message={meRes.error.message} />
        )}

        {meRes.ok && !ordersRes.ok && (
          <ErrorAlert
            code={ordersRes.error.code}
            message={ordersRes.error.message}
          />
        )}

        {ordersRes.ok && ordersRes.data.orders.length === 0 && (
          <div className="rounded-xl border border-border bg-surface p-8 text-center text-sm text-muted">
            Chưa có đơn hàng nào cho công ty hiện tại.
          </div>
        )}

        {ordersRes.ok && ordersRes.data.orders.length > 0 && (
          <div className="overflow-x-auto rounded-xl border border-border bg-surface">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-border bg-subtle text-muted">
                <tr>
                  <th className="px-4 py-3 font-medium">Mã đơn</th>
                  <th className="px-4 py-3 font-medium">Người lập</th>
                  <th className="px-4 py-3 font-medium">Tổng tiền</th>
                  <th className="px-4 py-3 font-medium">Trạng thái</th>
                  <th className="px-4 py-3 font-medium">Giờ tạo</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {ordersRes.data.orders.map((o) => (
                  <tr key={o.id} className="hover:bg-subtle">
                    <td className="px-4 py-3 font-semibold text-brand">
                      <Link href={`/orders/${o.id}`}>{o.code}</Link>
                    </td>
                    <td className="px-4 py-3">{o.createdBy}</td>
                    <td className="px-4 py-3 font-medium">
                      {formatMoney(o.totalAmount)}
                    </td>
                    <td className="px-4 py-3">
                      <StatusBadge status={o.status} />
                    </td>
                    <td className="px-4 py-3 text-muted">
                      {formatDateTime(o.createdAt)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </main>
    </div>
  );
}
