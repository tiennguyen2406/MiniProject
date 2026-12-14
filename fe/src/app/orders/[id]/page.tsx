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
      <main className="mx-auto max-w-5xl space-y-6 px-6 py-8">
        <div className="flex items-center justify-between">
          <h1 className="text-2xl font-bold text-ink">
            {order ? `Đơn hàng ${order.code}` : "Chi tiết đơn hàng"}
          </h1>
          <Link href="/orders" className="text-sm font-medium text-brand">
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
            <div className="grid gap-4 rounded-xl border border-border bg-surface p-5 sm:grid-cols-2">
              <div>
                <p className="text-xs text-muted">Trạng thái</p>
                <div className="mt-1">
                  <StatusBadge status={order.status} />
                </div>
              </div>
              <div>
                <p className="text-xs text-muted">Tổng tiền</p>
                <p className="mt-1 text-lg font-bold text-ink">
                  {formatMoney(order.totalAmount)}
                </p>
              </div>
              <div>
                <p className="text-xs text-muted">Người lập</p>
                <p className="mt-1 text-sm font-medium">{order.createdBy}</p>
              </div>
              <div>
                <p className="text-xs text-muted">Giờ tạo (Việt Nam)</p>
                <p className="mt-1 text-sm">{formatDateTime(order.createdAt)}</p>
              </div>
              {order.decidedBy && (
                <div>
                  <p className="text-xs text-muted">Người quyết định</p>
                  <p className="mt-1 text-sm font-medium">{order.decidedBy}</p>
                </div>
              )}
              {order.rejectReason && (
                <div className="sm:col-span-2">
                  <p className="text-xs text-muted">Lý do từ chối</p>
                  <p className="mt-1 text-sm text-danger">{order.rejectReason}</p>
                </div>
              )}
            </div>

            <OrderActions
              orderId={order.id}
              status={order.status}
              allowedActions={order.allowedActions}
              devUser={devUser}
            />

            <div className="overflow-x-auto rounded-xl border border-border bg-surface">
              <table className="w-full text-left text-sm">
                <thead className="border-b border-border bg-subtle text-muted">
                  <tr>
                    <th className="px-4 py-3 font-medium">Mã hàng</th>
                    <th className="px-4 py-3 font-medium">Số lượng</th>
                    <th className="px-4 py-3 font-medium">Đơn giá</th>
                    <th className="px-4 py-3 font-medium">Thành tiền</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border">
                  {order.lines.map((l) => (
                    <tr key={l.id}>
                      <td className="px-4 py-3 font-mono text-xs">{l.sku}</td>
                      <td className="px-4 py-3">{l.quantity}</td>
                      <td className="px-4 py-3">{formatMoney(l.unitPrice)}</td>
                      <td className="px-4 py-3 font-medium">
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
