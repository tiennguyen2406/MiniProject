# Kết quả kiểm tra NEO Mini

## 1. Bảng kết quả tiêu chí AC-01 đến AC-12

| Mã | Tình huống | Kết quả | Tên test tự động |
|---|---|---|---|
| AC-01 | `an` tạo đơn 2 dòng, giá lấy từ kho, tổng đúng đến đồng | Đạt | `TestCreateOrder_AC01_UsesStockPriceAndExactTotal` |
| AC-02 | `an` (không có `order.approve`) duyệt đơn bị `PERMISSION_DENIED`; web không hiện nút | Đạt | `TestApprove_AC02_MissingApproveCapabilityDenied` |
| AC-03 | `binh` tự duyệt đơn mình lập bị `PERMISSION_DENIED` (`SELF_APPROVAL`) | Đạt | `TestApprove_AC03_SelfApprovalDenied` |
| AC-04 | `dung` (tenant B) xem đơn/hàng tenant A bị `NOT_FOUND`; SQL bằng `mini_app` ra 0 dòng | Đạt | `TestOrderRLS_AC04_CrossTenantGetOrder`, `TestStockRLS_AC04_CrossTenantIsolation` |
| AC-05 | `chi` duyệt đơn đủ hàng → đơn sang `RESERVED`, `reserved` tăng đúng | Đạt | `TestSaga_AC05_ApproveSufficientStockReserved` |
| AC-06 | Duyệt đơn có 1 dòng thiếu hàng → đơn sang `OUT_OF_STOCK`, không giữ dòng nào | Đạt | `TestSaga_AC06_ApproveInsufficientStockOutOfStock` |
| AC-07 | Giao trùng sự kiện `mini.ord.order.approved` 2 lần → chỉ giữ hàng 1 lần | Đạt | `TestReserve_AC07_DuplicateOrderApprovedEvent` |
| AC-08 | Hai đơn tranh mặt hàng còn 1 xử lý song song (20 lần liền) → đúng 1 giữ, 1 thiếu | Đạt | `TestReserve_AC08_ConcurrentLastUnitContention` |
| AC-09 | Duyệt đơn đang `REJECTED` → `FAILED_PRECONDITION` (`INVALID_TRANSITION`) | Đạt | `TestApprove_AC09_InvalidTransitionFromRejected` |
| AC-10 | Gửi `CreateOrder` song song cùng `Idempotency-Key` → 1 đơn, mã không nhảy số | Đạt | `TestCreateOrder_AC10_IdempotencyConcurrent` |
| AC-11 | Lý do `"Hết hàng"` (8 ký tự có dấu) bị `INVALID_ARGUMENT`; 500 ký tự có dấu hợp lệ | Đạt | `TestReject_AC11_ReasonUnicodeRuneLength` |
| AC-12 | `mini_app` truy vấn khi chưa đặt `app.tenant_id` báo lỗi; `DELETE` bị từ chối quyền | Đạt | `TestRLS_AC12_MissingTenantAndDeleteDenied` |

## 2. Các lệnh kiểm đã chạy và kết quả thật

### 2.1 Kiểm tra hợp đồng Protobuf, format và phân tích tĩnh (`be/`)
```powershell
buf lint
gofmt -l .
go vet ./...
```
Kết quả:
```text
=== buf lint ===
buf lint: OK
=== gofmt -l . ===
gofmt: OK
=== go vet ./... ===
go vet: OK
```

### 2.2 Unit test (`be/`)
```powershell
go test -v -count=1 ./...
```
Phần cuối kết quả thật:
```text
ok  	github.com/tiennguyen2406/MiniProject/pkg/db	0.022s
ok  	github.com/tiennguyen2406/MiniProject/pkg/inbox	0.017s
ok  	github.com/tiennguyen2406/MiniProject/pkg/money	0.013s
ok  	github.com/tiennguyen2406/MiniProject/pkg/outbox	0.019s
ok  	github.com/tiennguyen2406/MiniProject/pkg/tenant	0.023s
ok  	github.com/tiennguyen2406/MiniProject/services/bff/internal	0.023s
ok  	github.com/tiennguyen2406/MiniProject/services/order/internal/usecase	0.022s
```

