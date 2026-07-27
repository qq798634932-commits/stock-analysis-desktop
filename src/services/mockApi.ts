import {
  assets,
  dailyResearchPublish,
  funds,
  holdingRiskAlerts,
  hotEvents,
  hotRecommendations,
  klineStore,
  marketSnapshot,
  positions,
  providerSettings,
  quotes,
  rankings,
  realtimeRefreshConfig,
  refreshStatus,
  researchItems,
  strategyTemplates,
  taskLogs,
  tasks,
  watchlistGroups,
  watchlistItems
} from "./mockData";
import { analyzeStock, buildIndicators, generateSignals, runBacktest } from "./analysisEngine";
import type { AccountTransfer, AIProviderConfig, AIProviderTestResult, AlertRule, AnalysisSnapshot, Asset, BackupResult, CanonicalFact, CorporateAction, DataSourceConfig, DataSourceTestResult, DemoDataClearResult, DividendTaxRule, ImportIssue, ImportKind, ImportPreview, ImportRequest, ImportResult, Market, MCPOAuthStartResult, MCPProvider, MCPTestResult, Period, PortfolioClearResult, PortfolioExposure, PortfolioSummary, Position, Quote, RealtimeRefreshConfig, ReconciliationReport, ReconciliationRequest, Task, TaskLog, Transaction, WatchlistItem } from "./types";

let taskState: Task[] = structuredClone(tasks);
let refreshConfigState: RealtimeRefreshConfig = structuredClone(realtimeRefreshConfig);
let refreshLogState: TaskLog[] = structuredClone(taskLogs);
let watchlistItemState: WatchlistItem[] = structuredClone(watchlistItems);
let positionState: Position[] = structuredClone(positions);
let positionBaseState: Record<string, Position> = {};
let corporateActionState: CorporateAction[] = [];
let dividendTaxRuleState: DividendTaxRule[] = [];
let aiProviderConfigState: AIProviderConfig = { provider: "openai_compatible", baseUrl: "https://api.openai.com/v1", model: "", enabled: false, apiKeyConfigured: false };
let dataSourceConfigState: DataSourceConfig[] = [
  { id: "eastmoney", name: "EastMoney", enabled: true, baseUrl: "https://push2.eastmoney.com", requiresApiKey: false, apiKeyConfigured: false, markets: ["A股", "ETF"], capabilities: ["实时行情", "批量报价", "历史 K 线", "证券目录同步"], description: "无需密钥。用于 A 股和 ETF 的批量实时行情、K 线与证券目录同步。" },
  { id: "akshare", name: "AKShare / AKTools", enabled: false, baseUrl: "http://127.0.0.1:8080", requiresApiKey: false, apiKeyConfigured: false, markets: ["A股"], capabilities: ["个股资金流备用"], description: "连接本机 AKTools HTTP 服务，只在东方财富个股资金流失败时备用。" },
  { id: "cninfo", name: "巨潮资讯", enabled: true, baseUrl: "https://www.cninfo.com.cn", requiresApiKey: false, apiKeyConfigured: false, markets: ["A股"], capabilities: ["法定公告"], description: "按需查询自选、持仓或当前查看股票的法定信息披露公告。" },
  { id: "tencent", name: "腾讯财经", enabled: true, baseUrl: "https://web.ifzq.gtimg.cn", requiresApiKey: false, apiKeyConfigured: false, markets: ["A股", "ETF"], capabilities: ["历史 K 线备用"], description: "东方财富 K 线不可用时的备用来源。" },
  { id: "tdx", name: "通达信", enabled: true, baseUrl: "https://hq.tdx.com.cn", requiresApiKey: false, apiKeyConfigured: false, markets: ["A股", "ETF"], capabilities: ["历史 K 线备用"], description: "腾讯 K 线仍不可用时的协议备用来源。" },
  { id: "yfinance", name: "Yahoo Finance", enabled: false, baseUrl: "https://query1.finance.yahoo.com", requiresApiKey: false, apiKeyConfigured: false, markets: ["美股", "港股"], capabilities: ["延迟行情", "日线报价"], description: "无需密钥。用于美股、港股公开报价。" },
  { id: "tushare", name: "Tushare", enabled: false, baseUrl: "http://api.tushare.pro", requiresApiKey: true, apiKeyConfigured: false, markets: ["A股"], capabilities: ["收盘后日线", "财务", "复权因子", "交易日历"], description: "需要 Token。只在收盘后任务中同步，不参与实时行情。" }
];
const mcpProviderState: MCPProvider[] = [
  { id: "westock_mcp", name: "腾讯自选股 MCP", mcpUrl: "https://stockbuddy.qq.com/cgi/cgi-bin/openai/mcp/mcp", oauthIssuer: "https://stockbuddy.qq.com", scope: "read", enabled: true, connected: false, lastStatus: "disconnected", capabilities: ["证券搜索", "批量行情", "K线", "财务", "资金流", "新闻", "公告"], readOnly: true, updatedAt: new Date().toISOString() },
  { id: "tdx_mcp", name: "通达信 MCP", mcpUrl: "https://txmcp.tdx.com.cn:3001/txmcp", oauthIssuer: "https://auth.tdx.com.cn", scope: "mcp.read", enabled: true, connected: false, lastStatus: "disconnected", capabilities: ["证券搜索", "批量行情", "K线", "财务", "资金流", "新闻", "公告"], readOnly: true, updatedAt: new Date().toISOString() }
];
let transferState: AccountTransfer[] = [];
let transactionState: Transaction[] = [
  { id: "T-001", assetId: "300750.SZ", side: "buy", date: "2026-04-18", price: 196.4, quantity: 200, fee: 5.2 },
  { id: "T-002", assetId: "300750.SZ", side: "buy", date: "2026-05-21", price: 202.7, quantity: 100, fee: 3.2 },
  { id: "T-003", assetId: "510300.SH", side: "buy", date: "2026-03-15", price: 3.98, quantity: 8000, fee: 2.5 }
];
let alertRuleState: AlertRule[] = [
  { id: "A-300750-1", assetId: "300750.SZ", ruleType: "change_percent", threshold: 4, enabled: true },
  { id: "A-600519-1", assetId: "600519.SH", ruleType: "price_below", threshold: 1420, enabled: true }
];

