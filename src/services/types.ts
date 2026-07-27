export type Market = "A股" | "港股" | "美股" | "ETF" | "基金";
export type Period = "分时" | "1分" | "5分" | "15分" | "30分" | "60分" | "日线" | "周线" | "月线";
export type ViewStatus = "normal" | "loading" | "error" | "stale" | "empty";

export type Asset = {
  id: string;
  code: string;
  name: string;
  market: Market;
  exchange: string;
  industry?: string;
  pinyin?: string;
};

export type Quote = {
  assetId: string;
  price: number;
  open?: number;
  prevClose?: number;
  change: number;
  changePercent: number;
  high: number;
  low: number;
  amount: number;
  turnover?: number;
  pe?: number;
  pb?: number;
  source: string;
  fetchedAt: string;
  tradingDay: string;
  cached: boolean;
  cacheExpireAt: string;
};

export type QuoteBatchResult = {
  quotes: Record<string, Quote>;
  errors?: Record<string, string>;
  source: string;
  fetchedAt: string;
};

export type KLine = {
  assetId: string;
  date: string;
  open: number;
  high: number;
  low: number;
  close: number;
  volume: number;
  amount: number;
  source: string;
  fetchedAt: string;
  tradingDay: string;
  cached: boolean;
  cacheExpireAt: string;
};

export type WatchlistGroup = {
  id: string;
  name: string;
};

export type WatchlistItem = {
  assetId: string;
  groupId: string;
  alarm: string;
};

export type Position = {
  assetId: string;
  quantity: number;
  cost: number;
  account: string;
  stopLoss?: number;
  takeProfit?: number;
};

export type Transaction = {
  id: string;
  assetId: string;
  side: "buy" | "sell";
  date: string;
  price: number;
  quantity: number;
  fee: number;
  account?: string;
};

export type AccountTransfer = {
  id: string;
  assetId: string;
  fromAccount: string;
  toAccount: string;
  date: string;
  quantity: number;
  cost: number;
  fee: number;
  note?: string;
};

export type CorporateAction = {
  id: string;
  assetId: string;
  type: "dividend" | "split";
  date: string;
  cashPerShare: number;
  taxAmount: number;
  taxPerShare?: number;
  taxMode?: "manual" | "auto";
  taxRuleId?: string;
  taxRate?: number;
  splitRatio: number;
  note?: string;
};

export type DividendTaxRule = {
  id: string;
  name: string;
  market: "全部" | Market;
  rate: number;
  effectiveFrom?: string;
  effectiveTo?: string;
  enabled: boolean;
};

export type ImportKind = "positions" | "transactions" | "corporate_actions" | "broker_statement";

export type ImportIssue = {
  row: number;
  field: string;
  message: string;
  value?: string;
};

export type ImportRow = {
  row: number;
  asset: Asset;
  position?: Position;
  transaction?: Transaction;
  corporateAction?: CorporateAction;
};

export type ImportRequest = {
  kind: ImportKind;
  sourceName?: string;
  rows: Array<Record<string, string>>;
  clearDemoData?: boolean;
  createBackup?: boolean;
};

export type ImportPreview = {
  kind: ImportKind;
  total: number;
  valid: number;
  invalid: number;
  columns: string[];
  sample: ImportRow[];
  errors: ImportIssue[];
  ready: boolean;
  updatedAt: string;
};

export type BackupResult = {
  path: string;
  createdAt: string;
  sizeBytes: number;
};

export type PortfolioClearResult = {
  deletedPositions: number;
  deletedAccountPositions: number;
  historyPreserved: boolean;
  clearedAt: string;
  backup: BackupResult;
};

export type ImportResult = {
  importId?: string;
  kind: ImportKind;
  total: number;
  imported: number;
  skipped: number;
  errors: ImportIssue[];
  backup?: BackupResult;
  demoDataCleared: boolean;
};

export type DemoDataClearResult = {
  deletedAssets: number;
  deletedPositions: number;
  deletedTransactions: number;
  backup?: BackupResult;
};

export type ReconciliationRequest = {
  sourceName?: string;
  rows: Array<Record<string, string>>;
};

export type BrokerStatementEntry = {
  row: number;
  asset: Asset;
  transaction: Transaction;
};

export type ReconciliationRecord = {
  status: "matched" | "missing_local" | "missing_broker" | "difference";
  broker?: BrokerStatementEntry;
  local?: Transaction;
  differences?: string[];
};

export type ReconciliationReport = {
  sourceName?: string;
  total: number;
  valid: number;
  matched: number;
  missingLocal: number;
  missingBroker: number;
  differences: number;
  errors: ImportIssue[];
  records: ReconciliationRecord[];
  updatedAt: string;
};

