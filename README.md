# NEO Mini — Đặt hàng và Giữ kho

Hệ thống quản lý đặt hàng và giữ tồn kho đa tenant theo kiến trúc microservice Go (`order`, `stock`, `bff`), PostgreSQL (Row Level Security), NATS JetStream (outbox/inbox) và giao diện Next.js App Router.

## 1. Cấu trúc thư mục

```text
MiniProject/
├── be/
│   ├── go.mod                  # 1 go.mod duy nhất ở gốc BE (go 1.27.0 / toolchain go1.27.3)
│   ├── buf.yaml, buf.gen.yaml  # Cấu hình Buf
│   ├── proto/                  # Hợp đồng gRPC (order.proto, stock.proto)
│   ├── gen/go/                 # Mã Go sinh từ Buf
│   ├── pkg/                    # Thư viện chung: tenant, db, money, outbox, inbox
│   ├── services/
│   │   ├── stock/              # Dịch vụ kho (domain → usecase → adapter, schema mini_stock)
│   │   ├── order/              # Dịch vụ đơn hàng (domain → usecase → adapter, schema mini_order)
│   │   └── bff/                # REST JSON ↔ gRPC, gắn danh tính mẫu (không CSDL, không tính toán)
│   ├── tests/integration/      # Test tích hợp luồng bất đồng bộ qua PostgreSQL & NATS thật
│   ├── deploy/
│   │   ├── compose.yaml        # postgres:18.6 & nats:2.15.2-alpine3.22 (-js)
│   │   └── init/init-roles.ps1 # Khởi tạo vai trò mini_app & mini_relay từ biến môi trường
│   └── scripts/dev.ps1         # Script chạy đồng bộ stock, order, bff, fe bằng 1 lệnh
├── fe/                         # Web Next.js 16.4.6 + React 19.3.1 + Tailwind CSS 4
├── README.md
└── KET-QUA.md
```

## 2. Yêu cầu môi trường & Phiên bản

### Công cụ trên máy
| Công cụ | Phiên bản | Kiểm tra |
|---|---|---|
| Go | `1.27.3` (`go 1.27.0` + `toolchain go1.27.3`) | `go version` |
| Docker Desktop + Compose | Docker `29.1.3` / Compose `v5.0.0` | `docker --version; docker compose version` |
| Buf | `v1.54.0` | `buf --version` |
| sqlc | `v1.30.0` | `sqlc version` |
| goose | `v3.30.1` | `goose -version` |
| Node.js | `24.x` | `node -v` |
| pnpm | `11.17.0` | `pnpm -v` |

### Thư viện & Image hạ tầng
| Hạng mục | Phiên bản |
|---|---|
| `github.com/jackc/pgx/v5` | `v5.13.0` |
| `google.golang.org/grpc` | `v1.85.0` |
| `github.com/nats-io/nats.go` | `v1.55.0` |
| `github.com/google/uuid` | `v1.6.0` (dùng `UUIDv7`) |
| `github.com/shopspring/decimal` | `v1.6.0` |
| PostgreSQL image | `postgres:18.6` |
| NATS image | `nats:2.15.2-alpine3.22` (chạy với `-js`) |
| Next.js / React / Tailwind CSS | `16.4.6` / `19.3.1` / `4.x` |

## 3. Hướng dẫn chạy từ máy trống tới demo (PowerShell)

### Bước 1: Tạo tệp cấu hình môi trường cục bộ
Sao chép mẫu `be/.env.example` thành `be/.env` và điền mật khẩu cục bộ cho `POSTGRES_PASSWORD`, `MINI_APP_PASSWORD`, `MINI_RELAY_PASSWORD`:

```powershell
Copy-Item be\.env.example be\.env
```

> Lưu ý: Nếu máy đã có PostgreSQL chiếm cổng `5432`, đổi `POSTGRES_PORT=5433` trong `be/.env`. Các cổng gRPC mặc định là `19051` (`stock`) và `19052` (`order`) để tránh dải cổng khóa `50000–50059` trên Windows.