function clone<T>(value: T): T {
  return structuredClone(value);
}

function assetById(assetId: string) {
  return assets.find((asset) => asset.id === assetId) || assets[0];
}

function quoteById(assetId: string) {
  return quotes[assetId as keyof typeof quotes] as Quote;
}

function positionRiskStatus(position: Position, quote: Quote): PortfolioSummary["rows"][number]["riskStatus"] {
  if (position.stopLoss && quote.price <= position.stopLoss * 1.03) return "高风险";
  if (position.takeProfit && quote.price >= position.takeProfit * 0.95) return "止盈观察";
  const pnlPercent = ((quote.price - position.cost) / position.cost) * 100;
  if (pnlPercent < -5) return "观察";
  return "低风险";
}

function getMockKLines(assetId: string) {
  return clone(klineStore[assetId] || klineStore["300750.SZ"]);
}

function getMockPortfolio(): PortfolioSummary {
  const rows = positionState.map((position) => {
    const asset = assetById(position.assetId);
    const quote = quoteById(position.assetId);
    const marketValue = quote.price * position.quantity;
    const costValue = position.cost * position.quantity;
    const pnl = marketValue - costValue;
    const ledger = mockLedgerState(position.assetId);
    return {
      asset,
      quote,
      position,
      marketValue,
      pnl,
      pnlPercent: ((quote.price - position.cost) / position.cost) * 100,
      realizedPnl: ledger.realizedPnl,
      dividendIncome: ledger.dividendIncome,
      corporateActionCount: ledger.corporateActionCount,
      riskStatus: positionRiskStatus(position, quote)
    };
  });
  const totalValue = rows.reduce((sum, row) => sum + row.marketValue, 0);
  const totalPnl = rows.reduce((sum, row) => sum + row.pnl, 0);
  const ledgerAssetIds = new Set([...transactionState.map((item) => item.assetId), ...corporateActionState.map((item) => item.assetId)]);
  const ledgerTotals = [...ledgerAssetIds].reduce((total, assetId) => {
    const ledger = mockLedgerState(assetId);
    total.realizedPnl += ledger.realizedPnl;
    total.dividendIncome += ledger.dividendIncome;
    return total;
  }, { realizedPnl: 0, dividendIncome: 0 });
  const industryMap = new Map<string, number>();
  const accountMap = new Map<string, number>();
  rows.forEach((row) => industryMap.set(row.asset.industry || "未分类", (industryMap.get(row.asset.industry || "未分类") || 0) + row.marketValue));
  rows.forEach((row) => accountMap.set(row.position.account || "默认账户", (accountMap.get(row.position.account || "默认账户") || 0) + row.marketValue));
  const toExposure = (values: Map<string, number>): PortfolioExposure[] => [...values.entries()].map(([name, value]) => ({ name, value, weight: totalValue ? (value / totalValue) * 100 : 0 })).sort((left, right) => right.value - left.value);
  const industryExposure = toExposure(industryMap);
  return clone({
    totalValue,
    totalPnl,
    totalPnlPercent: totalValue - totalPnl ? (totalPnl / (totalValue - totalPnl)) * 100 : 0,
    totalRealizedPnl: ledgerTotals.realizedPnl,
    totalDividendIncome: ledgerTotals.dividendIncome,
    totalReturn: totalPnl + ledgerTotals.realizedPnl + ledgerTotals.dividendIncome,
    rows,
    concentration: industryExposure.map((item) => ({ industry: item.name, weight: item.weight })),
    industryExposure,
    accountExposure: toExposure(accountMap),
    contribution: rows.slice().sort((a, b) => b.pnl - a.pnl).map((row) => ({ name: row.asset.name, pnl: row.pnl, pnlPercent: row.pnlPercent })),
    risks: rows.filter((row) => row.riskStatus !== "低风险").map((row) => `${row.asset.name}：${row.riskStatus}`),
    nextFocus: ["先处理清仓警戒", "复核 ETF 止盈观察", "确认行业集中度是否过高"],
    dataTimestamp: rows[0]?.quote.fetchedAt || "-"
  });
}

