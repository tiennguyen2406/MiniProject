"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { approveOrder, cancelOrder, rejectOrder } from "@/lib/data/bff";
import { ErrorAlert } from "./ErrorAlert";

interface OrderActionsProps {
  orderId: string;
  status: string;
  allowedActions: string[];
  devUser: string;
}

export function OrderActions({
  orderId,
  status,
  allowedActions,
  devUser,
}: OrderActionsProps) {
  const router = useRouter();
  const [reason, setReason] = useState("");
  const [showRejectBox, setShowRejectBox] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<{ code: string; message: string } | null>(null);

  const canApprove = allowedActions.includes("APPROVE");
  const canReject = allowedActions.includes("REJECT");
  const canCancel = allowedActions.includes("CANCEL");
  const runeCount = Array.from(reason).length;

  async function runAction(fn: () => ReturnType<typeof approveOrder>, closeReject?: boolean) {
    if (busy) return;
    setError(null);
    setBusy(true);
    const res = await fn();
    setBusy(false);
    if (!res.ok) {
      setError(res.error);
      return;
    }
    if (closeReject) setShowRejectBox(false);
    router.refresh();
  }

  return (
    <div className="space-y-3">
      {error && <ErrorAlert code={error.code} message={error.message} />}

      <div className="flex flex-wrap items-center gap-3">
        {canApprove && (
          <button
            type="button"
            disabled={busy}
            onClick={() => runAction(() => approveOrder(orderId, devUser))}
            className="cursor-pointer rounded-xl bg-success px-4 py-2 text-sm font-semibold text-surface shadow-xs transition hover:opacity-90 disabled:opacity-50"
          >
            {busy ? "Đang xử lý..." : "Duyệt đơn"}
          </button>
        )}

        {canReject && (
          <button
            type="button"
            disabled={busy}
            onClick={() => setShowRejectBox((v) => !v)}
            className="cursor-pointer rounded-xl bg-danger px-4 py-2 text-sm font-semibold text-surface shadow-xs transition hover:opacity-90 disabled:opacity-50"
          >
            Từ chối
          </button>
        )}

        {canCancel && (
          <button
            type="button"
            disabled={busy}
            onClick={() => runAction(() => cancelOrder(orderId, devUser))}
            className="cursor-pointer rounded-xl bg-warning px-4 py-2 text-sm font-semibold text-surface shadow-xs transition hover:opacity-90 disabled:opacity-50"
          >
            {busy ? "Đang hủy..." : "Hủy đơn"}
          </button>
        )}

        {status === "APPROVED" && (
          <button
            type="button"
            onClick={() => router.refresh()}
            className="cursor-pointer rounded-xl border border-border bg-surface px-4 py-2 text-sm font-medium text-ink transition hover:border-brand hover:text-brand"
          >
            Làm mới trạng thái
          </button>
        )}
      </div>

      {showRejectBox && canReject && (
        <div className="space-y-3 rounded-2xl border border-border bg-surface p-5 shadow-xs">
          <div className="flex items-center justify-between gap-2">
            <label className="text-sm font-semibold text-ink">
              Lý do từ chối (10–500 ký tự Unicode)
            </label>
            <span className={`font-mono text-xs ${runeCount < 10 || runeCount > 500 ? "text-danger" : "text-success"}`}>
              {runeCount} / 500
            </span>
          </div>
          <textarea
            rows={3}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder="Nhập lý do từ chối đơn hàng..."
            className="w-full rounded-xl border border-border bg-canvas px-3 py-2 text-sm focus:border-brand focus:bg-surface focus:outline-none focus:ring-2 focus:ring-brand/20"
          />
          <button
            type="button"
            disabled={busy}
            onClick={() => runAction(() => rejectOrder(orderId, reason, devUser), true)}
            className="cursor-pointer rounded-xl bg-danger px-4 py-2 text-sm font-semibold text-surface transition hover:opacity-90 disabled:opacity-50"
          >
            Xác nhận từ chối
          </button>
        </div>
      )}
    </div>
  );
}
