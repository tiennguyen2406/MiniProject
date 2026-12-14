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

  async function handleApprove() {
    if (busy) return;
    setError(null);
    setBusy(true);
    const res = await approveOrder(orderId, devUser);
    setBusy(false);
    if (!res.ok) {
      setError(res.error);
      return;
    }
    router.refresh();
  }

  async function handleReject() {
    if (busy) return;
    setError(null);
    setBusy(true);
    const res = await rejectOrder(orderId, reason, devUser);
    setBusy(false);
    if (!res.ok) {
      setError(res.error);
      return;
    }
    setShowRejectBox(false);
    router.refresh();
  }

  async function handleCancel() {
    if (busy) return;
    setError(null);
    setBusy(true);
    const res = await cancelOrder(orderId, devUser);
    setBusy(false);
    if (!res.ok) {
      setError(res.error);
      return;
    }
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
            onClick={handleApprove}
            className="cursor-pointer rounded-lg bg-success px-4 py-2 text-sm font-semibold text-surface disabled:opacity-50"
          >
            {busy ? "Đang xử lý..." : "Duyệt"}
          </button>
        )}

        {canReject && (
          <button
            type="button"
            disabled={busy}
            onClick={() => setShowRejectBox((v) => !v)}
            className="cursor-pointer rounded-lg bg-danger px-4 py-2 text-sm font-semibold text-surface disabled:opacity-50"
          >
            Từ chối
          </button>
        )}

        {canCancel && (
          <button
            type="button"
            disabled={busy}
            onClick={handleCancel}
            className="cursor-pointer rounded-lg bg-warning px-4 py-2 text-sm font-semibold text-surface disabled:opacity-50"
          >
            {busy ? "Đang hủy..." : "Hủy đơn"}
          </button>
        )}

        {status === "APPROVED" && (
          <button
            type="button"
            onClick={() => router.refresh()}
            className="cursor-pointer rounded-lg border border-border bg-surface px-4 py-2 text-sm font-medium text-ink hover:border-brand"
          >
            Làm mới
          </button>
        )}
      </div>

      {showRejectBox && canReject && (
        <div className="space-y-2 rounded-lg border border-border bg-subtle p-4">
          <label className="block text-sm font-medium text-ink">
            Lý do từ chối (10–500 ký tự)
          </label>
          <textarea
            rows={3}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder="Nhập lý do từ chối đơn hàng..."
            className="w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm"
          />
          <button
            type="button"
            disabled={busy}
            onClick={handleReject}
            className="cursor-pointer rounded-lg bg-danger px-4 py-2 text-sm font-semibold text-surface disabled:opacity-50"
          >
            Xác nhận từ chối
          </button>
        </div>
      )}
    </div>
  );
}