### 2.3 Integration test với PostgreSQL & NATS JetStream thật (`be/`)
```powershell
go test -v -tags integration -count=1 ./...
```
Phần cuối kết quả thật:
```text
=== RUN   TestConsumer_EX05_Retries5TimesThenWritesDeadLetter
--- PASS: TestConsumer_EX05_Retries5TimesThenWritesDeadLetter (0.68s)
PASS
ok  	github.com/tiennguyen2406/MiniProject/pkg/inbox	0.700s
=== RUN   TestOrderRLS_AC04_CrossTenantGetOrder
--- PASS: TestOrderRLS_AC04_CrossTenantGetOrder (0.66s)
=== RUN   TestCreateOrder_AC10_IdempotencyConcurrent
--- PASS: TestCreateOrder_AC10_IdempotencyConcurrent (0.33s)
=== RUN   TestOrderAudit_EX06_ApproveRejectLoggedAndAppendOnly
--- PASS: TestOrderAudit_EX06_ApproveRejectLoggedAndAppendOnly (0.27s)
PASS
ok  	github.com/tiennguyen2406/MiniProject/services/order/internal/adapter/grpc	1.288s
=== RUN   TestStockRLS_AC04_CrossTenantIsolation
--- PASS: TestStockRLS_AC04_CrossTenantIsolation (0.46s)
=== RUN   TestRLS_AC12_MissingTenantAndDeleteDenied
--- PASS: TestRLS_AC12_MissingTenantAndDeleteDenied (0.33s)
=== RUN   TestStockAdjust_EX03_SafeAdjustmentAndBelowReservedDenied
--- PASS: TestStockAdjust_EX03_SafeAdjustmentAndBelowReservedDenied (0.17s)
PASS
ok  	github.com/tiennguyen2406/MiniProject/services/stock/internal/adapter/grpc	0.988s
?   	github.com/tiennguyen2406/MiniProject/services/stock/internal/adapter/repo	[no test files]
=== RUN   TestStockItem_ValidateAdjustment_EX03
--- PASS: TestStockItem_ValidateAdjustment_EX03 (0.00s)
PASS
ok  	github.com/tiennguyen2406/MiniProject/services/stock/internal/domain	0.025s
=== RUN   TestReserve_AC07_DuplicateOrderApprovedEvent
--- PASS: TestReserve_AC07_DuplicateOrderApprovedEvent (0.42s)
=== RUN   TestReserve_AC08_ConcurrentLastUnitContention
--- PASS: TestReserve_AC08_ConcurrentLastUnitContention (0.74s)
PASS
ok  	github.com/tiennguyen2406/MiniProject/services/stock/internal/usecase	1.179s
=== RUN   TestSaga_EX02_RelayOffApproveThenRelayOnReserved
--- PASS: TestSaga_EX02_RelayOffApproveThenRelayOnReserved (4.63s)
=== RUN   TestSaga_AC05_ApproveSufficientStockReserved
--- PASS: TestSaga_AC05_ApproveSufficientStockReserved (3.28s)
=== RUN   TestSaga_AC06_ApproveInsufficientStockOutOfStock
--- PASS: TestSaga_AC06_ApproveInsufficientStockOutOfStock (3.37s)
=== RUN   TestSaga_EX01_CancelReservedOrderReleasesStock
--- PASS: TestSaga_EX01_CancelReservedOrderReleasesStock (3.95s)
PASS
ok  	github.com/tiennguyen2406/MiniProject/tests/integration	15.259s
```

### 2.4 Build Frontend Next.js (`fe/`)
```powershell
pnpm build
```
Phần cuối kết quả thật:
```text
Route (app)
┌ ƒ /
├ ○ /_not-found
├ ƒ /orders
├ ƒ /orders/[id]
└ ƒ /orders/new
```

### 2.5 Test E2E giao diện bằng Playwright (`fe/`)
```powershell
pnpm test:e2e
```
Kết quả thật khi chạy với toàn bộ stack (`stock`, `order`, `bff`, `web`, PostgreSQL & NATS JetStream):
```text
Running 3 tests using 1 worker

  ok 1 [chromium] › e2e\order-flow.spec.ts:27:3 › NEO Mini E2E › AC-01, AC-02, AC-05, EX-01: an tao don -> chi duyet RESERVED -> huy don RELEASED (10.2s)
  ok 2 [chromium] › e2e\order-flow.spec.ts:48:3 › NEO Mini E2E › AC-04: dung (Cong ty B) xem don cua an (Cong ty A) bi NOT_FOUND (2.0s)
  ok 3 [chromium] › e2e\order-flow.spec.ts:62:3 › NEO Mini E2E › AC-03, AC-11: binh khong duoc tu duyet; chi tu choi ngan bi chan, du ky tu thanh cong (2.4s)

  3 passed (15.2s)
```

## 3. Kết quả lần chạy đỏ đối chứng âm AC-08

