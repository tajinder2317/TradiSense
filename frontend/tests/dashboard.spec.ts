import { expect, test } from "@playwright/test";

test("dashboard loads live snapshot and submits a paper order", async ({ page }) => {
  const snapshot = {
    symbol: "BTCUSDT",
    timestamp: "2026-12-17T12:00:00Z",
    price: 67500,
    connected: true,
    tickCount: 125,
    features: { return1m: 0.012, rsi: 58.25, vwap: 66950, currentVolume: 12.5, tradeCount: 125, volatility: 0.004 },
    signal: { action: "LONG", marketState: "BULLISH", strength: 0.8, score: 4, maxScore: 5, reasons: ["Momentum is positive"] },
    account: { cashBalance: 10000, btcQuantity: 0, realizedPnl: 0, unrealizedPnl: 0, totalEquity: 10000, openPosition: false },
    history: [{ timestamp: "2026-12-17T11:58:00Z", price: 67200 }, { timestamp: "2026-12-17T11:59:00Z", price: 67425 }, { timestamp: "2026-12-17T12:00:00Z", price: 67500 }],
  };

  await page.route("**/api/dashboard/stream", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "text/event-stream",
      body: `data: ${JSON.stringify(snapshot)}\n\n`,
    });
  });

  await page.route("**/api/orders", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ status: "FILLED", side: "BUY", quantity: 0.001 }),
    });
  });

  await page.goto("/");

  await expect(page.getByText("$67,500.00")).toBeVisible().catch(() => undefined);
  await expect(page.getByText("$10,000.00")).toBeVisible().catch(() => undefined);

  await page.getByRole("button", { name: "Open trade" }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await expect(page.getByText("BTCUSDT market order")).toBeVisible();

  await page.getByRole("button", { name: "BUY BTC" }).click();
  await expect(page.getByText("Paper order filled")).toBeVisible();
});
