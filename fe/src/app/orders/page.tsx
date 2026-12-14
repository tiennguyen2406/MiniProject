import Link from "next/link";
import { ErrorAlert } from "@/components/ErrorAlert";
import { StatusBadge } from "@/components/StatusBadge";
import { StockPanel } from "@/components/StockPanel";
import { TopNav } from "@/components/TopNav";
import { getMe, listOrders, listStockItems } from "@/lib/data/bff";
import { getDevUserFromCookie } from "@/lib/data/session";
import { formatDateTime, formatMoney } from "@/lib/format";

export default async function OrdersPage() {
  const devUser = await getDevUserFromCookie();
  const [meRes, ordersRes, stockRes] = await Promise.all([
    getMe(devUser),
    listOrders(devUser),
    listStockItems(devUser),
  ]);

  const me = meRes.ok ? meRes.data : null;
  const canCreate = me?.capabilities.includes("order.create") ?? false;
  const canAdjust = me?.capabilities.includes("stock.adjust") ?? false;
  const orders = ordersRes.ok ? ordersRes.data.orders : [];
  const pendingCount = orders.filter((o) => o.status === "PENDING_APPROVAL").length;
  const reservedCount = orders.filter((o) => o.status === "RESERVED").length;

  return (
    <div className="min-h-screen">
      <TopNav me={me} />
      <main className="mx-auto max-w-6xl space-y-8 px-6 py-8">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h1 className="text-2xl font-bold tracking-tight text-ink">
              Đơn hàng & Tồn kho
            </h1>
            <p className="mt-0.5 text-sm text-muted">
              {me ? `Dữ liệu tách biệt của ${me.tenantName}` : "Vui lòng chọn người dùng để xem dữ liệu"}
            </p>
          </div>
          {canCreate && (
            <Link
              href="/orders/new"
              className="rounded-xl bg-brand px-4 py-2.5 text-sm font-semibold text-surface shadow-xs transition hover:bg-brand-hover"
            >
              + Tạo đơn mới
            </Link>
          )}
        </div>

        {!meRes.ok && <ErrorAlert code={meRes.error.code} message={meRes.error.message} />}
        {meRes.ok && !ordersRes.ok && (
          <ErrorAlert code={ordersRes.error.code} message={ordersRes.error.message} />
        )}

        {ordersRes.ok && (
          <div className="grid gap-4 sm:grid-cols-3">
            <div className="rounded-2xl border border-border bg-surface p-4 shadow-xs">
              <p className="text-xs font-medium text-muted">Tổng số đơn</p>
              <p className="mt-1 text-2xl font-bold tabular-nums text-ink">{orders.length}</p>
            </div>
            <div className="rounded-2xl border border-warning-border bg-warning-soft/50 p-4 shadow-xs">
              <p className="text-xs font-medium text-warning">Đang chờ duyệt</p>
              <p className="mt-1 text-2xl font-bold tabular-nums text-warning">{pendingCount}</p>
            </div>
            <div className="rounded-2xl border border-success-border bg-success-soft/50 p-4 shadow-xs">
              <p className="text-xs font-medium text-success">Đã giữ hàng</p>
              <p className="mt-1 text-2xl font-bold tabular-nums text-success">{reservedCount}</p>
            </div>
          </div>
        )}

        {ordersRes.ok && orders.length === 0 && (
          <div className="rounded-2xl border border-dashed border-border bg-surface p-10 text-center text-sm text-muted">
            Chưa có đơn hàng nào cho công ty hiện tại.
          </div>
        )}

        {ordersRes.ok && orders.length > 0 && (
          <div className="overflow-x-auto rounded-2xl border border-border bg-surface shadow-xs">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-border bg-subtle/80 text-xs uppercase tracking-wider text-muted">
                <tr>
                  <th className="px-4 py-3 font-semibold">Mã đơn</th>
                  <th className="px-4 py-3 font-semibold">Người lập</th>
                  <th className="px-4 py-3 text-right font-semibold">Tổng tiền</th>
                  <th className="px-4 py-3 font-semibold">Trạng thái</th>
                  <th className="px-4 py-3 font-semibold">Giờ tạo</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {orders.map((o) => (
                  <tr key={o.id} className="transition hover:bg-subtle/40">
                    <td className="px-4 py-3 font-mono text-xs font-semibold text-brand">
                      <Link href={`/orders/${o.id}`} className="hover:underline">
                        {o.code}
                      </Link>
                    </td>
                    <td className="px-4 py-3 font-medium text-ink">{o.createdBy}</td>
                    <td className="px-4 py-3 text-right font-mono font-semibold tabular-nums">
                      {formatMoney(o.totalAmount)}
                    </td>
                    <td className="px-4 py-3">
                      <StatusBadge status={o.status} />
                    </td>
                    <td className="px-4 py-3 text-xs tabular-nums text-muted">
                      {formatDateTime(o.createdAt)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        {stockRes.ok && stockRes.data.items.length > 0 && (
          <StockPanel items={stockRes.data.items} canAdjust={canAdjust} devUser={devUser} />
        )}
      </main>
    </div>
  );
}