Khi tạm bỏ `FOR UPDATE` ở truy vấn `LockStockItemsBySKUs` (`be/services/stock/queries/stock.sql`), sinh lại `sqlc` và chạy:
```powershell
go test -v -tags integration -count=1 -run TestReserve_AC08_ConcurrentLastUnitContention ./services/stock/internal/usecase
```
Kết quả chạy đỏ thu được:
```text
=== RUN   TestReserve_AC08_ConcurrentLastUnitContention
    reserve_integration_test.go:98: iter 1 goroutine 1 failed: add reserved for DEN-01: ERROR: new row for relation "stock_items" violates check constraint "chk_stock_reserved" (SQLSTATE 23514)
--- FAIL: TestReserve_AC08_ConcurrentLastUnitContention (0.30s)
FAIL
FAIL	github.com/tiennguyen2406/MiniProject/services/stock/internal/usecase	0.313s
FAIL
```
Sau đó đã khôi phục `FOR UPDATE`, sinh lại `sqlc` và chạy lại `go test -v -tags integration -count=1 ./...` đạt xanh toàn bộ.

## 4. Phần mở rộng (EX) và điều chưa làm

- **Phần EX đã làm:**
  - **EX-01 (Hủy đơn đã giữ hàng — bước bù trừ):** Đạt — khi hủy đơn `RESERVED`, service đơn chuyển `CANCELLED` và phát `mini.ord.order.cancelled`; service kho nhận sự kiện qua inbox, khóa dòng theo `sku` và nhả lại số lượng `reserved` (kiểm chứng bởi `TestCancel_EX01_ReservedOrderCancelledAndInvalidFromPending` và `TestSaga_EX01_CancelReservedOrderReleasesStock`).
  - **EX-02 (Tắt relay, duyệt đơn, bật lại relay):** Đạt — khi đặt `OUTBOX_RELAY_ENABLED=false` ở service đơn, duyệt đơn xong đơn vẫn ở `APPROVED`, kho chưa giữ hàng và `mini_order.outbox` còn `1` dòng chưa phát (`published_at IS NULL`); sau khi bật lại relay (`OUTBOX_RELAY_ENABLED=true`), sự kiện tự động được phát tới kho và đơn chuyển sang `RESERVED` (kiểm chứng bởi `TestSaga_EX02_RelayOffApproveThenRelayOnReserved`).
  - **EX-03 (Thủ kho điều chỉnh tồn, không được làm `on_hand < reserved`):** Đạt — bổ sung RPC `AdjustStock` và endpoint BFF `POST /api/stock-items/{sku}/adjust` kiểm tra capability `stock.adjust`, khóa dòng `FOR UPDATE`, kiểm tra `on_hand + delta >= reserved` (trả `FAILED_PRECONDITION` / `ON_HAND_BELOW_RESERVED` nếu vi phạm), giữ biên `on_hand == reserved` hợp lệ và cách ly chéo tenant bằng RLS (kiểm chứng bởi `TestStockItem_ValidateAdjustment_EX03` và `TestStockAdjust_EX03_SafeAdjustmentAndBelowReservedDenied`).
  - **EX-04 (Test E2E giao diện bằng Playwright):** Đạt — bộ kịch bản Chromium trong `fe/e2e/order-flow.spec.ts` chạy qua toàn bộ stack thật kiểm chứng 3 luồng: `an` tạo đơn → `chi` duyệt (`RESERVED`) → hủy đơn (`CANCELLED`), `dung` xem đơn Công ty A bị `NOT_FOUND`, `binh` không thể tự duyệt & từ chối ngắn/đủ ký tự (`3 passed` trong `15.2s`).
  - **EX-05 (Thử lại tối đa 5 lần khi consumer lỗi tạm rồi ghi `dead_letter`):** Đạt — cấu hình JetStream `MaxDeliver = 5`, consumer gọi `NakWithDelay` ở 4 lần lỗi tạm đầu và ở lần thứ 5 tự động ghi bản ghi vào `<schema>.dead_letter` (có `ENABLE/FORCE ROW LEVEL SECURITY`, quyền `SELECT/INSERT` cho `mini_app`) rồi `Term()` (kiểm chứng bởi `TestConsumer_EX05_Retries5TimesThenWritesDeadLetter`).
  - **EX-06 (Ghi nhật ký kiểm toán bất biến cho Duyệt/Từ chối):** Đạt — ghi bản ghi `mini_order.audit_logs` (`actor`, `action`, `from_status`, `to_status`, `reason`, `created_at`) trong cùng transaction khi Duyệt/Từ chối; bảng chỉ cấp `SELECT/INSERT` cho `mini_app`, bật `ENABLE/FORCE RLS` và có trigger chặn `UPDATE/DELETE` (kiểm chứng bởi `TestOrderAudit_EX06_ApproveRejectLoggedAndAppendOnly`).
- **Điều chưa làm:** Không có — đã hoàn thành và kiểm chứng đầy đủ cả 12/12 tiêu chí bắt buộc (`AC-01`..`AC-12`) và 6/6 phần mở rộng (`EX-01`..`EX-06`).