export type AlertRule = {
  id: string;
  assetId: string;
  ruleType: "price_above" | "price_below" | "change_percent" | "volume_change";
  threshold: number;
  enabled: boolean;
};

export type PortfolioRow = {
  asset: Asset;
  quote: Quote;
  position: Position;
  marketValue: number;
  pnl: number;
  pnlPercent: number;
  realizedPnl: number;
  dividendIncome: number;
  corporateActionCount: number;
  riskStatus: "低风险" | "观察" | "高风险" | "止盈观察";
};

export type PortfolioExposure = {
  name: string;
  value: number;
  weight: number;
};

export type PortfolioSummary = {
  totalValue: number;
  totalPnl: number;
  totalPnlPercent: number;
  totalRealizedPnl: number;
  totalDividendIncome: number;
  totalReturn: number;
  rows: PortfolioRow[];
  concentration: Array<{ industry: string; weight: number }>;
  industryExposure: PortfolioExposure[];
  accountExposure: PortfolioExposure[];
  contribution: Array<{ name: string; pnl: number; pnlPercent: number }>;
  risks: string[];
  nextFocus: string[];
  dataTimestamp: string;
};

export type MarketSnapshot = {
  market: string;
  indices: Array<{ name: string; value: number; changePercent: number }>;
  breadth: {
    up: number;
    down: number;
    flat: number;
    amount: number;
    northbound?: number;
    southbound?: number;
    temperature: number;
  };
  sectors: Array<{
    code?: string;
    name: string;
    changePercent: number;
    inflow: number;
    inflowPercent?: number;
    leaderName?: string;
    leaderCode?: string;
    leaderChangePercent?: number;
    strength: number;
  }>;
  hotEvents: Array<{
    id: string;
    assetId?: string;
    code?: string;
    name: string;
    eventType: string;
    detail: string;
    impact: string;
    confidence: number;
    changePercent?: number;
    time: string;
    source: string;
  }>;
  hotStocks: Asset[];
  source: string;
  fetchedAt: string;
  tradingDay: string;
  cached: boolean;
  cacheExpireAt: string;
};

export type Signal = {
  signal_type: string;
  direction: "watch_buy" | "watch_sell" | "risk" | "risk_control" | "neutral";
  strength: number;
  reason: string;
  trigger_price: number;
  invalid_price: number;
  created_at: string;
  data_timestamp: string;
};

export type IndicatorBundle = {
  series: {
    ma5: Array<number | undefined>;
    ma20: Array<number | undefined>;
    ma60: Array<number | undefined>;
    ema20: number[];
    macd: { dif: number[]; dea: number[]; hist: number[] };
    rsi14: Array<number | undefined>;
    boll: { mid: Array<number | undefined>; upper: Array<number | undefined>; lower: Array<number | undefined> };
    atr14: Array<number | undefined>;
    obv: number[];
    cci20: Array<number | undefined>;
    adx14: Array<number | undefined>;
    volumeMa5: Array<number | undefined>;
  };
  latest: {
    ma5: number;
    ma20: number;
    ma60: number;
    ema20: number;
    macdDif: number;
    macdDea: number;
    macdHist: number;
    rsi14: number;
    atr14: number;
    cci20: number;
    adx14: number;
    obv: number;
    support: number;
    resistance: number;
    volatility: number;
    maxDrawdown: number;
  };
};

export type BacktestRun = {
  assetId: string;
  assetName: string;
  strategy: string;
  metrics: {
    totalReturn: number;
    maxDrawdown: number;
    winRate: number;
    profitFactor: number;
    tradeCount: number;
    holdingDaysAvg: number;
    sharpe: number;
  };
  trades: Array<{ date: string; side: "buy" | "sell"; price: number; quantity: number; pnl?: number; reason: string }>;
  equityCurve: Array<{ date: string; value: number }>;
  dataTimestamp: string;
};

export type ResearchItem = {
  id?: string;
  assetId: string;
  type: "公告" | "新闻" | "财务" | "研报";
  title: string;
  summary: string;
  impact: string;
  url: string;
  publishedAt?: string;
  source?: string;
  eventType?: string;
  relevance?: number;
  dedupKey?: string;
};

export type EvidenceStatus = "available" | "confirmed_empty" | "unavailable" | "failed" | "stale";

