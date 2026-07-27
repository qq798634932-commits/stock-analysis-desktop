import type { MockApi } from "./mockApi";

type ApiMethod = keyof MockApi;
type ApiEnvelope<T> = {
  data?: T;
  error?: {
    code: string;
    message: string;
    detail?: string;
    source?: string;
    retryable: boolean;
  };
};

const backendBase = (
  import.meta.env.VITE_BACKEND_API_BASE
  || (import.meta.env.DEV ? "http://127.0.0.1:8765" : window.location.origin)
).replace(/\/$/, "");
const useBackend = import.meta.env.VITE_USE_BACKEND_API !== "0";
const disableMockFallback = import.meta.env.VITE_DISABLE_MOCK === "1";
const backendTimeoutMs = Number(import.meta.env.VITE_BACKEND_TIMEOUT_MS || 3500);
const analysisTimeoutMs = Number(import.meta.env.VITE_ANALYSIS_TIMEOUT_MS || 15000);
export type ApiRuntimeMode = "wails" | "local" | "mock";
export type ApiDiagnostics = {
  mode: ApiRuntimeMode;
  backendReachable: boolean | null;
  degraded: boolean;
  failures: Array<{ method: string; message: string; occurredAt: string }>;
};
let apiRuntimeMode: ApiRuntimeMode = disableMockFallback ? "local" : "mock";
let backendReachable: boolean | null = null;
let backendHealthPromise: Promise<boolean> | null = null;
let backendLastCheckedAt = 0;
const apiFailures = new Map<string, { method: string; message: string; occurredAt: string }>();
let mockApiPromise: Promise<MockApi> | null = null;

async function loadMockApi(): Promise<MockApi> {
  if (disableMockFallback) throw new Error("发布版不提供模拟数据");
  mockApiPromise ||= import("./mockApi").then((module) => module.mockApi);
  return mockApiPromise;
}

export function getApiRuntimeMode() {
  return apiRuntimeMode;
}

export function getApiDiagnostics(): ApiDiagnostics {
  return {
    mode: apiRuntimeMode,
    backendReachable,
    degraded: apiFailures.size > 0,
    failures: [...apiFailures.values()]
  };
}

export function resetApiDiagnostics() {
  backendReachable = null;
  backendLastCheckedAt = 0;
  backendHealthPromise = null;
  apiFailures.clear();
}

function shouldUseBackend() {
  if (!useBackend) return false;
  try {
    return window.localStorage.getItem("stock-api-mode") !== "mock";
  } catch {
    return true;
  }
}

function url(path: string, params: Record<string, string | number | undefined> = {}) {
  const target = new URL(path, backendBase);
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== "") target.searchParams.set(key, String(value));
  });
  return target.toString();
}

async function checkBackendHealth() {
  if (!shouldUseBackend()) {
    backendReachable = false;
    apiRuntimeMode = disableMockFallback ? "local" : "mock";
    return false;
  }
  const now = Date.now();
  if (backendReachable === true) return true;
  if (backendReachable === false && now - backendLastCheckedAt < 5000) return false;
  if (backendHealthPromise) return backendHealthPromise;
  backendHealthPromise = (async () => {
    const controller = new AbortController();
    const timer = window.setTimeout(() => controller.abort(), 900);
    try {
      const response = await fetch(`${backendBase}/health`, { headers: { Accept: "application/json" }, signal: controller.signal });
      backendReachable = response.ok;
      backendLastCheckedAt = Date.now();
      if (response.ok) apiRuntimeMode = "local";
      return response.ok;
    } catch {
      backendReachable = false;
      backendLastCheckedAt = Date.now();
      apiRuntimeMode = disableMockFallback ? "local" : "mock";
      return false;
    } finally {
      window.clearTimeout(timer);
      backendHealthPromise = null;
    }
  })();
  return backendHealthPromise;
}

