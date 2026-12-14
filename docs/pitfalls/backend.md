# Sổ lỗi hay gặp — Backend & Môi trường cục bộ

| Triệu chứng | Nguyên nhân | Cách sửa | Tham khảo |
|---|---|---|---|
| `bind: An attempt was made to access a socket in a way forbidden by its access permissions` ở cổng `5432` hoặc `50051` | Cổng `5432` bị dịch vụ sẵn trên máy chiếm, hoặc dải `50000–50059` nằm trong `excludedportrange` của Windows | Đặt `POSTGRES_PORT=5433`, `STOCK_GRPC_ADDR=127.0.0.1:19051`, `ORDER_GRPC_ADDR=127.0.0.1:19052` trong `be/.env` | [huong-dan-thu-neo-mini.md](../testing/huong-dan-thu-neo-mini.md) |
| Chạy `goose up` cho 2 service vào cùng DB bị đè version | Cả `stock` và `order` dùng chung bảng `goose_db_version` mặc định | Truyền cờ `-table goose_db_version_stock` và `-table goose_db_version_order` khi chạy `goose` | [huong-dan-thu-neo-mini.md](../testing/huong-dan-thu-neo-mini.md) |
| `sqlc` sinh `pgtype.Numeric` thay vì `decimal.Decimal` | `sqlc.yaml` ghi `db_type: "numeric"` không khớp tên đầy đủ của Postgres | Đổi sang `db_type: "pg_catalog.numeric"` trong `sqlc.yaml` | `be/services/stock/sqlc.yaml` |