function mockTransactionsFor(assetId: string) {
  return transactionState
    .filter((transaction) => transaction.assetId === assetId)
    .slice()
    .sort((left, right) => `${left.date}-${left.id}`.localeCompare(`${right.date}-${right.id}`));
}

function mockCorporateActionsFor(assetId: string) {
  return corporateActionState
    .filter((action) => action.assetId === assetId)
    .slice()
    .sort((left, right) => `${left.date}-${left.id}`.localeCompare(`${right.date}-${right.id}`));
}

function mockLedgerState(assetId: string) {
  const base = positionBaseState[assetId];
  const position: Position = base ? clone(base) : { assetId, quantity: 0, cost: 0, account: "默认账户" };
  let realizedPnl = 0;
  let dividendIncome = 0;
  const events = [
    ...mockCorporateActionsFor(assetId).map((action) => ({ date: action.date, order: action.type === "split" ? 0 : 1, id: action.id, action })),
    ...mockTransactionsFor(assetId).map((transaction) => ({ date: transaction.date, order: 2, id: transaction.id, transaction }))
  ].sort((left, right) => `${left.date}-${left.order}-${left.id}`.localeCompare(`${right.date}-${right.order}-${right.id}`));
  events.forEach((event) => {
    if ("action" in event) {
      if (event.action.type === "split" && position.quantity > 0) {
        position.quantity *= event.action.splitRatio;
        position.cost /= event.action.splitRatio;
      } else if (event.action.type === "dividend") {
        dividendIncome += position.quantity * event.action.cashPerShare - event.action.taxAmount;
      }
      return;
    }
    const transaction = event.transaction;
    if (transaction.side === "sell") {
      if (transaction.quantity > position.quantity + 1e-9) throw new Error("卖出数量不能超过该笔交易日期前的可用持仓");
      realizedPnl += transaction.price * transaction.quantity - transaction.fee - position.cost * transaction.quantity;
      position.quantity = Math.max(0, position.quantity - transaction.quantity);
      return;
    }
    const nextQuantity = position.quantity + transaction.quantity;
    position.cost = (position.cost * position.quantity + transaction.price * transaction.quantity + transaction.fee) / nextQuantity;
    position.quantity = nextQuantity;
  });
  return { position, realizedPnl, dividendIncome, corporateActionCount: mockCorporateActionsFor(assetId).length };
}

function ensureMockPositionBase(assetId: string) {
  if (positionBaseState[assetId] || transactionState.some((transaction) => transaction.assetId === assetId)) return;
  const current = positionState.find((position) => position.assetId === assetId);
  if (current) positionBaseState[assetId] = clone(current);
}

function rebuildMockPosition(assetId: string) {
  const { position } = mockLedgerState(assetId);
  positionState = position.quantity > 0
    ? [position, ...positionState.filter((row) => row.assetId !== assetId)]
    : positionState.filter((row) => row.assetId !== assetId);
}

function mockImportAsset(row: Record<string, string>) {
  const code = (row.code || "").trim().toUpperCase();
  const market = row.market === "港股" ? "港股" : row.market === "美股" ? "美股" : row.market === "ETF" ? "ETF" : "A股";
  const exchange = (row.exchange || (market === "港股" ? "HK" : market === "美股" ? "NASDAQ" : code.startsWith("6") ? "SH" : "SZ")).toUpperCase();
  const assetId = market === "美股" ? `${code}.US` : `${code}.${exchange}`;
  return { id: assetId, code, name: (row.name || code).trim(), market, exchange, industry: "用户导入" } as Asset;
}

