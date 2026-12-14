export interface Money {
  amount: string;
  currencyCode: string;
}

export interface StockItem {
  sku: string;
  name: string;
  unitPrice: Money;
  onHand: number;
  reserved: number;
  available: number;
}

export interface OrderLine {
  id: string;
  sku: string;
  quantity: number;
  unitPrice: Money;
  lineAmount: Money;
}

export interface Order {
  id: string;
  code: string;
  status: string;
  createdBy: string;
  decidedBy?: string;
  rejectReason?: string;
  totalAmount: Money;
  lines: OrderLine[];
  allowedActions: string[];
  createdAt: string;
  updatedAt: string;
}

export interface MeResponse {
  userId: string;
  tenantId: string;
  tenantName: string;
  capabilities: string[];
}

export interface ApiError {
  code: string;
  message: string;
}

export type ApiResult<T> =
  | { ok: true; data: T }
  | { ok: false; error: ApiError };

export const SAMPLE_USERS = [
  { id: "an", label: "an — Nhân viên bán (Công ty A)", caps: "Tạo đơn" },
  { id: "binh", label: "binh — Quản lý bán (Công ty A)", caps: "Tạo đơn, Duyệt đơn" },
  { id: "chi", label: "chi — Người duyệt (Công ty A)", caps: "Duyệt đơn" },
  { id: "dung", label: "dung — Quản lý (Công ty B)", caps: "Tạo đơn, Duyệt đơn" },
] as const;
