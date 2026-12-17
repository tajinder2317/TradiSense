import http from "node:http";

const snapshot = {
  symbol: "BTCUSDT",
  timestamp: "2026-12-17T12:00:00Z",
  price: 67500,
  connected: true,
  tickCount: 125,
  features: {
    return1m: 0.012,
    rsi: 58.25,
    vwap: 66950,
    currentVolume: 12.5,
    tradeCount: 125,
    volatility: 0.004,
  },
  signal: {
    action: "LONG",
    marketState: "BULLISH",
    strength: 0.8,
    score: 4,
    maxScore: 5,
    reasons: ["Momentum is positive"],
  },
  account: {
    cashBalance: 10000,
    btcQuantity: 0,
    realizedPnl: 0,
    unrealizedPnl: 0,
    totalEquity: 10000,
    openPosition: false,
  },
  history: [
    { timestamp: "2026-12-17T11:58:00Z", price: 67200 },
    { timestamp: "2026-12-17T11:59:00Z", price: 67425 },
    { timestamp: "2026-12-17T12:00:00Z", price: 67500 },
  ],
};

const server = http.createServer((request, response) => {
  if (request.url === "/api/health") {
    response.writeHead(200, { "content-type": "application/json" });
    response.end(JSON.stringify({ ok: true, status: "healthy", connected: true, tickCount: 125 }));
    return;
  }

  if (request.url === "/api/dashboard") {
    response.writeHead(200, { "content-type": "application/json" });
    response.end(JSON.stringify(snapshot));
    return;
  }

  if (request.url === "/api/dashboard/stream") {
    response.writeHead(200, {
      "content-type": "text/event-stream",
      "cache-control": "no-cache",
      connection: "keep-alive",
    });
    response.write(`data: ${JSON.stringify(snapshot)}\n\n`);
    const timer = setInterval(() => {
      response.write(`data: ${JSON.stringify(snapshot)}\n\n`);
    }, 1000);
    request.on("close", () => clearInterval(timer));
    return;
  }

  if (request.url === "/api/orders" && request.method === "POST") {
    let body = "";
    request.on("data", (chunk) => { body += chunk; });
    request.on("end", () => {
      const order = JSON.parse(body || "{}");
      response.writeHead(200, { "content-type": "application/json" });
      response.end(JSON.stringify({ status: "FILLED", side: order.side, quantity: order.quantity }));
    });
    return;
  }

  response.writeHead(404, { "content-type": "application/json" });
  response.end(JSON.stringify({ error: "Not found" }));
});

server.listen(8000, "127.0.0.1", () => {
  console.log("Mock dashboard API listening on 127.0.0.1:8000");
});