function previewMockImport(request: ImportRequest): { preview: ImportPreview; rows: Array<{ row: number; raw: Record<string, string>; asset: Asset }> } {
  const errors: ImportIssue[] = [];
  const validRows: Array<{ row: number; raw: Record<string, string>; asset: Asset }> = [];
  request.rows.forEach((raw, index) => {
    const row = index + 2;
    const asset = mockImportAsset(raw);
    const positive = (field: string, label: string) => {
      const value = Number(String(raw[field] || "").replace(/,/g, ""));
      if (!(value > 0)) errors.push({ row, field, message: `${label}必须大于 0`, value: raw[field] });
    };
    if (!asset.code) errors.push({ row, field: "code", message: "股票代码不能为空" });
    if (request.kind === "positions") {
      positive("quantity", "持仓数量");
      positive("cost", "持仓成本");
    } else if (request.kind === "transactions") {
      if (!/^(buy|sell|买|卖|买入|卖出)$/i.test(raw.side || "")) errors.push({ row, field: "side", message: "买卖方向必须是买入或卖出", value: raw.side });
      if (!/^\d{4}[-/]\d{2}[-/]\d{2}$/.test(raw.date || "")) errors.push({ row, field: "date", message: "成交日期必须是 YYYY-MM-DD", value: raw.date });
      positive("price", "成交价格");
      positive("quantity", "成交数量");
    } else {
      if (!/^(dividend|cash_dividend|分红|现金分红|派息|split|stock_split|拆股|并股|送转|送股)$/i.test(raw.type || "")) errors.push({ row, field: "type", message: "公司行为类型必须是现金分红或拆并股", value: raw.type });
      if (!/^\d{4}[-/]\d{2}[-/]\d{2}$/.test(raw.date || "")) errors.push({ row, field: "date", message: "生效日期必须是 YYYY-MM-DD", value: raw.date });
      if (/^(dividend|cash_dividend|分红|现金分红|派息)$/i.test(raw.type || "")) positive("cashPerShare", "每股现金分红");
      if (/^(split|stock_split|拆股|并股|送转|送股)$/i.test(raw.type || "")) positive("splitRatio", "拆并股比例");
    }
    if (!errors.some((issue) => issue.row === row)) validRows.push({ row, raw, asset });
  });
  const sample = validRows.slice(0, 10).map(({ row, raw, asset }) => {
    if (request.kind === "positions") return { row, asset, position: { assetId: asset.id, quantity: Number(raw.quantity), cost: Number(raw.cost), account: raw.account || "默认账户", stopLoss: Number(raw.stopLoss || 0), takeProfit: Number(raw.takeProfit || 0) } };
    if (request.kind === "transactions") return { row, asset, transaction: { id: "", assetId: asset.id, side: (/^(sell|卖|卖出)$/i.test(raw.side || "") ? "sell" : "buy") as Transaction["side"], date: (raw.date || "").replace(/\//g, "-"), price: Number(raw.price), quantity: Number(raw.quantity), fee: Number(raw.fee || 0) } };
    const dividend = /^(dividend|cash_dividend|分红|现金分红|派息)$/i.test(raw.type || "");
    return { row, asset, corporateAction: { id: "", assetId: asset.id, type: (dividend ? "dividend" : "split") as CorporateAction["type"], date: (raw.date || "").replace(/\//g, "-"), cashPerShare: dividend ? Number(raw.cashPerShare) : 0, taxAmount: Number(raw.taxAmount || 0), splitRatio: dividend ? 1 : Number(raw.splitRatio), note: raw.note || "" } };
  });
  return { preview: { kind: request.kind, total: request.rows.length, valid: validRows.length, invalid: errors.length, columns: [], sample, errors, ready: validRows.length > 0 && errors.length === 0, updatedAt: new Date().toISOString() }, rows: validRows };
}

export const mockApi = {
  async SearchAssets(keyword: string, market?: Market): Promise<Asset[]> {
    const value = keyword.trim().toLowerCase();
    return clone(
      assets.filter((asset) => {
        const matchesMarket = !market || asset.market === market;
        const matchesKeyword = !value || `${asset.name} ${asset.code} ${asset.pinyin}`.toLowerCase().includes(value);
        return matchesMarket && matchesKeyword;
      })
    );
  },

  async GetWatchlists() {
    return clone({ groups: watchlistGroups, items: watchlistItemState });
  },

  async SaveWatchlistItem(assetId: string, groupId = "focus") {
    const item = { assetId, groupId: groupId || "focus", alarm: watchlistItemState.find((row) => row.assetId === assetId)?.alarm || "" };
    watchlistItemState = [item, ...watchlistItemState.filter((row) => row.assetId !== assetId)];
    return clone(item);
  },

  async RemoveWatchlistItem(assetId: string) {
    const before = watchlistItemState.length;
    watchlistItemState = watchlistItemState.filter((row) => row.assetId !== assetId);
    return before !== watchlistItemState.length;
  },

  async GetPortfolio(): Promise<PortfolioSummary> {
    return getMockPortfolio();
  },

  async SavePosition(position: Position) {
    positionState = [clone(position), ...positionState.filter((row) => row.assetId !== position.assetId)];
    if (!transactionState.some((transaction) => transaction.assetId === position.assetId)) positionBaseState[position.assetId] = clone(position);
    return clone(position);
  },

  async RemovePosition(assetId: string) {
    const before = positionState.length;
    positionState = positionState.filter((row) => row.assetId !== assetId);
    if (!transactionState.some((transaction) => transaction.assetId === assetId)) delete positionBaseState[assetId];
    return before !== positionState.length;
  },

  async ClearPortfolioPositions(): Promise<PortfolioClearResult> {
    const deletedPositions = positionState.length;
    positionState = [];
    return {
      deletedPositions,
      deletedAccountPositions: deletedPositions,
      historyPreserved: true,
      clearedAt: new Date().toISOString(),
      backup: { path: "/tmp/mock-backup.db", createdAt: new Date().toISOString(), sizeBytes: 0 }
    };
  },

  async GetTransactions(assetId = "") {
    const rows = assetId ? transactionState.filter((row) => row.assetId === assetId) : transactionState;
    return clone(rows.slice().sort((a, b) => `${b.date}-${b.id}`.localeCompare(`${a.date}-${a.id}`)));
  },

  async SaveTransaction(input: Omit<Transaction, "id"> & { id?: string }) {
    const transaction: Transaction = { ...input, id: input.id || `T-${Date.now()}` };
    ensureMockPositionBase(input.assetId);
    const previousTransactions = transactionState;
    const previousPositions = positionState;
    transactionState = [transaction, ...transactionState.filter((row) => row.id !== transaction.id)];
    try {
      rebuildMockPosition(input.assetId);
    } catch (error) {
      transactionState = previousTransactions;
      positionState = previousPositions;
      throw error;
    }
    return clone(transaction);
  },

  async UpdateTransaction(input: Transaction) {
    const existing = transactionState.find((transaction) => transaction.id === input.id);
    if (!existing) throw new Error("交易记录不存在");
    if (input.assetId !== existing.assetId) throw new Error("暂不支持变更交易标的");
    const previousTransactions = transactionState;
    const previousPositions = positionState;
    transactionState = transactionState.map((transaction) => transaction.id === input.id ? clone(input) : transaction);
    try {
      rebuildMockPosition(input.assetId);
    } catch (error) {
      transactionState = previousTransactions;
      positionState = previousPositions;
      throw error;
    }
    return clone(input);
  },

  async RemoveTransaction(transactionId: string) {
    const existing = transactionState.find((transaction) => transaction.id === transactionId);
    if (!existing) return false;
    const previousTransactions = transactionState;
    const previousPositions = positionState;
    transactionState = transactionState.filter((transaction) => transaction.id !== transactionId);
    try {
      rebuildMockPosition(existing.assetId);
    } catch (error) {
      transactionState = previousTransactions;
      positionState = previousPositions;
      throw error;
    }
    return true;
  },

  async GetCorporateActions(assetId = "") {
    const rows = assetId ? corporateActionState.filter((action) => action.assetId === assetId) : corporateActionState;
    return clone(rows.slice().sort((left, right) => `${right.date}-${right.id}`.localeCompare(`${left.date}-${left.id}`)));
  },

  async SaveCorporateAction(input: Omit<CorporateAction, "id"> & { id?: string }) {
    const action: CorporateAction = { ...input, id: input.id || `CA-${Date.now()}`, note: input.note || "", taxMode: input.taxMode || "manual" };
    if (action.type === "dividend" && action.taxMode === "auto") {
      const asset = assets.find((item) => item.id === action.assetId);
      const rule = dividendTaxRuleState.find((item) => item.enabled && (item.market === "全部" || item.market === asset?.market) && (!item.effectiveFrom || item.effectiveFrom <= action.date) && (!item.effectiveTo || item.effectiveTo >= action.date));
      action.taxRuleId = rule?.id;
      action.taxRate = rule?.rate || 0;
      action.taxAmount = (positionState.find((item) => item.assetId === action.assetId)?.quantity || 0) * action.cashPerShare * action.taxRate;
    }
    ensureMockPositionBase(action.assetId);
    const previousActions = corporateActionState;
    const previousPositions = positionState;
    corporateActionState = [action, ...corporateActionState.filter((item) => item.id !== action.id)];
    try {
      rebuildMockPosition(action.assetId);
    } catch (error) {
      corporateActionState = previousActions;
      positionState = previousPositions;
      throw error;
    }
    return clone(action);
  },

  async UpdateCorporateAction(input: CorporateAction) {
    const existing = corporateActionState.find((action) => action.id === input.id);
    if (!existing) throw new Error("公司行为记录不存在");
    if (existing.assetId !== input.assetId) throw new Error("暂不支持变更公司行为标的");
    const previousActions = corporateActionState;
    const previousPositions = positionState;
    corporateActionState = corporateActionState.map((action) => action.id === input.id ? clone(input) : action);
    try {
      rebuildMockPosition(input.assetId);
    } catch (error) {
      corporateActionState = previousActions;
      positionState = previousPositions;
      throw error;
    }
    return clone(input);
  },

  async RemoveCorporateAction(actionId: string) {
    const existing = corporateActionState.find((action) => action.id === actionId);
    if (!existing) return false;
    const previousActions = corporateActionState;
    const previousPositions = positionState;
    corporateActionState = corporateActionState.filter((action) => action.id !== actionId);
    try {
      rebuildMockPosition(existing.assetId);
    } catch (error) {
      corporateActionState = previousActions;
      positionState = previousPositions;
      throw error;
    }
    return true;
  },

  async GetDividendTaxRules() { return clone(dividendTaxRuleState); },

  async SaveDividendTaxRule(input: Omit<DividendTaxRule, "id"> & { id?: string }) {
    const rule: DividendTaxRule = { ...input, id: input.id || `DTR-${Date.now()}` };
    const index = dividendTaxRuleState.findIndex((item) => item.id === rule.id);
    if (index >= 0) dividendTaxRuleState[index] = rule;
    else dividendTaxRuleState.unshift(rule);
    return clone(rule);
  },

  async RemoveDividendTaxRule(ruleId: string) {
    const before = dividendTaxRuleState.length;
    dividendTaxRuleState = dividendTaxRuleState.filter((item) => item.id !== ruleId);
    return before !== dividendTaxRuleState.length;
  },

  async GetAccountTransfers(assetId = "") {
    const rows = assetId ? transferState.filter((transfer) => transfer.assetId === assetId) : transferState;
    return clone(rows.slice().sort((left, right) => `${right.date}-${right.id}`.localeCompare(`${left.date}-${left.id}`)));
  },

  async SaveAccountTransfer(input: Omit<AccountTransfer, "id"> & { id?: string }) {
    const transfer: AccountTransfer = { ...input, id: input.id || `TR-${Date.now()}`, note: input.note || "" };
    if (!transfer.assetId || !transfer.fromAccount || !transfer.toAccount || transfer.fromAccount === transfer.toAccount || transfer.quantity <= 0) throw new Error("请填写有效的转出账户、转入账户和数量");
    transferState = [transfer, ...transferState.filter((item) => item.id !== transfer.id)];
    return clone(transfer);
  },

  async UpdateAccountTransfer(input: AccountTransfer) {
    if (!transferState.some((transfer) => transfer.id === input.id)) throw new Error("转仓记录不存在");
    transferState = transferState.map((transfer) => transfer.id === input.id ? clone(input) : transfer);
    return clone(input);
  },

  async RemoveAccountTransfer(transferId: string) {
    const count = transferState.length;
    transferState = transferState.filter((transfer) => transfer.id !== transferId);
    return count !== transferState.length;
  },

  async PreviewImport(request: ImportRequest) {
    return clone(previewMockImport(request).preview);
  },

  async CommitImport(request: ImportRequest): Promise<ImportResult> {
    const { preview, rows } = previewMockImport(request);
    if (!preview.ready) return { kind: request.kind, total: preview.total, imported: 0, skipped: preview.total, errors: preview.errors, demoDataCleared: false };
    if (request.clearDemoData) {
      positionState = [];
      positionBaseState = {};
      transactionState = [];
      corporateActionState = [];
      transferState = [];
      watchlistItemState = [];
      alertRuleState = [];
    }
    for (const row of rows) {
      if (request.kind === "positions") {
        await this.SavePosition({ assetId: row.asset.id, quantity: Number(row.raw.quantity), cost: Number(row.raw.cost), account: row.raw.account || "默认账户", stopLoss: Number(row.raw.stopLoss || 0), takeProfit: Number(row.raw.takeProfit || 0) });
      } else if (request.kind === "transactions") {
        const side = /^(sell|卖|卖出)$/i.test(row.raw.side || "") ? "sell" : "buy";
        await this.SaveTransaction({ assetId: row.asset.id, side: side as Transaction["side"], date: row.raw.date.replace(/\//g, "-"), price: Number(row.raw.price), quantity: Number(row.raw.quantity), fee: Number(row.raw.fee || 0) });
      } else {
        const dividend = /^(dividend|cash_dividend|分红|现金分红|派息)$/i.test(row.raw.type || "");
        await this.SaveCorporateAction({ id: "", assetId: row.asset.id, type: dividend ? "dividend" : "split", date: row.raw.date.replace(/\//g, "-"), cashPerShare: dividend ? Number(row.raw.cashPerShare) : 0, taxAmount: Number(row.raw.taxAmount || 0), splitRatio: dividend ? 1 : Number(row.raw.splitRatio), note: row.raw.note || "" });
      }
      if (request.kind !== "corporate_actions") await this.SaveWatchlistItem(row.asset.id, "holding");
    }
    return { importId: `MOCK-IMP-${Date.now()}`, kind: request.kind, total: request.rows.length, imported: rows.length, skipped: 0, errors: [], demoDataCleared: Boolean(request.clearDemoData) };
  },

  async PreviewBrokerReconciliation(request: ReconciliationRequest): Promise<ReconciliationReport> {
    const preview = previewMockImport({ kind: "transactions", rows: request.rows });
    const used = new Set<string>();
    const records: ReconciliationReport["records"] = [];
    let matched = 0;
    let missingLocal = 0;
    let differences = 0;
    for (const row of preview.rows) {
      const side = /^(sell|卖|卖出)$/i.test(row.raw.side || "") ? "sell" : "buy";
      const transaction: Transaction = { id: "", assetId: row.asset.id, side: side as Transaction["side"], date: (row.raw.date || "").replace(/\//g, "-"), price: Number(row.raw.price), quantity: Number(row.raw.quantity), fee: Number(row.raw.fee || 0), account: row.raw.account || "" };
      const exact = transactionState.find((local) => !used.has(local.id) && local.assetId === transaction.assetId && local.side === transaction.side && local.date === transaction.date && local.quantity === transaction.quantity && local.price === transaction.price && local.fee === transaction.fee && (!transaction.account || local.account === transaction.account));
      if (exact) {
        used.add(exact.id);
        matched += 1;
        records.push({ status: "matched", broker: { row: row.row, asset: row.asset, transaction }, local: clone(exact) });
        continue;
      }
      const candidate = transactionState.find((local) => !used.has(local.id) && local.assetId === transaction.assetId && local.side === transaction.side && local.date === transaction.date && local.quantity === transaction.quantity && (!transaction.account || local.account === transaction.account));
      if (candidate) {
        used.add(candidate.id);
        const fields = [candidate.price !== transaction.price ? "成交价格" : "", candidate.fee !== transaction.fee ? "手续费" : ""].filter(Boolean);
        differences += 1;
        records.push({ status: "difference", broker: { row: row.row, asset: row.asset, transaction }, local: clone(candidate), differences: fields });
      } else {
        missingLocal += 1;
        records.push({ status: "missing_local", broker: { row: row.row, asset: row.asset, transaction } });
      }
    }
    const missingBroker = transactionState.filter((local) => !used.has(local.id));
    records.push(...missingBroker.map((local) => ({ status: "missing_broker" as const, local: clone(local) })));
    return { sourceName: request.sourceName, total: request.rows.length, valid: preview.rows.length, matched, missingLocal, missingBroker: missingBroker.length, differences, errors: preview.preview.errors, records, updatedAt: new Date().toISOString() };
  },

  async CreateDatabaseBackup(): Promise<BackupResult> {
    return { path: "Mock 会话不生成数据库文件", createdAt: new Date().toISOString(), sizeBytes: 0 };
  },

  async ClearDemoData(_createBackup = true): Promise<DemoDataClearResult> {
    const result = { deletedAssets: watchlistItemState.length, deletedPositions: positionState.length, deletedTransactions: transactionState.length };
    positionState = [];
    positionBaseState = {};
    transactionState = [];
    corporateActionState = [];
    transferState = [];
    watchlistItemState = [];
    alertRuleState = [];
    return result;
  },

  async GetAlertRules(assetId = "") {
    return clone(assetId ? alertRuleState.filter((row) => row.assetId === assetId) : alertRuleState);
  },

  async CreateAlertRule(input: Omit<AlertRule, "id"> & { id?: string }) {
    const rule: AlertRule = { ...input, id: input.id || `A-${Date.now()}` };
    alertRuleState = [rule, ...alertRuleState.filter((row) => row.id !== rule.id)];
    return clone(rule);
  },

  async RemoveAlertRule(ruleId: string) {
    const before = alertRuleState.length;
    alertRuleState = alertRuleState.filter((row) => row.id !== ruleId);
    return before !== alertRuleState.length;
  },

  async GetMarketSnapshot(market: Market) {
    return clone(marketSnapshot[market] || marketSnapshot["A股"]);
  },

  async RefreshMarketSnapshot(market: Market) {
    const snapshot = clone(marketSnapshot[market] || marketSnapshot["A股"]);
    return { ...snapshot, cached: false, fetchedAt: new Date().toISOString() };
  },

  async GetQuote(assetId: string) {
    return clone(quoteById(assetId));
  },

  async GetQuotes(assetIds: string[]) {
    const quotes = Object.fromEntries(assetIds.map((assetId) => [assetId, clone(quoteById(assetId))]));
    return { quotes, errors: {}, source: "mock", fetchedAt: new Date().toISOString() };
  },

  async GetKLines(assetId: string, _period: Period) {
    return getMockKLines(assetId);
  },

  async GetIndicators(assetId: string, period: Period) {
    const klines = getMockKLines(assetId);
    return buildIndicators(klines);
  },

  async GetSignals(assetId: string, period: Period) {
    const asset = assetById(assetId);
    const quote = quoteById(assetId);
    const klines = getMockKLines(assetId);
    return generateSignals(asset, quote, klines, 78);
  },

  async RunBacktest(request: { assetId: string; strategy: string }) {
    const asset = assetById(request.assetId);
    return runBacktest(asset, klineStore[asset.id], { strategy: request.strategy });
  },

  async AnalyzeStock(assetId: string) {
    const asset = assetById(assetId);
    return analyzeStock(asset, quoteById(assetId), klineStore[assetId], researchItems.filter((item) => item.assetId === assetId), positionState.find((position) => position.assetId === assetId));
  },

  async GetStockEvidence(assetId: string, _force = false) {
    const report = await this.AnalyzeStock(assetId);
    return {
      assetId,
      dimensions: report.sections,
      coverage: report.coverage,
      fetchedAt: report.dataTimestamp
    };
  },

  async GetAnalysisSnapshots(_assetId: string, _limit = 60): Promise<AnalysisSnapshot[]> {
    return [];
  },

  async AnalyzePortfolio() {
    return getMockPortfolio();
  },

  async GetResearchItems(assetId: string) {
    return clone(researchItems.filter((item) => item.assetId === assetId));
  },

  async GetTasks() {
    return clone(taskState);
  },

  async RunTask(taskId: string) {
    taskState = taskState.map((task) => (task.id === taskId ? { ...task, status: task.status === "running" ? "done" : "running" } : task));
    return clone(taskState.find((task) => task.id === taskId));
  },

  async GetRealtimeRefreshConfig() {
    return clone(refreshConfigState);
  },

  async SaveRealtimeRefreshConfig(config: RealtimeRefreshConfig) {
    refreshConfigState = clone(config);
    return clone(refreshConfigState);
  },

  async GetRefreshStatus() {
    return clone({
      ...refreshStatus,
      running: refreshConfigState.enabled,
      mode: refreshConfigState.enabled ? refreshStatus.mode : "idle",
      nextRunAt: refreshConfigState.enabled ? refreshStatus.nextRunAt : "-",
      message: refreshConfigState.enabled ? refreshStatus.message : "实时抓取已暂停，当前只使用手动刷新。"
    });
  },

  async RunRefreshNow(scope: RealtimeRefreshConfig["scope"] = refreshConfigState.scope) {
    const startedAt = `${new Date().toISOString().slice(0, 10)} ${new Date().toTimeString().slice(0, 8)}`;
    const log: TaskLog = {
      id: `log-manual-${Date.now()}`,
      taskName: "手动行情刷新",
      scope,
      status: "success",
      startedAt,
      durationMs: 760,
      source: refreshConfigState.dataSources[0] || "mock",
      successCount: scope === "all" ? assets.length : positionState.length,
      failedCount: 0,
      message: "已按当前设置刷新行情、风险提示和热股推荐。"
    };
    refreshLogState = [log, ...refreshLogState].slice(0, 12);
    taskState = taskState.map((task) => (task.id === "task-realtime-refresh" ? { ...task, status: "done" } : task));
    return clone(log);
  },

  async GetTaskLogs() {
    return clone({ rows: refreshLogState, total: refreshLogState.length });
  },

  async GetHoldingRiskAlerts() {
    return clone(holdingRiskAlerts);
  },

  async GetHotRecommendations() {
    return clone(hotRecommendations);
  },

  async GetDailyResearchPublish(_market: Market = "A股") {
    return clone(dailyResearchPublish);
  },

  async GetSettings() {
    return clone(providerSettings);
  },

  async GetAIProviderConfig() { return clone(aiProviderConfigState); },

  async SaveAIProviderConfig(input: AIProviderConfig) {
    aiProviderConfigState = { ...input, apiKey: "", clearApiKey: false, apiKeyConfigured: input.clearApiKey ? false : Boolean(input.apiKey || aiProviderConfigState.apiKeyConfigured), updatedAt: new Date().toISOString() };
    return clone(aiProviderConfigState);
  },

  async TestAIProvider(): Promise<AIProviderTestResult> {
    if (!aiProviderConfigState.enabled) throw new Error("AI provider is not enabled");
    return { ok: true, provider: aiProviderConfigState.provider, model: aiProviderConfigState.model, latencyMs: 0, message: "Mock 模式未连接外部模型服务。" };
  },

  async GetDataSourceConfigs() { return clone(dataSourceConfigState); },

  async SaveDataSourceConfigs(input: DataSourceConfig[]) {
    dataSourceConfigState = input.map((source) => ({
      ...source,
      apiKey: "",
      clearApiKey: false,
      apiKeyConfigured: source.clearApiKey ? false : Boolean(source.apiKey || source.apiKeyConfigured),
      updatedAt: new Date().toISOString()
    }));
    return clone(dataSourceConfigState);
  },

  async TestDataSource(id: string): Promise<DataSourceTestResult> {
    const source = dataSourceConfigState.find((item) => item.id === id);
    if (!source) throw new Error("未找到数据源");
    if (!source.enabled) return { id, name: source.name, ok: false, status: "disabled", latencyMs: 0, message: "数据源当前未启用；保存并打开开关后再测试。", checkedAt: new Date().toISOString() };
    if (source.requiresApiKey && !source.apiKeyConfigured) return { id, name: source.name, ok: false, status: "missing_key", latencyMs: 0, message: "缺少 API Key / Token；请先填写并保存。", checkedAt: new Date().toISOString() };
    return { id, name: source.name, ok: true, status: "ok", latencyMs: 0, message: "Mock 模式未请求外部服务；发布版会执行真实抓取测试。", checkedAt: new Date().toISOString() };
  },
  async GetMCPProviders(): Promise<MCPProvider[]> { return clone(mcpProviderState); },
  async StartMCPOAuth(_providerId: MCPProvider["id"]): Promise<MCPOAuthStartResult> { throw new Error("Mock 模式不连接金融 MCP"); },
  async TestMCP(providerId: MCPProvider["id"]): Promise<MCPTestResult> { return { providerId, ok: false, status: "disconnected", latencyMs: 0, tools: [], message: "Mock 模式不连接金融 MCP", checkedAt: new Date().toISOString() }; },
  async DisconnectMCP(_providerId: MCPProvider["id"]) { return true; },
  async GetMCPFacts(_assetId?: string, _operation?: string): Promise<CanonicalFact[]> { return []; },

  async GetStaticCatalog() {
    return clone({ rankings, funds, hotEvents, strategyTemplates });
  }
};

export type MockApi = typeof mockApi;