### Bước 2: Khởi động PostgreSQL & NATS JetStream, tạo vai trò và chạy migration
Đứng tại thư mục `be/`:

```powershell
cd be
docker compose --env-file .env -f deploy/compose.yaml up -d --wait
.\deploy\init\init-roles.ps1

Get-Content .env | ForEach-Object {
  $line = $_.Trim()
  if ($line -and -not $line.StartsWith("#") -and $line -match "^([^=]+)=(.*)$") {
    [Environment]::SetEnvironmentVariable($matches[1].Trim(), $matches[2].Trim(), "Process")
  }
}
$dsn = "postgres://$($env:POSTGRES_USER):$($env:POSTGRES_PASSWORD)@$($env:POSTGRES_HOST):$($env:POSTGRES_PORT)/$($env:POSTGRES_DB)?sslmode=disable"
goose -dir services/stock/migrations -table goose_db_version_stock postgres $dsn up
goose -dir services/order/migrations -table goose_db_version_order postgres $dsn up
```

### Bước 3: Cài đặt thư viện Frontend
Đứng tại thư mục `fe/`:

```powershell
cd ..\fe
pnpm install
cd ..
```

### Bước 4: Khởi chạy toàn bộ hệ thống để demo
**Cách nhanh (1 lệnh từ gốc `MiniProject`):**
```powershell
.\be\scripts\dev.ps1
```

**Hoặc mở 4 terminal riêng biệt:**
- Terminal 1 (`be/`): nạp `.env` rồi chạy `go run ./services/stock/cmd/server`
- Terminal 2 (`be/`): nạp `.env` rồi chạy `go run ./services/order/cmd/server`
- Terminal 3 (`be/`): nạp `.env` rồi chạy `go run ./services/bff/cmd/server`
- Terminal 4 (`fe/`): chạy `pnpm dev`

Mở trình duyệt tại **`http://127.0.0.1:3000`**.

### Bước 5: Kịch bản demo nhanh trên Web
Người dùng mẫu:
- `an` (Công ty A): `order.create`
- `binh` (Công ty A): `order.create`, `order.approve`
- `chi` (Công ty A): `order.approve`, `stock.adjust`
- `dung` (Công ty B): `order.create`, `order.approve`, `stock.adjust`

Luồng thử nghiệm:
1. Chọn **`an`** → tạo đơn (`BAN-01` SL `2`, `DEN-01` SL `1`) → tổng tiền `2.950.000 ₫`, không có nút Duyệt.
2. Đổi sang **`binh`** → tạo đơn → vào chi tiết đơn vừa lập → không tự duyệt được.
3. Đổi sang **`chi`** → mở đơn của `an` → bấm **Duyệt** → đợi ~1 giây bấm **Làm mới trạng thái** → đơn chuyển **`Đã giữ hàng`** (`RESERVED`).
4. Tạo đơn đặt `DEN-01` SL `1` (còn 0 vì đơn trước đã giữ) → **`chi`** bấm **Duyệt** → bấm **Làm mới trạng thái** → đơn chuyển **`Thiếu hàng`** (`OUT_OF_STOCK`).
5. Trên `/orders` với tài khoản **`chi`**, thử điều chỉnh tồn kho (EX-03): nhập `-9` ở `BAN-01` đang giữ hàng → bị chặn với `ON_HAND_BELOW_RESERVED`.
6. Mở lại đơn `RESERVED` của `an` → **`chi`** bấm **Hủy đơn** (EX-01) → đơn sang **`Đã hủy`** (`CANCELLED`) và kho nhả lại số lượng đã giữ.
7. Đổi sang **`dung`** (Công ty B) → không thấy đơn hay tồn kho của Công ty A.

## 4. Chạy kiểm thử tự động

Đứng tại thư mục `be/`:

```powershell
buf lint
gofmt -l .
go vet ./...
go test -v -count=1 ./...
go test -v -tags integration -count=1 ./...
```

Kiểm tra build và test E2E Playwright tại thư mục `fe/` (khi toàn bộ dịch vụ ở Bước 4 đang chạy):

```powershell
pnpm build
pnpm exec playwright install chromium
pnpm test:e2e
```
