import type {
  ApiResult,
  MeResponse,
  Order,
  StockItem,
} from "../types";

const BFF_BASE_URL =
  process.env.NEXT_PUBLIC_BFF_URL ?? "http://127.0.0.1:8080";

async function requestBFF<T>(
  path: string,
  devUser: string,
  init?: RequestInit
): Promise<ApiResult<T>> {
  if (!devUser) {
    return {
      ok: false,
      error: { code: "UNAUTHENTICATED", message: "Chưa chọn người dùng mẫu." },
    };
  }
  try {
    const headers = new Headers(init?.headers);
    headers.set("X-Dev-User", devUser);
    if (init?.body && !headers.has("Content-Type")) {
      headers.set("Content-Type", "application/json");
    }
    const res = await fetch(`${BFF_BASE_URL}${path}`, {
      ...init,
      headers,
      cache: "no-store",
    });
    const json = await res.json().catch(() => null);
    if (!res.ok) {
      return {
        ok: false,
        error: {
          code: json?.code ?? `HTTP_${res.status}`,
          message: json?.message ?? "Không thể kết nối tới dịch vụ BFF.",
        },
      };
    }
    return { ok: true, data: json as T };
  } catch {
    return {
      ok: false,
      error: {
        code: "BFF_UNREACHABLE",
        message: "Không thể kết nối tới BFF (kiểm tra service bff đang chạy).",
      },
    };
  }
}

export function getMe(devUser: string): Promise<ApiResult<MeResponse>> {
  return requestBFF<MeResponse>("/api/me", devUser);
}

export function listStockItems(
  devUser: string
): Promise<ApiResult<{ items: StockItem[] }>> {
  return requestBFF<{ items: StockItem[] }>("/api/stock-items", devUser);
}

export function listOrders(
  devUser: string
): Promise<ApiResult<{ orders: Order[] }>> {
  return requestBFF<{ orders: Order[] }>("/api/orders", devUser);
}

export function getOrder(
  id: string,
  devUser: string
): Promise<ApiResult<{ order: Order }>> {
  return requestBFF<{ order: Order }>(`/api/orders/${encodeURIComponent(id)}`, devUser);
}

export function createOrder(
  lines: Array<{ sku: string; quantity: number }>,
  idempotencyKey: string,
  devUser: string
): Promise<ApiResult<{ order: Order }>> {
  return requestBFF<{ order: Order }>("/api/orders", devUser, {
    method: "POST",
    headers: { "Idempotency-Key": idempotencyKey },
    body: JSON.stringify({ lines }),
  });
}

export function approveOrder(
  id: string,
  devUser: string
): Promise<ApiResult<{ order: Order }>> {
  return requestBFF<{ order: Order }>(
    `/api/orders/${encodeURIComponent(id)}/approve`,
    devUser,
    { method: "POST" }
  );
}

export function rejectOrder(
  id: string,
  reason: string,
  devUser: string
): Promise<ApiResult<{ order: Order }>> {
  return requestBFF<{ order: Order }>(
    `/api/orders/${encodeURIComponent(id)}/reject`,
    devUser,
    {
      method: "POST",
      body: JSON.stringify({ reason }),
    }
  );
}

export function cancelOrder(
  id: string,
  devUser: string
): Promise<ApiResult<{ order: Order }>> {
  return requestBFF<{ order: Order }>(
    `/api/orders/${encodeURIComponent(id)}/cancel`,
    devUser,
    { method: "POST" }
  );
}

export function adjustStock(
  sku: string,
  delta: number,
  devUser: string
): Promise<ApiResult<{ item: StockItem }>> {
  return requestBFF<{ item: StockItem }>(
    `/api/stock-items/${encodeURIComponent(sku)}/adjust`,
    devUser,
    {
      method: "POST",
      body: JSON.stringify({ delta }),
    }
  );
}
