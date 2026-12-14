"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { adjustStock } from "@/lib/data/bff";
import { formatMoney } from "@/lib/format";
import type { StockItem } from "@/lib/types";
import { ErrorAlert } from "./ErrorAlert";

interface StockPanelProps {
  items: StockItem[];
  canAdjust: boolean;
  devUser: string;
}

export function StockPanel({ items, canAdjust, devUser }: StockPanelProps) {
  const router = useRouter();
  const [deltas, setDeltas] = useState<Record<string, string>>({});
  const [busySKU, setBusySKU] = useState<string | null>(null);
  const [error, setError] = useState<{ code: string; message: string } | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  async function handleAdjust(sku: string) {
    if (busySKU) return;
    setError(null);
    setNotice(null);
    const delta = parseInt(deltas[sku] || "0", 10);
    if (!Number.isInteger(delta) || delta === 0) {
      setError({ code: "INVALID_ARGUMENT", message: "Vui lòng nhập mức điều chỉnh khác 0 (ví dụ +5 hoặc -2)." });
      return;
    }
    setBusySKU(sku);
    const res = await adjustStock(sku, delta, devUser);
    setBusySKU(null);
    if (!res.ok) {
      setError(res.error);
      return;
    }
    setDeltas((prev) => ({ ...prev, [sku]: "" }));
    setNotice(`Đã cập nhật ${sku}: tồn thực tế ${res.data.item.onHand}, khả dụng ${res.data.item.available}.`);
    router.refresh();
  }

  return (
    <section className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-lg font-bold text-ink">Tồn kho hiện tại</h2>
          <p className="text-xs text-muted">
            {canAdjust ? "Có thể điều chỉnh tồn thực tế (+ / -), luôn đảm bảo on_hand ≥ reserved." : "Chế độ chỉ xem cho tài khoản hiện tại."}
          </p>
        </div>
      </div>

      {error && <ErrorAlert code={error.code} message={error.message} />}
      {notice && (
        <div className="rounded-xl border border-success-border bg-success-soft px-4 py-2.5 text-sm font-medium text-success">
          {notice}
        </div>
      )}

      <div className="overflow-x-auto rounded-2xl border border-border bg-surface shadow-xs">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-border bg-subtle/80 text-xs uppercase tracking-wider text-muted">
            <tr>
              <th className="px-4 py-3 font-semibold">SKU</th>
              <th className="px-4 py-3 font-semibold">Tên mặt hàng</th>
              <th className="px-4 py-3 text-right font-semibold">Đơn giá</th>
              <th className="px-4 py-3 text-right font-semibold">Tồn (on_hand)</th>
              <th className="px-4 py-3 text-right font-semibold">Đang giữ</th>
              <th className="px-4 py-3 text-right font-semibold">Khả dụng</th>
              {canAdjust && <th className="px-4 py-3 font-semibold">Điều chỉnh</th>}
            </tr>
          </thead>
          <tbody className="divide-y divide-border">
            {items.map((it) => (
              <tr key={it.sku} className="transition hover:bg-subtle/40">
                <td className="px-4 py-3 font-mono text-xs font-semibold text-ink">{it.sku}</td>
                <td className="px-4 py-3 font-medium text-ink">{it.name}</td>
                <td className="px-4 py-3 text-right font-mono tabular-nums">{formatMoney(it.unitPrice)}</td>
                <td className="px-4 py-3 text-right font-semibold tabular-nums">{it.onHand}</td>
                <td className="px-4 py-3 text-right tabular-nums text-warning">{it.reserved}</td>
                <td className={`px-4 py-3 text-right font-semibold tabular-nums ${it.available <= 1 ? "text-danger" : "text-success"}`}>
                  {it.available}
                </td>
                {canAdjust && (
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-2">
                      <input
                        type="number"
                        placeholder="±SL"
                        value={deltas[it.sku] ?? ""}
                        onChange={(e) => setDeltas((p) => ({ ...p, [it.sku]: e.target.value }))}
                        className="w-20 rounded-lg border border-border bg-surface px-2.5 py-1 text-sm tabular-nums focus:border-brand focus:outline-none"
                      />
                      <button
                        type="button"
                        disabled={busySKU === it.sku}
                        onClick={() => handleAdjust(it.sku)}
                        className="cursor-pointer rounded-lg border border-brand-border bg-brand-soft px-3 py-1 text-xs font-semibold text-brand transition hover:bg-brand hover:text-surface disabled:opacity-50"
                      >
                        {busySKU === it.sku ? "Đang lưu..." : "Cập nhật"}
                      </button>
                    </div>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
