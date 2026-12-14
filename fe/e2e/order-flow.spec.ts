import { expect, test, type Page } from "@playwright/test";

async function selectUser(page: Page, roleOrTenant: string) {
  await page.goto("/");
  await page.getByRole("button", { name: new RegExp(roleOrTenant) }).click();
  await page.waitForURL("**/orders");
}

async function createBanOrder(page: Page, quantity: number): Promise<string> {
  await page.getByRole("link", { name: "+ Tạo đơn mới" }).click();
  await page.waitForURL("**/orders/new");

  const row = page.locator("tr", { hasText: "BAN-01" });
  await row.locator('input[type="number"]').fill(String(quantity));
  await page.getByRole("button", { name: "Tạo đơn" }).click();

  await expect(page.getByText(/Đã tạo đơn DH-/)).toBeVisible();
  if (quantity === 1) {
    await expect(page.getByText("1.250.000 ₫")).toBeVisible();
  }
  await page.getByRole("link", { name: "Xem chi tiết đơn" }).click();
  await page.waitForURL(/\/orders\/(?!new$)[0-9a-f-]+$/i);
  return page.url();
}

test.describe("NEO Mini E2E", () => {
  test("AC-01, AC-02, AC-05, EX-01: an tao don -> chi duyet RESERVED -> huy don RELEASED", async ({
    page,
  }) => {
    await selectUser(page, "Nhân viên bán");
    const orderUrl = await createBanOrder(page, 1);

    await expect(page.getByRole("button", { name: "Duyệt đơn" })).toHaveCount(0);

    await selectUser(page, "Người duyệt & Thủ kho");
    await page.goto(orderUrl);
    await page.getByRole("button", { name: "Duyệt đơn" }).click();

    await expect(async () => {
      await page.reload();
      await expect(page.getByText("Đã giữ hàng")).toBeVisible();
    }).toPass({ timeout: 15_000, intervals: [300, 500, 800] });

    await page.getByRole("button", { name: "Hủy đơn" }).click();
    await expect(page.getByText("Đã hủy")).toBeVisible();
  });

  test("AC-04: dung (Cong ty B) xem don cua an (Cong ty A) bi NOT_FOUND", async ({
    page,
  }) => {
    await selectUser(page, "Nhân viên bán");
    const orderUrl = await createBanOrder(page, 1);

    await selectUser(page, "Công ty B");
    await page.goto(orderUrl);

    const alert = page.getByRole("alert").filter({ hasText: "Không thể thực hiện" });
    await expect(alert).toBeVisible();
    await expect(alert).toContainText("NOT_FOUND");
  });

  test("AC-03, AC-11: binh khong duoc tu duyet; chi tu choi ngan bi chan, du ky tu thanh cong", async ({
    page,
  }) => {
    await selectUser(page, "Quản lý bán");
    const orderUrl = await createBanOrder(page, 1);

    await expect(page.getByRole("button", { name: "Duyệt đơn" })).toHaveCount(0);

    await selectUser(page, "Người duyệt & Thủ kho");
    await page.goto(orderUrl);

    await page.getByRole("button", { name: "Từ chối" }).click();
    const reasonInput = page.getByPlaceholder("Nhập lý do từ chối đơn hàng...");
    await reasonInput.fill("Hết hàng");
    await page.getByRole("button", { name: "Xác nhận từ chối" }).click();

    const alert = page.getByRole("alert").filter({ hasText: "Không thể thực hiện" });
    await expect(alert).toBeVisible();
    await expect(alert).toContainText("INVALID_ARGUMENT");

    await reasonInput.fill("Không đủ chứng từ xuất kho theo quy định");
    await page.getByRole("button", { name: "Xác nhận từ chối" }).click();
    await expect(page.getByText("Bị từ chối")).toBeVisible();
  });
});
