# NEO Mini — Đặt hàng và Giữ kho

> **Tóm tắt:** Thiết kế kiến trúc, mô hình dữ liệu, hợp đồng giao tiếp và bảng theo dõi tiến độ dự án NEO Mini (Đặt hàng và Giữ kho).
> **Đọc khi:** Cần xem tổng quan bài toán, quyết định kỹ thuật, các bảng CSDL hoặc cập nhật tiến độ công việc.
> **Không cần đọc nếu:** Chỉ cần lệnh cài đặt và chạy thử trên máy (xem hướng dẫn test).

Hệ thống quản lý đặt hàng và giữ tồn kho theo mô hình đa tenant, tách hai microservice Go (`order`, `stock`), một BFF Go và giao diện web Next.js.

## 1. Thông tin

| Mục | Nội dung |
|---|---|
| Người làm | Khải Tiến |
| Mentor | Người giao bài NEO |
| Ticket Jira | chưa có |
| Trạng thái | Đang làm (hoàn thành Ngày 1) |
| Code nằm ở | `be/` (Go services, proto, pkg, deploy) và `fe/` (Next.js) |
| Hướng dẫn test | [huong-dan-thu-neo-mini.md](../testing/huong-dan-thu-neo-mini.md) |

## 2. Mục tiêu và phạm vi

**Mục tiêu** (đo được): Đạt toàn bộ 12 tiêu chí nghiệm thu từ `AC-01` đến `AC-12`, có đối chứng âm cho `AC-08`, không mắc lỗi trượt ngay (tiền dùng số thực, lộ dữ liệu đa tenant, mất đồng bộ sự kiện).

**Làm:** Hai service Go ba tầng (`order`, `stock`) giao tiếp qua gRPC và NATS JetStream (outbox/inbox), BFF chuyển REST sang gRPC, Web Next.js 4 màn hình, PostgreSQL RLS cho mọi bảng có `tenant_id`.

**Không làm:** Không làm đăng nhập Keycloak thật (dùng 4 người dùng mẫu qua header `X-Dev-User`), không phân trang danh sách đơn, chưa làm các mục mở rộng `EX-01` đến `EX-06`.

## 3. Thiết kế

**Bài toán:** Nhân viên bán hàng tạo đơn gồm 1–20 dòng; đơn giá luôn lấy từ service kho. Người có quyền `order.approve` (khác người lập) duyệt hoặc từ chối đơn. Khi đơn được duyệt, service đơn phát sự kiện qua outbox để service kho giữ hàng toàn bộ hoặc từ chối toàn bộ, rồi phản hồi lại trạng thái `RESERVED` hoặc `OUT_OF_STOCK`.

**Cách làm:**

```
web (Next.js) ──REST──► bff (Go) ──gRPC──► order (Go) ──gRPC──► stock (Go)
                                              │                     │
                                         PostgreSQL            PostgreSQL
                                      (schema mini_order)   (schema mini_stock)
                                              └────── NATS JS ──────┘
                                                  (outbox / inbox)
```

| Thành phần | Việc | Thư mục code |
|---|---|---|
| Hợp đồng gRPC | Định nghĩa proto và mã sinh Go bằng Buf | `be/proto/` và `be/gen/go/` |
| Thư viện chung | Danh tính tenant, giao dịch RLS, tiền tệ, outbox, inbox | `be/pkg/` |
| Service kho | Mặt hàng, giữ hàng khóa dòng `FOR UPDATE`, relay & consumer | `be/services/stock/` |
| Service đơn | Tạo đơn, chống trùng, duyệt/từ chối, relay & consumer | `be/services/order/` |
| BFF | Đổi REST JSON sang gRPC, gắn danh tính người dùng mẫu | `be/services/bff/` |
| Giao diện web | 4 màn hình hiển thị và thao tác, không tính nghiệp vụ | `fe/src/` |

**Dữ liệu** (ví dụ phong bì sự kiện giả): `{ "id": "0192f0c4-7a1e-7c3a-9b1d-4f2e8a6c1d00", "type": "mini.ord.order.approved", "source": "order", "tenantId": "11111111-1111-1111-1111-111111111111", "schemaVersion": 1 }`

**Phương án đã cân nhắc:**

| Phương án | Ưu | Nhược | Chọn? |
|---|---|---|---|
| Dùng `shopspring/decimal` trong `pkg/money` | Chính xác tuyệt đối với `NUMERIC(18,2)`, tránh sai số `float64` | Cần chuyển đổi khi qua proto chuỗi | Có |
| Giữ tiền bằng `int64` đơn vị xu | Tốc độ cao | Dễ nhầm hệ số nhân 100 khi đọc/ghi SQL | Không, vì `decimal` an toàn và rõ nghĩa hơn |
| Tạo role `mini_app`/`mini_relay` qua script env | Không lộ mật khẩu trong file SQL migration | Cần chạy 1 bước init trước khi migrate | Có |

