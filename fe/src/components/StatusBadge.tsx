import { statusLabel } from "@/lib/format";

const BADGE_STYLES: Record<string, { badge: string; dot: string }> = {
  PENDING_APPROVAL: {
    badge: "border-warning-border bg-warning-soft text-warning",
    dot: "bg-warning",
  },
  APPROVED: {
    badge: "border-brand-border bg-brand-soft text-brand",
    dot: "bg-brand",
  },
  RESERVED: {
    badge: "border-success-border bg-success-soft text-success",
    dot: "bg-success",
  },
  OUT_OF_STOCK: {
    badge: "border-danger-border bg-danger-soft text-danger",
    dot: "bg-danger",
  },
  REJECTED: {
    badge: "border-danger-border bg-danger-soft text-danger",
    dot: "bg-danger",
  },
  CANCELLED: {
    badge: "border-border bg-subtle text-muted",
    dot: "bg-muted",
  },
};

export function StatusBadge({ status }: { status: string }) {
  const style = BADGE_STYLES[status] ?? {
    badge: "border-border bg-subtle text-muted",
    dot: "bg-muted",
  };
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-semibold ${style.badge}`}
    >
      <span className={`h-1.5 w-1.5 rounded-full ${style.dot}`} />
      {statusLabel(status)}
    </span>
  );
}