export type EvidenceItem = {
  id: string;
  dimension: "技术面" | "基本面" | "资金面" | "消息面";
  label: string;
  rawValue?: unknown;
  value: string;
  unit?: string;
  direction: "positive" | "neutral" | "negative";
  source: string;
  sourceUrl?: string;
  dataTime: string;
  reportPeriod?: string;
  tradingDay?: string;
  fetchedAt?: string;
  judgmentRule?: string;
  qualityStatus?: string;
  scoreContribution?: number | null;
  evidenceGroup?: string;
  sourceLevel?: "official_announcement" | "statutory_disclosure" | "authoritative_financial_media" | "ordinary_news";
  factStatus?: "confirmed_fact" | "unaudited_forecast" | "media_summary" | "unverified";
  mergedSourceCount?: number;
  cached: boolean;
  eventType?: string;
  relevance?: number;
  dedupKey?: string;
};

export type DimensionAnalysis = {
  name: "技术面" | "基本面" | "资金面" | "消息面";
  status: EvidenceStatus;
  conclusion: string;
  evidence: EvidenceItem[];
  sources: string[];
  dataTime: string;
  cached: boolean;
  error?: string;
  methodology?: string;
  qualityStatus?: string;
  evidenceConfidence?: number;
};

export type DimensionScoreBreakdown = {
  name: DimensionAnalysis["name"];
  status: EvidenceStatus;
  rawScore: number | null;
  weight: number;
  normalizedWeight: number | null;
  contribution: number | null;
  positiveEvidenceIds: string[];
  negativeEvidenceIds: string[];
  neutralEvidenceIds: string[];
  evidenceContributions?: Array<{ evidenceId: string; contribution: number }>;
  evidenceConfidence?: number | null;
  notScoredReason: string;
};

export type ScoreBreakdown = {
  scoringVersion: string;
  overallScore: number | null;
  scoreAllowed: boolean;
  availableWeight: number;
  dimensions: DimensionScoreBreakdown[];
  methodology: string;
};

export type OverallAnalysisPoint = {
  dimension: DimensionAnalysis["name"];
  text: string;
  evidenceIds: string[];
};

export type OverallAnalysis = {
  stance: "偏积极观察" | "中性偏积极" | "中性等待" | "谨慎观察" | "数据不足";
  conclusion: string;
  investmentJudgment: string;
  dimensionViews: Array<{
    name: DimensionAnalysis["name"];
    status: EvidenceStatus;
    score: number | null;
    signal: "偏强" | "中性偏强" | "中性" | "中性偏弱" | "偏弱" | "数据不足";
    conclusion: string;
  }>;
  supportingPoints: OverallAnalysisPoint[];
  riskPoints: OverallAnalysisPoint[];
  methodology: string;
};

export type AnalysisCoverage = {
  coveredDimensions: number;
  totalDimensions: number;
  percent: number;
  missingDimensions: string[];
  scoreAllowed: boolean;
};

export type StockEvidenceContext = {
  assetId: string;
  dimensions: DimensionAnalysis[];
  coverage: AnalysisCoverage;
  fetchedAt: string;
};

export type AnalysisReport = {
  assetId: string;
  title: string;
  score: number | null;
  trend: "强势" | "震荡" | "弱势" | "数据不足";
  confidence: number;
  evidenceConfidence?: number;
  scoringVersion?: string;
  scoreBreakdown?: ScoreBreakdown;
  overallAnalysis?: OverallAnalysis;
  coverage: AnalysisCoverage;
  dataTimestamp: string;
  sections: DimensionAnalysis[];
  risks: string[];
  triggers: string[];
  invalidConditions: string[];
  checklist: string[];
  signals: Signal[];
  narrativePolicy?: string;
};

export type AnalysisSnapshot = {
  id: string;
  assetId: string;
  tradingDay: string;
  score: number | null;
  coveragePercent: number;
  trend: string;
  scoringVersion: string;
  source: string;
  createdAt: string;
  payload: AnalysisReport;
};

export type Task = {
  id: string;
  name: string;
  type: string;
  status: "idle" | "running" | "failed" | "done";
  schedule: string;
  channel: string;
};

export type RealtimeRefreshConfig = {
  enabled: boolean;
  scope: "watchlist" | "positions" | "all";
  intervalSeconds: number;
  tradingHours: string;
  tradingSessions?: Array<{ start: string; end: string }>;
  dataSources: string[];
  sourcePriority?: string[];
  retryTimes: number;
  cacheTtlSeconds: number;
  tradingDayOnly: boolean;
  refreshOnTradingDaysOnly?: boolean;
  alertOnRisk: boolean;
  updatedAt?: string;
  disclaimer?: string;
};

export type RefreshStatus = {
  enabled?: boolean;
  running: boolean;
  mode: "scheduled" | "manual" | "idle";
  scope?: RealtimeRefreshConfig["scope"];
  lastRunAt: string;
  nextRunAt: string;
  refreshedAssets: number;
  failedAssets: number;
  source: string;
  cached: boolean;
  message: string;
  inTradingSession?: boolean;
  sourcePriority?: string[];
  disclaimer?: string;
};

