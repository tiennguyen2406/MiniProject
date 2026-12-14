import { statusLabel } from "@/lib/format";

const BADGE_CLASSES: Record<string, string> = {
  PENDING_APPROVAL: "bg-warning-soft text-warning",
  APPROVED: "bg-brand-soft text-brand",
  RESERVED: "bg-success-soft text-success",
  OUT_OF_STOCK: "bg-danger-soft text-danger",
  REJECTED: "bg-danger-soft text-danger",
  CANCELLED: "bg-subtle text-muted",
};

export function StatusBadge({ status }: { status: string }) {
  const cls = BADGE_CLASSES[status] ?? "bg-subtle text-muted";
  return (
    <span className={`inline-block rounded-full px-2.5 py-0.5 text-xs font-semibold ${cls}`}>
      {statusLabel(status)}
    </span>
  );
}
