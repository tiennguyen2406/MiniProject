import Link from "next/link";
import { ErrorAlert } from "@/components/ErrorAlert";
import { OrderActions } from "@/components/OrderActions";
import { StatusBadge } from "@/components/StatusBadge";
import { TopNav } from "@/components/TopNav";
import { getMe, getOrder } from "@/lib/data/bff";
import { getDevUserFromCookie } from "@/lib/data/session";
import { formatDateTime, formatMoney } from "@/lib/format";

export default async function OrderDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const devUser = await getDevUserFromCookie();
  const [meRes, orderRes] = await Promise.all([
    getMe(devUser),
    getOrder(id, devUser),
  ]);

  const me = meRes.ok ? meRes.data : null;
  const order = orderRes.ok ? orderRes.data.order : null;

  return (
    <div className="min-h-screen">
      <TopNav me={me} />
      <main className="mx-auto max-w-6xl space-y-6 px-6 py-8">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="text-2xl font-bold tracking-tight text-ink">
              {order ? `Đơn hàng ${order.code}` : "Chi tiết đơn hàng"}
            </h1>
            {order && <StatusBadge status={order.status} />}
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

        {meRes.ok && !orderRes.ok && (
          <ErrorAlert
            code={orderRes.error.code}
            message={orderRes.error.message}
          />
        )}

        {order && (
          <div className="space-y-6">
            <div className="grid gap-5 rounded-2xl border border-border bg-surface p-6 shadow-xs sm:grid-cols-2">
              <div>
                <p className="text-xs font-medium uppercase tracking-wider text-muted">
                  Tổng tiền
                </p>
                <p className="mt-1 font-mono text-2xl font-bold tabular-nums text-ink">
                  {formatMoney(order.totalAmount)}
                </p>
              </div>
              <div>
                <p className="text-xs font-medium uppercase tracking-wider text-muted">
                  Người lập
                </p>
                <p className="mt-1 text-base font-semibold text-ink">
                  {order.createdBy}
                </p>
              </div>
              <div>
                <p className="text-xs font-medium uppercase tracking-wider text-muted">
                  Giờ tạo (Việt Nam)
                </p>
                <p className="mt-1 text-sm tabular-nums text-ink">
                  {formatDateTime(order.createdAt)}
                </p>
              </div>
              {order.decidedBy && (
                <div>
                  <p className="text-xs font-medium uppercase tracking-wider text-muted">
                    Người quyết định
                  </p>
                  <p className="mt-1 text-sm font-semibold text-ink">
                    {order.decidedBy}
                  </p>
                </div>
              )}
              {order.rejectReason && (
                <div className="rounded-xl border border-danger-border bg-danger-soft/70 p-3 sm:col-span-2">
                  <p className="text-xs font-semibold text-danger">Lý do từ chối</p>
                  <p className="mt-1 text-sm text-ink">{order.rejectReason}</p>
                </div>
              )}
            </div>

            <OrderActions
              orderId={order.id}
              status={order.status}
              allowedActions={order.allowedActions}
              devUser={devUser}
            />

            <div className="overflow-x-auto rounded-2xl border border-border bg-surface shadow-xs">
              <table className="w-full text-left text-sm">
                <thead className="border-b border-border bg-subtle/80 text-xs uppercase tracking-wider text-muted">
                  <tr>
                    <th className="px-4 py-3 font-semibold">Mã hàng</th>
                    <th className="px-4 py-3 text-right font-semibold">Số lượng</th>
                    <th className="px-4 py-3 text-right font-semibold">Đơn giá</th>
                    <th className="px-4 py-3 text-right font-semibold">Thành tiền</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border">
                  {order.lines.map((l) => (
                    <tr key={l.id} className="transition hover:bg-subtle/40">
                      <td className="px-4 py-3 font-mono text-xs font-semibold text-ink">
                        {l.sku}
                      </td>
                      <td className="px-4 py-3 text-right tabular-nums">
                        {l.quantity}
                      </td>
                      <td className="px-4 py-3 text-right font-mono tabular-nums">
                        {formatMoney(l.unitPrice)}
                      </td>
                      <td className="px-4 py-3 text-right font-mono font-semibold tabular-nums text-ink">
                        {formatMoney(l.lineAmount)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}
      </main>
    </div>
  );
}
