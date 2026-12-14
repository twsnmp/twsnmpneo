import { test, expect } from "../fixtures/test.js";
import { loginViaUI } from "../fixtures/auth.js";

test.describe("Polling Bulk Edit", () => {
  test("selects multiple pollings and bulk-updates level, log mode, and parameters", async ({
    page,
    seededData,
    request,
    baseURL,
  }) => {
    const appNodeId = seededData.nodes.appSrv.id || seededData.nodes.appSrv.ID;

    const createPolling = async (name: string) => {
      const res = await request.post(`${baseURL}/api/pollings`, {
        headers: { Authorization: `Bearer ${seededData.token}` },
        data: {
          NodeID: appNodeId,
          Name: name,
          Type: "ping",
          Params: "",
          Level: "high",
          PollInt: 60,
          Timeout: 1,
          Retry: 1,
          LogMode: 1,
          State: "normal",
        },
      });
      expect(res.ok()).toBeTruthy();
      return res.json();
    };

    const p1 = await createPolling("E2E Bulk Poll A");
    const p2 = await createPolling("E2E Bulk Poll B");
    const id1 = p1.id || p1.ID;
    const id2 = p2.id || p2.ID;

    await loginViaUI(page);
    await page.getByTestId("nav-list").click();
    await page.getByTestId("list-cat-pollings").click();

    const row1 = page.locator("tr", { hasText: "E2E Bulk Poll A" }).first();
    const row2 = page.locator("tr", { hasText: "E2E Bulk Poll B" }).first();
    await expect(row1).toBeVisible();
    await expect(row2).toBeVisible();

    await row1.getByTestId("checkbox-polling-row").check();
    await row2.getByTestId("checkbox-polling-row").check();

    const bulkBtn = page.getByTestId("btn-polling-bulk-edit");
    await expect(bulkBtn).toBeVisible();
    await expect(bulkBtn).toContainText("2");
    await bulkBtn.click();

    await expect(page.getByTestId("btn-bulk-edit-submit")).toBeDisabled();

    // Update level -> off, logMode -> 0, params -> "-c 2", pollInt -> 45, timeout -> 5, retry -> 3
    await page.getByTestId("bulk-check-level").check();
    await page.getByTestId("bulk-input-level").selectOption("off");

    await page.getByTestId("bulk-check-logmode").check();
    await page.getByTestId("bulk-input-logmode").selectOption("0");

    await page.getByTestId("bulk-check-params").check();
    await page.getByTestId("bulk-input-params").fill("-c 2");

    await page.getByTestId("bulk-check-pollint").check();
    await page.getByTestId("bulk-input-pollint").fill("45");

    await page.getByTestId("bulk-check-timeout").check();
    await page.getByTestId("bulk-input-timeout").fill("5");

    await page.getByTestId("bulk-check-retry").check();
    await page.getByTestId("bulk-input-retry").fill("3");

    await expect(page.getByTestId("btn-bulk-edit-submit")).toBeEnabled();
    await page.getByTestId("btn-bulk-edit-submit").click();

    await expect(page.getByTestId("btn-bulk-edit-submit")).toBeHidden();
    await expect(page.getByTestId("btn-polling-bulk-edit")).toBeHidden();

    // Verify level badge in the list table updated to OFF
    await expect(row1).toContainText("OFF");
    await expect(row2).toContainText("OFF");

    // Verify persisted state via API
    const listRes = await request.get(`${baseURL}/api/pollings`, {
      headers: { Authorization: `Bearer ${seededData.token}` },
    });
    expect(listRes.ok()).toBeTruthy();
    const listJson = await listRes.json();
    for (const targetId of [id1, id2]) {
      const updated = listJson.find((item: any) => (item.id || item.ID) === targetId);
      expect(updated).toBeTruthy();
      expect(updated.Level ?? updated.level).toBe("off");
      expect(updated.LogMode ?? updated.log_mode).toBe(0);
      expect(updated.Params ?? updated.params).toBe("-c 2");
      expect(updated.PollInt ?? updated.poll_int).toBe(45);
      expect(updated.Timeout ?? updated.timeout).toBe(5);
      expect(updated.Retry ?? updated.retry).toBe(3);
    }
  });

  test("hides selection checkboxes for readonly user", async ({ page, seededData }) => {
    await loginViaUI(page, {
      user: seededData.viewerCredentials.user,
      password: seededData.viewerCredentials.password,
    });
    await page.getByTestId("nav-list").click();
    await page.getByTestId("list-cat-pollings").click();

    await expect(page.getByTestId("checkbox-polling-select-all")).toHaveCount(0);
    await expect(page.getByTestId("checkbox-polling-row")).toHaveCount(0);
  });
});