export type TaskLog = {
  id: string;
  taskId?: string;
  taskName: string;
  scope: string;
  status: "success" | "failed" | "running";
  startedAt: string;
  finishedAt?: string;
  durationMs: number;
  source: string;
  successCount: number;
  failureCount?: number;
  failedCount: number;
  failureReason?: string;
  message: string;
};

export type TaskLogPage = {
  rows: TaskLog[];
  total: number;
  page?: number;
  pageSize?: number;
};

export type ProviderSettings = {
  dataSources: Array<{ name: string; enabled: boolean; health: string; latency: string }>;
  models: Array<{ name: string; enabled: boolean; endpoint: string }>;
};

export type AIProviderConfig = {
  provider: "openai_compatible" | "deepseek_compatible" | "mimo_compatible" | "custom_compatible" | "ollama";
  baseUrl: string;
  model: string;
  enabled: boolean;
  apiKey?: string;
  clearApiKey?: boolean;
  apiKeyConfigured: boolean;
  updatedAt?: string;
};

export type AIProviderTestResult = {
  ok: boolean;
  provider: string;
  model: string;
  latencyMs: number;
  message: string;
};

export type DataSourceConfig = {
  id: "eastmoney" | "akshare" | "cninfo" | "tencent" | "tdx" | "yfinance" | "tushare";
  name: string;
  enabled: boolean;
  baseUrl: string;
  requiresApiKey: boolean;
  apiKey?: string;
  clearApiKey?: boolean;
  apiKeyConfigured: boolean;
  markets: string[];
  capabilities: string[];
  description: string;
  updatedAt?: string;
};

export type DataSourceTestResult = {
  id: string;
  name: string;
  ok: boolean;
  status: "ok" | "disabled" | "missing_key" | "error";
  latencyMs: number;
  message: string;
  checkedAt: string;
};

export type MCPProvider = {
  id: "westock_mcp" | "tdx_mcp";
  name: string;
  mcpUrl: string;
  oauthIssuer: string;
  scope: "read" | "mcp.read";
  enabled: boolean;
  connected: boolean;
  connectedAt?: string;
  tokenExpiresAt?: string;
  lastStatus: string;
  lastError?: string;
  capabilities: string[];
  readOnly: true;
  updatedAt: string;
};

export type MCPOAuthStartResult = {
  providerId: MCPProvider["id"];
  authorizationUrl: string;
  scope: string;
  expiresAt: string;
};

export type MCPTestResult = {
  providerId: MCPProvider["id"];
  ok: boolean;
  status: string;
  latencyMs: number;
  tools: string[];
  message: string;
  checkedAt: string;
};

export type CanonicalFact = {
  assetId: string;
  operation: string;
  key: string;
  value: string;
  dataTime?: string;
  conflict: boolean;
  sources: Array<{ provider: string; value: string; dataTime?: string; fetchedAt: string }>;
};

export type HoldingRiskAlert = {
  id: string;
  asset: Asset;
  level: "high" | "medium" | "opportunity" | "neutral";
  action: "清仓警戒" | "减仓观察" | "加仓观察" | "继续持有";
  price: number;
  changePercent: number;
  anomaly: string;
  basis: string[];
  trigger: string;
  invalidation: string;
  updatedAt: string;
};

export type HotRecommendation = {
  id: string;
  rank: number;
  asset: Asset;
  heatScore: number;
  changePercent: number;
  moneyFlow: number;
  reason: string;
  risk: string;
  action: "加入观察" | "等待回踩" | "只看不追" | "复核公告";
  tags: string[];
};

export type DailyResearchPublish = {
  asOf: string;
  publishTime: string;
  nextRun: string;
  status: "published" | "draft" | "failed";
  apiEndpoint: string;
  source: string;
  tradingDay: string;
  marketSummary: string;
  holdingSummaries: Array<{
    symbol: string;
    name: string;
    industry: string;
    action: string;
    summary: string;
    keyPoints: string[];
  }>;
  industryBriefs: Array<{
    industry: string;
    signal: string;
    direction: string;
    summary: string;
    risk: string;
    changePercent: number;
    inflow: number;
    inflowPercent: number;
    strength: number;
    leaderName?: string;
    leaderCode?: string;
    relatedHoldings: string[];
  }>;
  stockCandidates: Array<{
    rank: number;
    asset: Asset;
    score: number;
    action: string;
    reason: string;
    risk: string;
    industry: string;
    changePercent: number;
    tags: string[];
    source: string;
  }>;
  disclaimer: string;
};
