const chromeBase = process.env.CDP_BASE || "http://127.0.0.1:9223";
const appUrl = process.env.APP_URL || "http://127.0.0.1:5174/";
const mode = process.argv[2] || "real-api";

const pages = [
  "股票自选",
  "市场行情",
  "K线分析",
  "AI决策",
  "策略实验室",
  "研究中心",
  "任务中心",
  "设置",
  "关于"
];

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

async function createPageTarget() {
  const endpoint = `${chromeBase}/json/new?${encodeURIComponent(appUrl)}`;
  let response = await fetch(endpoint, { method: "PUT" });
  if (!response.ok) {
    response = await fetch(`${chromeBase}/json/list`);
    const targets = await response.json();
    const target = targets.find((item) => item.type === "page");
    if (target?.webSocketDebuggerUrl) return target.webSocketDebuggerUrl;
    throw new Error(`Unable to create Chrome target: ${response.status}`);
  }
  const target = await response.json();
  return target.webSocketDebuggerUrl;
}

async function connect(wsUrl) {
  const ws = new WebSocket(wsUrl);
  const pending = new Map();
  const events = {
    consoleErrors: [],
    consoleWarnings: [],
    pageErrors: [],
    networkFailures: [],
    backendRequests: [],
    backendResponses: []
  };

  await new Promise((resolve, reject) => {
    ws.addEventListener("open", resolve, { once: true });
    ws.addEventListener("error", reject, { once: true });
  });

  ws.addEventListener("message", (event) => {
    const message = JSON.parse(event.data);
    if (message.id && pending.has(message.id)) {
      const { resolve, reject } = pending.get(message.id);
      pending.delete(message.id);
      if (message.error) reject(new Error(message.error.message));
      else resolve(message.result || {});
      return;
    }
    if (message.method === "Runtime.consoleAPICalled") {
      const text = (message.params.args || []).map((arg) => arg.value || arg.description || "").join(" ");
      if (message.params.type === "error") events.consoleErrors.push(text);
      if (message.params.type === "warning" || message.params.type === "warn") events.consoleWarnings.push(text);
    }
    if (message.method === "Runtime.exceptionThrown") {
      events.pageErrors.push(message.params.exceptionDetails?.text || "Runtime exception");
    }
    if (message.method === "Log.entryAdded") {
      const entry = message.params.entry;
      if (entry.level === "error") events.consoleErrors.push(entry.text);
      if (entry.level === "warning") events.consoleWarnings.push(entry.text);
    }
    if (message.method === "Network.requestWillBeSent") {
      const url = message.params.request?.url || "";
      if (url.includes("127.0.0.1:8765")) events.backendRequests.push(url);
    }
    if (message.method === "Network.responseReceived") {
      const response = message.params.response;
      if (response?.url?.includes("127.0.0.1:8765")) {
        events.backendResponses.push({ url: response.url, status: response.status });
      }
    }
    if (message.method === "Network.loadingFailed") {
      const failure = message.params;
      if (failure.errorText && failure.errorText !== "net::ERR_ABORTED") {
        events.networkFailures.push(failure.errorText);
      }
    }
  });

  let id = 0;
  function send(method, params = {}) {
    id += 1;
    ws.send(JSON.stringify({ id, method, params }));
    return new Promise((resolve, reject) => {
      pending.set(id, { resolve, reject });
      setTimeout(() => {
        if (pending.has(id)) {
          pending.delete(id);
          reject(new Error(`CDP timeout: ${method}`));
        }
      }, 10000);
    });
  }

  async function evaluate(expression) {
    const result = await send("Runtime.evaluate", {
      expression,
      awaitPromise: true,
      returnByValue: true
    });
    if (result.exceptionDetails) {
      throw new Error(result.exceptionDetails.text || "Runtime.evaluate failed");
    }
    return result.result?.value;
  }

  return { send, evaluate, events, close: () => ws.close() };
}

async function waitForApp(client) {
  for (let attempt = 0; attempt < 60; attempt += 1) {
    const ready = await client.evaluate(`(() => {
      const navCount = document.querySelectorAll(".nav-item").length;
      const title = document.querySelector(".page-head h1")?.textContent?.trim();
      const hasStatePanel = Boolean(document.querySelector(".state-panel"));
      return { navCount, title, hasStatePanel, bodyLength: document.body.innerText.length };
    })()`);
    if (ready.navCount === 9 && ready.title && !ready.hasStatePanel && ready.bodyLength > 200) return ready;
    await sleep(500);
  }
  throw new Error("App did not become ready");
}

async function inspectPage(client, label) {
  const result = await client.evaluate(`(async () => {
    const nav = [...document.querySelectorAll(".nav-item")].find((item) => item.innerText.includes(${JSON.stringify(label)}));
    if (!nav) return { label: ${JSON.stringify(label)}, ok: false, error: "nav item not found" };
    nav.click();
    await new Promise((resolve) => setTimeout(resolve, 800));
    const title = document.querySelector(".page-head h1")?.textContent?.trim() || "";
    const body = document.body.innerText;
    const statePanel = document.querySelector(".state-panel")?.innerText?.trim() || "";
    const tableRows = document.querySelectorAll("tbody tr").length;
    const cards = document.querySelectorAll(".n-card").length;
    const alerts = [...document.querySelectorAll(".n-alert")].map((item) => item.innerText.trim()).filter(Boolean);
    return {
      label: ${JSON.stringify(label)},
      ok: title === ${JSON.stringify(label)} && !statePanel,
      title,
      tableRows,
      cards,
      alerts,
      hasFailureText: body.includes("行情接口失败"),
      bodyLength: body.length
    };
  })()`);
  return result;
}

const wsUrl = await createPageTarget();
const client = await connect(wsUrl);

try {
  await client.send("Page.enable");
  await client.send("Runtime.enable");
  await client.send("Network.enable");
  await client.send("Log.enable");
  await client.send("Page.addScriptToEvaluateOnNewDocument", {
    source:
      mode === "mock-fallback"
        ? `localStorage.setItem("stock-api-mode", "mock");`
        : `localStorage.removeItem("stock-api-mode");`
  });
  await client.send("Page.navigate", { url: appUrl });
  await sleep(1000);
  await waitForApp(client);

  const pageResults = [];
  for (const page of pages) {
    pageResults.push(await inspectPage(client, page));
  }

  const modeTag = await client.evaluate(`document.querySelector(".titlebar .n-tag")?.innerText?.trim() || ""`);
  const report = {
    mode,
    appUrl,
    checkedAt: new Date().toISOString(),
    modeTag,
    pages: pageResults,
    consoleErrors: [...new Set(client.events.consoleErrors)],
    consoleWarnings: [...new Set(client.events.consoleWarnings)].slice(0, 20),
    pageErrors: [...new Set(client.events.pageErrors)],
    networkFailures: [...new Set(client.events.networkFailures)],
    backendRequestCount: client.events.backendRequests.length,
    backendStatuses: client.events.backendResponses.reduce((acc, item) => {
      acc[item.status] = (acc[item.status] || 0) + 1;
      return acc;
    }, {})
  };
  console.log(JSON.stringify(report, null, 2));
} finally {
  client.close();
}
