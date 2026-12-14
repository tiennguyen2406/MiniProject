import type { Money } from "./types";

// Format money from decimal string (never float/number arithmetic) to e.g. "1.250.000 ₫".
export function formatMoney(money?: Money | null): string {
  if (!money || !money.amount) {
    return "0 ₫";
  }
  const trimmed = money.amount.trim();
  const negative = trimmed.startsWith("-");
  const unsigned = negative ? trimmed.slice(1) : trimmed;
  const [intPartRaw, fracPartRaw] = unsigned.split(".");
  const intPart = (intPartRaw || "0").replace(/^0+(?=\d)/, "");
  const grouped = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, ".");
  const hasNonZeroFrac = fracPartRaw && /[1-9]/.test(fracPartRaw);
  const formatted = hasNonZeroFrac ? `${grouped},${fracPartRaw}` : grouped;
  return `${negative ? "-" : ""}${formatted} ₫`;
}

// Format UTC ISO timestamp to Vietnam time (Asia/Ho_Chi_Minh).
export function formatDateTime(iso?: string | null): string {
  if (!iso) {
    return "—";
  }
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return iso;
  }
  return new Intl.DateTimeFormat("vi-VN", {
    timeZone: "Asia/Ho_Chi_Minh",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  }).format(date);
}

const STATUS_LABELS: Record<string, string> = {
  PENDING_APPROVAL: "Chờ duyệt",
  APPROVED: "Đã duyệt (chờ giữ kho)",
  RESERVED: "Đã giữ hàng",
  OUT_OF_STOCK: "Thiếu hàng",
  REJECTED: "Bị từ chối",
  CANCELLED: "Đã hủy",
};

export function statusLabel(status: string): string {
  return STATUS_LABELS[status] ?? status;
}