async function httpGet<T>(path: string, params?: Record<string, string | number | undefined>, timeoutMs = backendTimeoutMs): Promise<T> {
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), timeoutMs);
  try {
    const response = await fetch(url(path, params), { headers: { Accept: "application/json" }, signal: controller.signal });
    const envelope = (await response.json()) as ApiEnvelope<T>;
    if (!response.ok || envelope.error) {
      throw new Error(envelope.error ? `${envelope.error.message}${envelope.error.detail ? `: ${envelope.error.detail}` : ""}` : `backend http ${response.status}`);
    }
    if (!("data" in envelope)) throw new Error("backend response is missing data");
    return envelope.data as T;
  } finally {
    window.clearTimeout(timer);
  }
}

async function httpPost<T>(path: string, payload: unknown, timeoutMs = backendTimeoutMs): Promise<T> {
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), timeoutMs);
  try {
    const response = await fetch(url(path), {
      method: "POST",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify(payload),
      signal: controller.signal
    });
    const envelope = (await response.json()) as ApiEnvelope<T>;
    if (!response.ok || envelope.error) {
      throw new Error(envelope.error ? `${envelope.error.message}${envelope.error.detail ? `: ${envelope.error.detail}` : ""}` : `backend http ${response.status}`);
    }
    if (!("data" in envelope)) throw new Error("backend response is missing data");
    return envelope.data as T;
  } finally {
    window.clearTimeout(timer);
  }
}

async function httpPut<T>(path: string, payload: unknown, timeoutMs = backendTimeoutMs): Promise<T> {
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), timeoutMs);
  try {
    const response = await fetch(url(path), {
      method: "PUT",
      headers: { Accept: "application/json", "Content-Type": "application/json" },
      body: JSON.stringify(payload),
      signal: controller.signal
    });
    const envelope = (await response.json()) as ApiEnvelope<T>;
    if (!response.ok || envelope.error) {
      throw new Error(envelope.error ? `${envelope.error.message}${envelope.error.detail ? `: ${envelope.error.detail}` : ""}` : `backend http ${response.status}`);
    }
    if (!("data" in envelope)) throw new Error("backend response is missing data");
    return envelope.data as T;
  } finally {
    window.clearTimeout(timer);
  }
}

async function httpDelete<T>(path: string, params?: Record<string, string | number | undefined>, timeoutMs = backendTimeoutMs): Promise<T> {
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), timeoutMs);
  try {
    const response = await fetch(url(path, params), {
      method: "DELETE",
      headers: { Accept: "application/json" },
      signal: controller.signal
    });
    const envelope = (await response.json()) as ApiEnvelope<T>;
    if (!response.ok || envelope.error) {
      throw new Error(envelope.error ? `${envelope.error.message}${envelope.error.detail ? `: ${envelope.error.detail}` : ""}` : `backend http ${response.status}`);
    }
    if (!("data" in envelope)) throw new Error("backend response is missing data");
    return envelope.data as T;
  } finally {
    window.clearTimeout(timer);
  }
}

async function withFallback<T extends ApiMethod>(
  method: T,
  args: Parameters<MockApi[T]>,
  httpCall?: () => Promise<unknown>,
  options: { fallbackOnBackendError?: boolean } = {}
): Promise<Awaited<ReturnType<MockApi[T]>>> {
  const wailsMethod = window.go?.App?.[method];
  if (wailsMethod) {
    const result = (await wailsMethod(...args)) as Awaited<ReturnType<MockApi[T]>>;
    apiRuntimeMode = "wails";
    apiFailures.delete(String(method));
    return result;
  }
  if (shouldUseBackend() && httpCall && await checkBackendHealth()) {
    try {
      const result = (await httpCall()) as Awaited<ReturnType<MockApi[T]>>;
      apiRuntimeMode = "local";
      backendReachable = true;
      apiFailures.delete(String(method));
      return result;
    } catch (error) {
      apiFailures.set(String(method), {
        method: String(method),
        message: error instanceof Error ? error.message : String(error),
        occurredAt: new Date().toISOString()
      });
      console.warn(`[api] backend ${String(method)} failed`, error);
      if (options.fallbackOnBackendError === false) throw error;
    }
  }
  if (disableMockFallback) {
    throw new Error(`本地服务不可用：${String(method)}`);
  }
  const mockApi = await loadMockApi();
  const mockMethod = mockApi[method] as (...values: unknown[]) => Promise<unknown>;
  if (backendReachable !== true || !httpCall) apiRuntimeMode = "mock";
  return (await mockMethod.apply(mockApi, args)) as Awaited<ReturnType<MockApi[T]>>;
}

