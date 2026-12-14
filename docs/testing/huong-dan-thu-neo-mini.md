# Hướng dẫn thử: NEO Mini

Người chưa từng thấy project làm theo từ đầu tới cuối là chạy được. Thiết kế và tiến độ: [neo-mini.md](../mini-projects/neo-mini.md).

## 1. Cần có trước

| Thứ | Phiên bản | Kiểm bằng lệnh |
|---|---|---|
| Go | `1.27.3` | `go version` |
| Docker & Compose | Docker Desktop đang chạy | `docker compose version` |
| Buf | `v1.54.0` | `buf --version` |
| sqlc | `v1.30.0` | `sqlc version` |
| goose | `v3.30.1` | `goose -version` |
| Node.js & pnpm | Node `24.x`, pnpm `11.17.0` | `node -v; pnpm -v` |

Biến môi trường (chỉ ghi tên, không commit tệp `.env`): sao chép `be/.env.example` thành `be/.env` và điền `POSTGRES_PASSWORD`, `MINI_APP_PASSWORD`, `MINI_RELAY_PASSWORD`.

## 2. Cài và chạy

```powershell
cd be
docker compose --env-file .env -f deploy/compose.yaml up -d --wait
.\deploy\init\init-roles.ps1

Get-Content .env | ForEach-Object {
  if ($_ -match "^([^#=]+)=(.*)$") { [Environment]::SetEnvironmentVariable($matches[1].Trim(), $matches[2].Trim(), "Process") }
}
$dsn = "postgres://$($env:POSTGRES_USER):$($env:POSTGRES_PASSWORD)@$($env:POSTGRES_HOST):$($env:POSTGRES_PORT)/$($env:POSTGRES_DB)?sslmode=disable"
goose -dir services/stock/migrations -table goose_db_version_stock postgres $dsn up
goose -dir services/order/migrations -table goose_db_version_order postgres $dsn up

go run ./services/stock/cmd/server
```

Kết quả đúng: container `neo-mini-postgres` và `neo-mini-nats` ở trạng thái `healthy`; service `stock` in log `stock gRPC server listening`.

## 3. Test tự động

```powershell
cd be
gofmt -l .
go vet ./...
go test -v ./...
go test -v -tags integration ./...
```

Kết quả đúng: `gofmt -l .` không in tệp nào, `go vet` sạch và mọi test `PASS` (không có `FAIL`).

## 4. Lỗi hay gặp

| Triệu chứng | Nguyên nhân | Cách sửa |
|---|---|---|
| Lỗi bind cổng `5432` khi `compose up` | PostgreSQL khác đang chạy trên máy | Đổi `POSTGRES_PORT=5433` trong `be/.env` |
| Lỗi bind cổng `50051` trên Windows | Dải `50000–50059` bị Windows khóa (`excludedportrange`) | Dùng `19051` và `19052` trong `be/.env` |
| Lỗi `unrecognized configuration parameter "app.tenant_id"` | Truy vấn bằng `mini_app` ngoài `db.InTx` | Mở giao dịch qua `db.InTx(ctx, pool, fn)` có gắn `tenant.Identity` |
