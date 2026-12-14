"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { createOrder } from "@/lib/data/bff";
import { formatMoney } from "@/lib/format";
import type { Order, StockItem } from "@/lib/types";
import { ErrorAlert } from "./ErrorAlert";

interface CreateOrderFormProps {
  items: StockItem[];
  devUser: string;
}

export function CreateOrderForm({ items, devUser }: CreateOrderFormProps) {
  const idempotencyKey = useMemo(() => crypto.randomUUID(), []);
  const [quantities, setQuantities] = useState<Record<string, string>>({});
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<{ code: string; message: string } | null>(null);
  const [createdOrder, setCreatedOrder] = useState<Order | null>(null);

  function updateQty(sku: string, val: string) {
    setQuantities((prev) => ({ ...prev, [sku]: val }));
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (submitting) return;
    setError(null);

    const lines = items
      .map((it) => ({ sku: it.sku, quantity: parseInt(quantities[it.sku] || "0", 10) }))
      .filter((l) => Number.isInteger(l.quantity) && l.quantity > 0);

    if (lines.length === 0) {
      setError({ code: "INVALID_ARGUMENT", message: "Vui lòng nhập số lượng lớn hơn 0 cho ít nhất một mặt hàng." });
      return;
    }

    setSubmitting(true);
    const res = await createOrder(lines, idempotencyKey, devUser);
    setSubmitting(false);

    if (!res.ok) {
      setError(res.error);
      return;
    }
    setCreatedOrder(res.data.order);
  }

  if (createdOrder) {
    return (
      <div className="space-y-4 rounded-2xl border border-success-border bg-success-soft p-6 shadow-xs">
        <div className="flex items-center gap-2">
          <span className="inline-flex h-6 w-6 items-center justify-center rounded-full bg-success text-xs font-bold text-surface">
            ✓
          </span>
          <h2 className="text-lg font-bold text-success">
            Đã tạo đơn {createdOrder.code}
          </h2>
        </div>
        <p className="text-sm text-ink">
          Tổng tiền (do service đơn tính):{" "}
          <span className="font-mono text-base font-bold">{formatMoney(createdOrder.totalAmount)}</span>
        </p>
        <div className="flex flex-wrap gap-3">
          <Link
            href={`/orders/${createdOrder.id}`}
            className="rounded-xl bg-brand px-4 py-2 text-sm font-semibold text-surface transition hover:bg-brand-hover"
          >
            Xem chi tiết đơn
          </Link>
          <Link
            href="/orders"
            className="rounded-xl border border-border bg-surface px-4 py-2 text-sm font-medium text-ink transition hover:border-brand"
          >
            Về danh sách đơn
          </Link>
        </div>
      </div>
    );
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-4">
      {error && <ErrorAlert code={error.code} message={error.message} />}

      <div className="overflow-x-auto rounded-2xl border border-border bg-surface shadow-xs">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-border bg-subtle/80 text-xs uppercase tracking-wider text-muted">
            <tr>
              <th className="px-4 py-3 font-semibold">Mã hàng</th>
              <th className="px-4 py-3 font-semibold">Tên mặt hàng</th>
              <th className="px-4 py-3 text-right font-semibold">Đơn giá</th>
              <th className="px-4 py-3 text-right font-semibold">Khả dụng</th>
              <th className="px-4 py-3 font-semibold">Số lượng đặt</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border">
            {items.map((it) => (
              <tr key={it.sku} className="transition hover:bg-subtle/40">
                <td className="px-4 py-3 font-mono text-xs font-semibold text-ink">{it.sku}</td>
                <td className="px-4 py-3 font-medium text-ink">{it.name}</td>
                <td className="px-4 py-3 text-right font-mono tabular-nums">{formatMoney(it.unitPrice)}</td>
                <td className="px-4 py-3 text-right tabular-nums">
                  {it.available <= 1 ? (
                    <span className="rounded-full border border-warning-border bg-warning-soft px-2 py-0.5 text-xs font-semibold text-warning">
                      Còn {it.available}
                    </span>
                  ) : (
                    <span className="font-semibold text-success">{it.available}</span>
                  )}
                </td>
                <td className="px-4 py-3">
                  <input
                    type="number"
                    min={0}
                    max={10000}
                    placeholder="0"
                    value={quantities[it.sku] ?? ""}
                    onChange={(e) => updateQty(it.sku, e.target.value)}
                    className="w-28 rounded-lg border border-border bg-surface px-3 py-1.5 text-sm tabular-nums focus:border-brand focus:outline-none focus:ring-2 focus:ring-brand/20"
                  />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-border bg-surface px-5 py-4 shadow-xs">
        <p className="text-xs text-muted">
          Tổng tiền sẽ do service đơn tính chính xác theo đơn giá kho sau khi tạo đơn.
        </p>
        <button
          type="submit"
          disabled={submitting}
          className="cursor-pointer rounded-xl bg-brand px-5 py-2.5 text-sm font-semibold text-surface shadow-xs transition hover:bg-brand-hover disabled:cursor-not-allowed disabled:opacity-50"
        >
          {submitting ? "Đang tạo đơn..." : "Tạo đơn"}
        </button>
      </div>
    </form>
  );
}