async function mockOnly<T extends ApiMethod>(method: T, args: Parameters<MockApi[T]>): Promise<Awaited<ReturnType<MockApi[T]>>> {
  if (disableMockFallback) throw new Error(`发布版不提供模拟数据：${String(method)}`);
  const mockApi = await loadMockApi();
  const mockMethod = mockApi[method] as (...values: unknown[]) => Promise<unknown>;
  return (await mockMethod.apply(mockApi, args)) as Awaited<ReturnType<MockApi[T]>>;
}

function mapWatchlists(groups: Array<{ id: string; name: string; items?: Array<{ assetId: string; groupId: string; alarm?: string }> }>) {
  const items = new Map<string, { assetId: string; groupId: string; alarm: string }>();
  const safeGroups = Array.isArray(groups) ? groups : [];
  safeGroups.forEach((group) => {
    if (group.id === "all") return;
    group.items?.forEach((item) => items.set(item.assetId, { assetId: item.assetId, groupId: item.groupId, alarm: item.alarm || "" }));
  });
  return { groups: safeGroups.map(({ id, name }) => ({ id, name })), items: [...items.values()] };
}

function mapRiskStatus(value: string) {
  if (value === "high") return "高风险";
  if (value === "medium") return "止盈观察";
  if (value === "opportunity") return "观察";
  return "低风险";
}

function mapPortfolio(summary: any) {
  const safeSummary = summary && typeof summary === "object" ? summary : {};
  const rawRows = Array.isArray(safeSummary.positions) ? safeSummary.positions : Array.isArray(safeSummary.rows) ? safeSummary.rows : [];
  const rows = rawRows.map((row: any) => ({
    asset: row.asset,
    quote: row.quote,
    position: row.position,
    marketValue: row.marketValue,
    pnl: row.pnl,
    pnlPercent: row.pnlPercent,
    realizedPnl: row.realizedPnl || 0,
    dividendIncome: row.dividendIncome || 0,
    corporateActionCount: row.corporateActionCount || 0,
    riskStatus: mapRiskStatus(row.riskState)
  }));
  const totalValue = Number(safeSummary.totalValue || 0);
  const totalPnl = Number(safeSummary.totalPnl || 0);
  const industryMap = new Map<string, number>();
  rows.forEach((row: any) => {
    const industry = row.asset?.industry || "未分类";
    industryMap.set(industry, (industryMap.get(industry) || 0) + Number(row.marketValue || 0));
  });
  return {
    totalValue,
    totalPnl,
    totalPnlPercent: totalValue - totalPnl ? (totalPnl / (totalValue - totalPnl)) * 100 : 0,
    totalRealizedPnl: Number(safeSummary.totalRealizedPnl || 0),
    totalDividendIncome: Number(safeSummary.totalDividendIncome || 0),
    totalReturn: Number(safeSummary.totalReturn || totalPnl),
    rows,
    concentration: (Array.isArray(safeSummary.industryExposure) ? safeSummary.industryExposure : [...industryMap.entries()].map(([industry, value]) => ({ name: industry, value, weight: totalValue ? (value / totalValue) * 100 : 0 }))).map((item: any) => ({ industry: item.name, weight: item.weight })),
    industryExposure: Array.isArray(safeSummary.industryExposure) ? safeSummary.industryExposure : [],
    accountExposure: Array.isArray(safeSummary.accountExposure) ? safeSummary.accountExposure : [],
    contribution: [...rows].sort((a: any, b: any) => b.pnl - a.pnl).map((row: any) => ({ name: row.asset.name, pnl: row.pnl, pnlPercent: row.pnlPercent })),
    risks: rows.filter((row: any) => row.riskStatus !== "低风险").map((row: any) => `${row.asset.name}：${row.riskStatus}`),
    nextFocus: ["检查清仓警戒", "复核止盈观察", "确认行业集中度"],
    dataTimestamp: rows[0]?.quote?.fetchedAt || safeSummary.updatedAt || "-"
  };
}