**Thư viện thêm** (phiên bản chuẩn): `pgx/v5 v5.13.0`, `grpc v1.85.0`, `nats.go v1.55.0`, `uuid v1.6.0`, `shopspring/decimal v1.6.0`.

**Rủi ro:** Hai giao dịch giữ hàng cùng lúc trên mặt hàng chỉ còn 1 cái dễ gây âm tồn kho nếu đọc rồi mới ghi; khắc phục bằng `SELECT ... ORDER BY sku FOR UPDATE` và ràng buộc `CHECK (reserved >= 0 AND on_hand >= reserved)`.

## 4. Tiến độ

### Cần làm

| Mã | Việc | Ghi chú |
|---|---|---|
| `NM-005` | Service `order` (domain, usecase, repo, gRPC, chống trùng `Idempotency-Key`) và test `AC-01..03`, `AC-09..11` | Ngày 2 |
| `NM-006` | Triển khai `pkg/outbox`, `pkg/inbox`, giữ hàng bất đồng bộ và test `AC-05..08` + đối chứng âm | Ngày 3 |
| `NM-007` | Xây dựng `services/bff` và 4 màn hình `fe/` Next.js | Ngày 4 |
| `NM-008` | Hoàn thiện `README.md` và báo cáo kết quả thật `KET-QUA.md` | Ngày 4 |

### Câu hỏi chờ trả lời

| Câu hỏi | Lựa chọn | Trả lời |
|---|---|---|
| Tổ chức thư mục gốc tách riêng `be/`, `fe/`, `docs/` | 1. Tách 3 thư mục `be/`, `fe/`, `docs/` · 2. Để chung ở gốc repo | Đã chọn tách `be/`, `fe/`, `docs/` |

### Đã làm

#### `NM-004`: Xây dựng `services/stock` và test tích hợp `AC-04`, `AC-12`

- Việc: Cấu hình `sqlc`, cài đặt 3 tầng `domain`, `usecase`, `adapter/grpc` cho `ListItems`, `GetItems` và test tích hợp với CSDL riêng bằng `mini_app`.
- File: `be/services/stock/`
- Kiểm: `go test -v -tags integration ./...` → PASS (`TestStockRLS_AC04_CrossTenantIsolation`, `TestRLS_AC12_MissingTenantAndDeleteDenied`).
- Commit: chờ duyệt commit.
- Phần còn lại: Bổ sung consumer và `ReserveForOrder` ở Ngày 3.

#### `NM-003`: Thư viện dùng chung `pkg/tenant`, `pkg/db`, `pkg/money`

- Việc: Cài đặt kiểm danh tính gRPC, giao dịch tự động `set_config('app.tenant_id', ..., true)` và kiểu tiền `Decimal` chống tràn `NUMERIC(18,2)`.
- File: `be/pkg/tenant/`, `be/pkg/db/`, `be/pkg/money/`
- Kiểm: `go test -v ./...` → PASS toàn bộ unit test.
- Commit: `a0058e2`
- Phần còn lại: không có.

#### `NM-002`: Migration, bật RLS, vai trò và dữ liệu mẫu

- Việc: Tạo schema `mini_stock`, `mini_order`, bật `ENABLE` và `FORCE ROW LEVEL SECURITY`, cấp quyền `mini_app`/`mini_relay`, seed Tenant A (3 mặt hàng) và Tenant B (2 mặt hàng).
- File: `be/services/stock/migrations/`, `be/services/order/migrations/`, `be/deploy/init/init-roles.ps1`
- Kiểm: `goose up` thành công, kiểm tra `psql` bằng `mini_app` đúng 11 bảng bật RLS.
- Commit: `acb260a`
- Phần còn lại: không có.

#### `NM-001`: Khởi tạo repo, Compose và hợp đồng Protobuf/Buf

- Việc: Dựng `go.mod`, `compose.yaml` (`postgres:18.6`, `nats:2.15.2`), viết `stock.proto`, `order.proto` và sinh mã `be/gen/go/`.
- File: `be/deploy/compose.yaml`, `be/proto/`, `be/gen/go/`
- Kiểm: `buf lint` 0 lỗi, `go vet ./...` sạch.
- Commit: `4bd1eb5`, `0da152a`
- Phần còn lại: không có.
