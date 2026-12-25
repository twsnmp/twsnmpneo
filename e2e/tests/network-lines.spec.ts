import { test, expect } from "../fixtures/test.js";
import { loginViaUI, waitForStableRender } from "../fixtures/auth.js";

test.describe("Network Lines Dialog", () => {
  test("widens modal, renders compact icon-only row actions, and supports search & column sorting", async ({
    page,
    seededData,
    request,
    baseURL,
    errorMonitor,
  }) => {
    const netId = seededData.network.id || seededData.network.ID;
    const netNodeId = `NET:${netId}`;
    const coreId = seededData.nodes.coreGw.id || seededData.nodes.coreGw.ID;
    const appId = seededData.nodes.appSrv.id || seededData.nodes.appSrv.ID;
    const dbId = seededData.nodes.dbSrv.id || seededData.nodes.dbSrv.ID;
    const fwId = seededData.nodes.edgeFw.id || seededData.nodes.edgeFw.ID;
    const corePingId = seededData.pollings.corePing.id || seededData.pollings.corePing.ID;
    const appHttpId = seededData.pollings.appHttp.id || seededData.pollings.appHttp.ID;

    // Replace existing lines to Core L2 Switch or add out-of-order port connections for deterministic sort/search checks
    const existingLinesRes = await request.get(`${baseURL}/api/lines`, {
      headers: { Authorization: `Bearer ${seededData.token}` },
    });
    expect(existingLinesRes.ok()).toBeTruthy();
    const existingLines = (await existingLinesRes.json()) as any[];
    for (const l of existingLines) {
      if (l.NodeID1 === netNodeId || l.NodeID2 === netNodeId || l.node_id1 === netNodeId || l.node_id2 === netNodeId) {
        const lid = l.id || l.ID;
        if (lid) {
          await request.delete(`${baseURL}/api/lines/${lid}`, {
            headers: { Authorization: `Bearer ${seededData.token}` },
          });
        }
      }
    }

    // Create 4 lines in non-sorted port order (p4, p2, p3, p1) with distinct states and pollings
    const linesToSeed = [
      {
        NodeID1: netNodeId,
        PollingID1: "p4",
        NodeID2: dbId,
        PollingID2: "",
        State: "warn",
        Width: 2,
        Info: "DB Port",
      },
      {
        NodeID1: appId,
        PollingID1: appHttpId,
        NodeID2: netNodeId,
        PollingID2: "p2",
        State: "normal",
        Width: 2,
        Info: "App Port",
      },
      {
        NodeID1: netNodeId,
        PollingID1: "p3",
        NodeID2: fwId,
        PollingID2: "",
        State: "high",
        Width: 2,
        Info: "FW Port",
      },
      {
        NodeID1: netNodeId,
        PollingID1: "p1",
        NodeID2: coreId,
        PollingID2: corePingId,
        State: "normal",
        Width: 2,
        Info: "Core Port",
      },
    ];

    for (const payload of linesToSeed) {
      const res = await request.post(`${baseURL}/api/lines`, {
        headers: { Authorization: `Bearer ${seededData.token}` },
        data: payload,
      });
      expect(res.ok()).toBeTruthy();
    }

    await loginViaUI(page);
    await waitForStableRender(page, 400);

    // Wait for p5 canvas & network object rendering
    const canvas = page.locator("#p5-map-canvas canvas");
    await expect(canvas).toBeVisible();
    await waitForStableRender(page, 400);

    // Right-click on Core L2 Switch (seeded at X: 290, Y: 340, W: 220, H: 60)
    await canvas.click({
      button: "right",
      position: { x: 380, y: 370 },
    });

    await expect(page.getByTestId("map-context-menu")).toBeVisible();
    await page.getByTestId("map-ctx-edit-lines").click();

    const dialog = page.getByTestId("network-lines-dialog");
    await expect(dialog).toBeVisible();

    // 1. Verify widened modal panel (max-w-6xl -> 1152px on 1440px viewport) and zero table horizontal overflow
    const panelBox = await dialog.locator("> div").first().boundingBox();
    expect(panelBox).not.toBeNull();
    expect(panelBox!.width).toBeGreaterThanOrEqual(1000);

    const overflowCheck = await dialog.locator('[role="region"]').evaluate((el) => ({
      scrollWidth: el.scrollWidth,
      clientWidth: el.clientWidth,
    }));
    expect(overflowCheck.scrollWidth).toBeLessThanOrEqual(overflowCheck.clientWidth);

    // 2. Verify icon-only compact action buttons (no visible text, accessible labels, compact size >= 24px and <= 36px)
    const table = page.getByTestId("network-lines-table");
    const rows = table.locator("tbody tr");
    await expect(rows).toHaveCount(4);

    const firstRowButtons = rows.first().locator("td").last().locator("button");
    await expect(firstRowButtons).toHaveCount(2);
    for (let i = 0; i < 2; i++) {
      const btn = firstRowButtons.nth(i);
      const text = (await btn.innerText()).trim();
      expect(text).toBe("");
      const ariaLabel = await btn.getAttribute("aria-label");
      expect(ariaLabel).toBeTruthy();
      const box = await btn.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.width).toBeGreaterThanOrEqual(24);
      expect(box!.width).toBeLessThanOrEqual(36);
      expect(box!.height).toBeGreaterThanOrEqual(24);
      expect(box!.height).toBeLessThanOrEqual(36);
    }

    // 3. Verify default ascending sort on Local Port column (Gi0/1, Gi0/2, Gi0/3, Gi0/4)
    const headers = table.locator("thead th");
    await expect(headers.nth(0)).toHaveAttribute("aria-sort", "ascending");
    await expect(headers.nth(1)).not.toHaveAttribute("aria-sort");
    await expect(headers.nth(2)).not.toHaveAttribute("aria-sort");
    await expect(headers.nth(3)).not.toHaveAttribute("aria-sort");
    await expect(headers.nth(4).locator("button")).toHaveCount(0);

    const getPortOrder = async () =>
      await rows.evaluateAll((trs) =>
        trs.map((tr) => tr.querySelector("td")?.textContent?.trim() || "")
      );

    expect(await getPortOrder()).toEqual(["Gi0/1", "Gi0/2", "Gi0/3", "Gi0/4"]);

    // Toggle Local Port to descending
    await headers.nth(0).locator("button").click();
    await expect(headers.nth(0)).toHaveAttribute("aria-sort", "descending");
    expect(await getPortOrder()).toEqual(["Gi0/4", "Gi0/3", "Gi0/2", "Gi0/1"]);

    // Sort by Remote Device ascending (App Server 01 < Core Gateway < Database 01 < Edge Firewall)
    await headers.nth(1).locator("button").click();
    await expect(headers.nth(1)).toHaveAttribute("aria-sort", "ascending");
    await expect(headers.nth(0)).not.toHaveAttribute("aria-sort");
    expect(await getPortOrder()).toEqual(["Gi0/2", "Gi0/1", "Gi0/4", "Gi0/3"]);

    // Sort by State ascending (high -> warn -> normal)
    await headers.nth(3).locator("button").click();
    await expect(headers.nth(3)).toHaveAttribute("aria-sort", "ascending");
    expect(await getPortOrder()).toEqual(["Gi0/3", "Gi0/4", "Gi0/1", "Gi0/2"]);

    // 4. Verify search filtering across columns and clear action
    const searchInput = page.getByTestId("network-lines-search");
    await searchInput.fill("App Health Check");
    await expect(rows).toHaveCount(1);
    expect(await getPortOrder()).toEqual(["Gi0/2"]);
    await expect(dialog.getByText("1 / 4")).toBeVisible();

    await searchInput.fill("WARN");
    await expect(rows).toHaveCount(1);
    expect(await getPortOrder()).toEqual(["Gi0/4"]);

    await searchInput.fill("no-such-port-999");
    await expect(rows).toHaveCount(1);
    await expect(dialog.getByText(/一致するラインはありません|No matching lines/)).toBeVisible();

    await page.getByTestId("network-lines-clear-search").click();
    await expect(searchInput).toHaveValue("");
    await expect(rows).toHaveCount(4);

    // 5. Verify Edit button opens LineDialog
    await rows.first().locator("td").last().locator("button").nth(0).click();
    await expect(dialog).toBeHidden();
    const lineDialogHeading = page.getByRole("heading", { name: /ライン（結線）の編集|Edit Line/ });
    await expect(lineDialogHeading).toBeVisible();
    await lineDialogHeading.locator("..").locator("..").locator("..").getByRole("button", { name: /閉じる|Close/ }).first().click();
    await expect(lineDialogHeading).toBeHidden();

    // 6. Re-open and verify Disconnect button triggers ConfirmModal above dialog and removes the row
    await canvas.click({
      button: "right",
      position: { x: 380, y: 370 },
    });
    await page.getByTestId("map-ctx-edit-lines").click();
    await expect(dialog).toBeVisible();
    await expect(rows).toHaveCount(4);

    await rows.first().locator("td").last().locator("button").nth(1).click();
    await expect(page.getByTestId("confirm-ok")).toBeVisible();
    await page.getByTestId("confirm-ok").click();
    await expect(rows).toHaveCount(3);

    errorMonitor.assertNoErrors();
  });

  test("Shift+click always opens create LineDialog with clicked network port preselected and in-use indicator", async ({
    page,
    seededData,
    request,
    baseURL,
    errorMonitor,
  }) => {
    const netId = seededData.network.id || seededData.network.ID;
    const netNodeId = `NET:${netId}`;
    const coreId = seededData.nodes.coreGw.id || seededData.nodes.coreGw.ID;

    // Ensure Core Gateway is already connected to Core L2 Switch port p1
    const existingLinesRes = await request.get(`${baseURL}/api/lines`, {
      headers: { Authorization: `Bearer ${seededData.token}` },
    });
    expect(existingLinesRes.ok()).toBeTruthy();
    const existingLines = (await existingLinesRes.json()) as any[];
    for (const l of existingLines) {
      const n1 = l.NodeID1 || l.node_id1;
      const n2 = l.NodeID2 || l.node_id2;
      if (n1 === netNodeId || n2 === netNodeId) {
        const lid = l.id || l.ID;
        if (lid) {
          await request.delete(`${baseURL}/api/lines/${lid}`, {
            headers: { Authorization: `Bearer ${seededData.token}` },
          });
        }
      }
    }

    const seedLineRes = await request.post(`${baseURL}/api/lines`, {
      headers: { Authorization: `Bearer ${seededData.token}` },
      data: {
        NodeID1: coreId,
        NodeID2: netNodeId,
        PollingID2: "p1",
        State: "normal",
        Width: 2,
        Info: "Gi0/1 Primary",
      },
    });
    expect(seedLineRes.ok()).toBeTruthy();

    await loginViaUI(page);
    await waitForStableRender(page, 400);

    const canvas = page.locator("#p5-map-canvas canvas");
    await expect(canvas).toBeVisible();
    await waitForStableRender(page, 400);

    // 1. Shift+click Core Gateway (340, 160) -> Shift+click Core L2 Switch port p2 (365, 387)
    await canvas.click({ position: { x: 340, y: 160 } });
    await canvas.click({ position: { x: 365, y: 387 }, modifiers: ["Shift"] });

    // Dialog should open in CREATE mode (not Edit mode) with port p2 preselected
    const createHeading = page.getByRole("heading", { name: /ライン（結線）の接続|Connect Line/ });
    await expect(createHeading).toBeVisible();

    const port2Select = page.locator("#endpoint-2-polling");
    await expect(port2Select).toHaveValue("p2");

    // Port p1 should show in-use marker referencing Core Gateway
    const p1OptionText = await port2Select.locator('option[value="p1"]').textContent();
    expect(p1OptionText).toMatch(/使用中|In use/);
    expect(p1OptionText).toContain("Core Gateway");

    // Submit to add the second line between Core Gateway and Core L2 Switch
    await page.getByRole("button", { name: /^(接続|Connect)$/ }).click();
    await expect(createHeading).toBeHidden();

    // Verify 2 lines now exist between Core Gateway and Core L2 Switch (p1 and p2)
    const afterRes = await request.get(`${baseURL}/api/lines`, {
      headers: { Authorization: `Bearer ${seededData.token}` },
    });
    expect(afterRes.ok()).toBeTruthy();
    const afterLines = (await afterRes.json()) as any[];
    const coreNetLines = afterLines.filter((l) => {
      const n1 = l.NodeID1 || l.node_id1;
      const n2 = l.NodeID2 || l.node_id2;
      return (n1 === coreId && n2 === netNodeId) || (n1 === netNodeId && n2 === coreId);
    });
    expect(coreNetLines).toHaveLength(2);
    const ports = coreNetLines
      .map((l) => {
        const n1 = l.NodeID1 || l.node_id1;
        return n1 === netNodeId ? (l.PollingID1 || l.polling_id1) : (l.PollingID2 || l.polling_id2);
      })
      .sort();
    expect(ports).toEqual(["p1", "p2"]);

    // 2. Shift+click two already-connected nodes (Core Gateway -> App Server 01) opens CREATE mode
    await waitForStableRender(page, 200);
    await canvas.click({ position: { x: 340, y: 160 } });
    await canvas.click({ position: { x: 580, y: 160 }, modifiers: ["Shift"] });
    await expect(createHeading).toBeVisible();
    await page.getByRole("button", { name: /^(キャンセル|Cancel)$/ }).click();
    await expect(createHeading).toBeHidden();

    // Verify Shift+clicking network port p1 first, then Core Gateway also opens CREATE mode with p1 preselected and warning
    await canvas.click({ position: { x: 320, y: 387 }, modifiers: ["Shift"] });
    await canvas.click({ position: { x: 340, y: 160 }, modifiers: ["Shift"] });
    await expect(createHeading).toBeVisible();
    const endpoint1Select = page.locator("#endpoint-1-name");
    const endpoint2Select = page.locator("#endpoint-2-name");
    const val1 = await endpoint1Select.inputValue();
    const netPortSelect = val1 === netNodeId ? page.locator("#endpoint-1-polling") : page.locator("#endpoint-2-polling");
    expect(await endpoint2Select.inputValue()).toBeTruthy();
    await expect(netPortSelect).toHaveValue("p1");
    await expect(page.getByText(/既に Core Gateway に接続されています|already connected to Core Gateway/)).toBeVisible();
    await page.getByRole("button", { name: /^(キャンセル|Cancel)$/ }).click();
    await expect(createHeading).toBeHidden();

    errorMonitor.assertNoErrors();
  });
});