export const api = {
  SearchAssets: (...args: Parameters<MockApi["SearchAssets"]>) =>
    withFallback("SearchAssets", args, () => httpGet("/api/assets/search", { keyword: args[0], market: args[1] })),

  GetWatchlists: (...args: Parameters<MockApi["GetWatchlists"]>) =>
    withFallback("GetWatchlists", args, async () => mapWatchlists(await httpGet("/api/watchlists"))),

  SaveWatchlistItem: (...args: Parameters<MockApi["SaveWatchlistItem"]>) =>
    withFallback("SaveWatchlistItem", args, () => httpPost("/api/watchlists/items", { assetId: args[0], groupId: args[1] }), { fallbackOnBackendError: false }),

  RemoveWatchlistItem: (...args: Parameters<MockApi["RemoveWatchlistItem"]>) =>
    withFallback("RemoveWatchlistItem", args, () => httpDelete("/api/watchlists/items", { assetId: args[0] }), { fallbackOnBackendError: false }),

  GetPortfolio: (...args: Parameters<MockApi["GetPortfolio"]>) =>
    withFallback("GetPortfolio", args, async () => mapPortfolio(await httpGet("/api/portfolio"))),

  SavePosition: (...args: Parameters<MockApi["SavePosition"]>) =>
    withFallback("SavePosition", args, () => httpPost("/api/positions", args[0]), { fallbackOnBackendError: false }),

  RemovePosition: (...args: Parameters<MockApi["RemovePosition"]>) =>
    withFallback("RemovePosition", args, () => httpDelete("/api/positions", { assetId: args[0] }), { fallbackOnBackendError: false }),

  ClearPortfolioPositions: (...args: Parameters<MockApi["ClearPortfolioPositions"]>) =>
    withFallback("ClearPortfolioPositions", args, () => httpPost("/api/positions/clear", {}), { fallbackOnBackendError: false }),

  GetTransactions: (...args: Parameters<MockApi["GetTransactions"]>) =>
    withFallback("GetTransactions", args, () => httpGet("/api/transactions", { assetId: args[0] })),

  SaveTransaction: (...args: Parameters<MockApi["SaveTransaction"]>) =>
    withFallback("SaveTransaction", args, () => httpPost("/api/transactions", args[0]), { fallbackOnBackendError: false }),

  UpdateTransaction: (...args: Parameters<MockApi["UpdateTransaction"]>) =>
    withFallback("UpdateTransaction", args, () => httpPut("/api/transactions", args[0]), { fallbackOnBackendError: false }),

  RemoveTransaction: (...args: Parameters<MockApi["RemoveTransaction"]>) =>
    withFallback("RemoveTransaction", args, () => httpDelete("/api/transactions", { id: args[0] }), { fallbackOnBackendError: false }),

  GetCorporateActions: (...args: Parameters<MockApi["GetCorporateActions"]>) =>
    withFallback("GetCorporateActions", args, () => httpGet("/api/corporate-actions", { assetId: args[0] })),

  SaveCorporateAction: (...args: Parameters<MockApi["SaveCorporateAction"]>) =>
    withFallback("SaveCorporateAction", args, () => httpPost("/api/corporate-actions", args[0]), { fallbackOnBackendError: false }),

  UpdateCorporateAction: (...args: Parameters<MockApi["UpdateCorporateAction"]>) =>
    withFallback("UpdateCorporateAction", args, () => httpPut("/api/corporate-actions", args[0]), { fallbackOnBackendError: false }),

  RemoveCorporateAction: (...args: Parameters<MockApi["RemoveCorporateAction"]>) =>
    withFallback("RemoveCorporateAction", args, () => httpDelete("/api/corporate-actions", { id: args[0] }), { fallbackOnBackendError: false }),

  GetDividendTaxRules: (...args: Parameters<MockApi["GetDividendTaxRules"]>) =>
    withFallback("GetDividendTaxRules", args, () => httpGet("/api/dividend-tax-rules")),

  SaveDividendTaxRule: (...args: Parameters<MockApi["SaveDividendTaxRule"]>) =>
    withFallback("SaveDividendTaxRule", args, () => httpPost("/api/dividend-tax-rules", args[0]), { fallbackOnBackendError: false }),

  RemoveDividendTaxRule: (...args: Parameters<MockApi["RemoveDividendTaxRule"]>) =>
    withFallback("RemoveDividendTaxRule", args, () => httpDelete("/api/dividend-tax-rules", { id: args[0] }), { fallbackOnBackendError: false }),

  GetAIProviderConfig: (...args: Parameters<MockApi["GetAIProviderConfig"]>) =>
    withFallback("GetAIProviderConfig", args, () => httpGet("/api/ai-provider/config")),

  SaveAIProviderConfig: (...args: Parameters<MockApi["SaveAIProviderConfig"]>) =>
    withFallback("SaveAIProviderConfig", args, () => httpPost("/api/ai-provider/config", args[0]), { fallbackOnBackendError: false }),

  TestAIProvider: (...args: Parameters<MockApi["TestAIProvider"]>) =>
    withFallback("TestAIProvider", args, () => httpPost("/api/ai-provider/test", {}), { fallbackOnBackendError: false }),

  GetDataSourceConfigs: (...args: Parameters<MockApi["GetDataSourceConfigs"]>) =>
    withFallback("GetDataSourceConfigs", args, () => httpGet("/api/data-sources")),

  SaveDataSourceConfigs: (...args: Parameters<MockApi["SaveDataSourceConfigs"]>) =>
    withFallback("SaveDataSourceConfigs", args, () => httpPut("/api/data-sources", args[0]), { fallbackOnBackendError: false }),

  TestDataSource: (...args: Parameters<MockApi["TestDataSource"]>) =>
    withFallback("TestDataSource", args, () => httpPost("/api/data-sources/test", { id: args[0] }), { fallbackOnBackendError: false }),

  GetMCPProviders: (...args: Parameters<MockApi["GetMCPProviders"]>) =>
    withFallback("GetMCPProviders", args, () => httpGet("/api/mcp/providers"), { fallbackOnBackendError: false }),

  StartMCPOAuth: (...args: Parameters<MockApi["StartMCPOAuth"]>) =>
    withFallback("StartMCPOAuth", args, () => httpPost("/api/mcp/oauth/start", { providerId: args[0] }, analysisTimeoutMs), { fallbackOnBackendError: false }),

  TestMCP: (...args: Parameters<MockApi["TestMCP"]>) =>
    withFallback("TestMCP", args, () => httpPost("/api/mcp/test", { providerId: args[0] }, analysisTimeoutMs), { fallbackOnBackendError: false }),

  DisconnectMCP: (...args: Parameters<MockApi["DisconnectMCP"]>) =>
    withFallback("DisconnectMCP", args, () => httpPost("/api/mcp/disconnect", { providerId: args[0] }), { fallbackOnBackendError: false }),

  GetMCPFacts: (...args: Parameters<MockApi["GetMCPFacts"]>) =>
    withFallback("GetMCPFacts", args, () => httpGet("/api/mcp/facts", { assetId: args[0], operation: args[1] }), { fallbackOnBackendError: false }),

  GetAccountTransfers: (...args: Parameters<MockApi["GetAccountTransfers"]>) =>
    withFallback("GetAccountTransfers", args, () => httpGet("/api/account-transfers", { assetId: args[0] })),

  SaveAccountTransfer: (...args: Parameters<MockApi["SaveAccountTransfer"]>) =>
    withFallback("SaveAccountTransfer", args, () => httpPost("/api/account-transfers", args[0]), { fallbackOnBackendError: false }),

  UpdateAccountTransfer: (...args: Parameters<MockApi["UpdateAccountTransfer"]>) =>
    withFallback("UpdateAccountTransfer", args, () => httpPut("/api/account-transfers", args[0]), { fallbackOnBackendError: false }),

  RemoveAccountTransfer: (...args: Parameters<MockApi["RemoveAccountTransfer"]>) =>
    withFallback("RemoveAccountTransfer", args, () => httpDelete("/api/account-transfers", { id: args[0] }), { fallbackOnBackendError: false }),

  PreviewImport: (...args: Parameters<MockApi["PreviewImport"]>) =>
    withFallback("PreviewImport", args, () => httpPost("/api/imports/preview", args[0])),

  CommitImport: (...args: Parameters<MockApi["CommitImport"]>) =>
    withFallback("CommitImport", args, () => httpPost("/api/imports/commit", args[0]), { fallbackOnBackendError: false }),

  PreviewBrokerReconciliation: (...args: Parameters<MockApi["PreviewBrokerReconciliation"]>) =>
    withFallback("PreviewBrokerReconciliation", args, () => httpPost("/api/reconciliation/preview", args[0])),

  CreateDatabaseBackup: (...args: Parameters<MockApi["CreateDatabaseBackup"]>) =>
    withFallback("CreateDatabaseBackup", args, () => httpPost("/api/data/backups", {}), { fallbackOnBackendError: false }),

  ClearDemoData: (...args: Parameters<MockApi["ClearDemoData"]>) =>
    withFallback("ClearDemoData", args, () => httpPost("/api/data/demo/clear", { createBackup: args[0] ?? true }), { fallbackOnBackendError: false }),

  GetAlertRules: (...args: Parameters<MockApi["GetAlertRules"]>) =>
    withFallback("GetAlertRules", args, () => httpGet("/api/alerts", { assetId: args[0] })),

  CreateAlertRule: (...args: Parameters<MockApi["CreateAlertRule"]>) =>
    withFallback("CreateAlertRule", args, () => httpPost("/api/alerts", args[0]), { fallbackOnBackendError: false }),

  RemoveAlertRule: (...args: Parameters<MockApi["RemoveAlertRule"]>) =>
    withFallback("RemoveAlertRule", args, () => httpDelete("/api/alerts", { id: args[0] }), { fallbackOnBackendError: false }),

  GetMarketSnapshot: (...args: Parameters<MockApi["GetMarketSnapshot"]>) =>
    withFallback("GetMarketSnapshot", args, () => httpGet("/api/market/snapshot", { market: args[0] }, analysisTimeoutMs)),

  RefreshMarketSnapshot: (...args: Parameters<MockApi["RefreshMarketSnapshot"]>) =>
    withFallback("RefreshMarketSnapshot", args, () => httpPost("/api/market/snapshot/refresh", { market: args[0] }, analysisTimeoutMs), { fallbackOnBackendError: false }),

  GetQuote: (...args: Parameters<MockApi["GetQuote"]>) =>
    withFallback("GetQuote", args, () => httpGet("/api/quotes", { assetId: args[0] })),

  GetQuotes: (...args: Parameters<MockApi["GetQuotes"]>) =>
    withFallback("GetQuotes", args, () => httpPost("/api/quotes/batch", { assetIds: args[0] })),

  GetKLines: (...args: Parameters<MockApi["GetKLines"]>) =>
    withFallback("GetKLines", args, () => httpGet("/api/klines", { assetId: args[0], period: args[1] }, analysisTimeoutMs)),

  GetIndicators: (...args: Parameters<MockApi["GetIndicators"]>) =>
    withFallback("GetIndicators", args, () => httpGet("/api/indicators", { assetId: args[0], period: args[1], indicators: "MA,EMA,MACD,RSI,KDJ,BOLL,ATR,ADX,CCI,OBV,VWAP" }, analysisTimeoutMs)),

  GetSignals: (...args: Parameters<MockApi["GetSignals"]>) =>
    withFallback("GetSignals", args, () => httpGet("/api/signals", { assetId: args[0], period: args[1] }, analysisTimeoutMs)),

  RunBacktest: (...args: Parameters<MockApi["RunBacktest"]>) =>
    withFallback("RunBacktest", args, () => httpGet("/api/backtests", { assetId: args[0].assetId, strategy: args[0].strategy }, analysisTimeoutMs)),

  AnalyzeStock: (...args: Parameters<MockApi["AnalyzeStock"]>) =>
    withFallback("AnalyzeStock", args, () => httpGet("/api/reports/stock", { assetId: args[0] }, analysisTimeoutMs)),

  GetStockEvidence: (...args: Parameters<MockApi["GetStockEvidence"]>) =>
    withFallback("GetStockEvidence", args, () => httpGet("/api/analysis/evidence", { assetId: args[0], refresh: args[1] ? 1 : undefined }, analysisTimeoutMs)),

  GetAnalysisSnapshots: (...args: Parameters<MockApi["GetAnalysisSnapshots"]>) =>
    withFallback("GetAnalysisSnapshots", args, () => httpGet("/api/analysis/snapshots", { assetId: args[0], limit: args[1] })),

  AnalyzePortfolio: (...args: Parameters<MockApi["AnalyzePortfolio"]>) =>
    withFallback("AnalyzePortfolio", args, () => httpGet("/api/reports/portfolio", undefined, analysisTimeoutMs)),

  GetResearchItems: (...args: Parameters<MockApi["GetResearchItems"]>) =>
    withFallback("GetResearchItems", args, () => httpGet("/api/research", { assetId: args[0] })),

  GetTasks: (...args: Parameters<MockApi["GetTasks"]>) =>
    withFallback("GetTasks", args, () => httpGet("/api/tasks")),

  RunTask: (...args: Parameters<MockApi["RunTask"]>) =>
    withFallback("RunTask", args, () => httpPost("/api/tasks/run", { taskId: args[0] }, args[0] === "task-market-catalog" ? 120_000 : analysisTimeoutMs)),

  GetRealtimeRefreshConfig: (...args: Parameters<MockApi["GetRealtimeRefreshConfig"]>) =>
    withFallback("GetRealtimeRefreshConfig", args, () => httpGet("/api/realtime-refresh/config")),

  SaveRealtimeRefreshConfig: (...args: Parameters<MockApi["SaveRealtimeRefreshConfig"]>) =>
    withFallback("SaveRealtimeRefreshConfig", args, () => httpPost("/api/realtime-refresh/config", args[0])),

  GetRefreshStatus: (...args: Parameters<MockApi["GetRefreshStatus"]>) =>
    withFallback("GetRefreshStatus", args, () => httpGet("/api/realtime-refresh/status")),

  RunRefreshNow: (...args: Parameters<MockApi["RunRefreshNow"]>) =>
    withFallback("RunRefreshNow", args, () => httpPost("/api/realtime-refresh/run", { scope: args[0] })),

  GetTaskLogs: (...args: Parameters<MockApi["GetTaskLogs"]>) =>
    withFallback("GetTaskLogs", args, () => httpGet("/api/task-logs")),

  GetHoldingRiskAlerts: (...args: Parameters<MockApi["GetHoldingRiskAlerts"]>) =>
    withFallback("GetHoldingRiskAlerts", args, () => httpGet("/api/holding-risk-alerts")),

  GetHotRecommendations: (...args: Parameters<MockApi["GetHotRecommendations"]>) =>
    withFallback("GetHotRecommendations", args, () => httpGet("/api/hot-recommendations", { market: "A股" })),

  GetDailyResearchPublish: (...args: Parameters<MockApi["GetDailyResearchPublish"]>) =>
    withFallback("GetDailyResearchPublish", args, () => httpGet("/api/research/daily", { market: args[0] || "A股" }, analysisTimeoutMs)),
  GetSettings: (...args: Parameters<MockApi["GetSettings"]>) => mockOnly("GetSettings", args),
  GetStaticCatalog: (...args: Parameters<MockApi["GetStaticCatalog"]>) => mockOnly("GetStaticCatalog", args)
};
