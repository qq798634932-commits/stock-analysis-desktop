# API Contract v0.1

前端和后端开发对话共同遵守本契约。当前后端已提供本地 HTTP API，默认地址为 `http://127.0.0.1:8765`；前端可继续保留本地 Mock 作为离线兜底。

## 通用返回

```ts
type ApiResult<T> = {
  data?: T
  error?: {
    code: string
    message: string
    detail?: string
    source?: string
    retryable: boolean
  }
}
```

所有行情、指标、信号、报告必须包含：

- `source`
- `fetchedAt`
- `tradingDay`
- `cached`
- `cacheExpireAt`

## 核心接口

```ts
SearchAssets(keyword: string, market?: string): Asset[]
GetWatchlists(): WatchlistGroup[]
SaveWatchlistItem(assetId: string, groupId: string): WatchlistItem
RemoveWatchlistItem(assetId: string): boolean

GetPortfolio(): PortfolioSummary
SavePosition(position: Position): Position
RemovePosition(assetId: string): boolean
ClearPortfolioPositions(): PortfolioClearResult
PreviewImport(request: ImportRequest): ImportPreview
CommitImport(request: ImportRequest): ImportResult
PreviewBrokerReconciliation(request: ReconciliationRequest): ReconciliationReport
CreateDatabaseBackup(): BackupResult
ClearDemoData(createBackup?: boolean): DemoDataClearResult
GetTransactions(assetId?: string): Transaction[]
SaveTransaction(transaction: TransactionInput): Transaction
UpdateTransaction(transaction: Transaction): Transaction
RemoveTransaction(transactionId: string): boolean
GetCorporateActions(assetId?: string): CorporateAction[]
SaveCorporateAction(action: CorporateActionInput): CorporateAction
UpdateCorporateAction(action: CorporateAction): CorporateAction
RemoveCorporateAction(actionId: string): boolean
GetDividendTaxRules(): DividendTaxRule[]
SaveDividendTaxRule(rule: DividendTaxRule): DividendTaxRule
RemoveDividendTaxRule(ruleId: string): boolean
GetAccountTransfers(assetId?: string): AccountTransfer[]
SaveAccountTransfer(transfer: AccountTransferInput): AccountTransfer
UpdateAccountTransfer(transfer: AccountTransfer): AccountTransfer
RemoveAccountTransfer(transferId: string): boolean

GetMarketSnapshot(market: Market): MarketSnapshot
RefreshMarketSnapshot(market: Market): MarketSnapshot
GetQuote(assetId: string): Quote
GetQuotes(assetIds: string[]): QuoteBatchResult
GetKLines(assetId: string, period: Period, start?: string, end?: string): KLine[]
GetIndicators(assetId: string, period: Period, indicators: string[]): IndicatorValue[]
GetSignals(assetId: string, period: Period): Signal[]
GetHoldingRiskAlerts(): HoldingRiskAlert[]
GetHotRecommendations(market: Market): HotRecommendation[]

RunBacktest(strategyConfig: StrategyConfig): BacktestRun
AnalyzeStock(assetId: string, options?: AnalyzeOptions): AnalysisReport
GetStockEvidence(assetId: string, force?: boolean): StockEvidenceContext
AnalyzePortfolio(options?: AnalyzeOptions): PortfolioAnalysisReport
GetResearchItems(assetId: string): ResearchItem[]
GetDailyResearchPublish(market: Market): DailyResearchPublish

基金约定：

- 场外基金 `Asset.market="基金"`、`exchange="FUND"`、`id="{code}.FUND"`。
- 同代码场内 LOF/ETF 使用交易所后缀，与场外基金互不覆盖。
- 基金 `Quote.price` 优先为公开盘中估值，接口不可用时退到最新公布单位净值；`source` 明确标记 `eastmoney_fund_estimate` 或 `eastmoney_fund_nav`。
- 基金 KLine 由真实每日单位净值构成；日内无真实 OHLC 和成交量，`open/high/low` 为相邻净值的派生显示，`volume/amount=0`，`source=eastmoney_fund_nav_derived`。
- 场外基金仅支持日线、周线、月线；盘中估值不是最终净值。

CreateAlertRule(rule: AlertRule): AlertRule
GetAlertRules(assetId?: string): AlertRule[]
RemoveAlertRule(ruleId: string): boolean
GetTasks(): Task[]
RunTask(taskId: string): TaskRun
GetRealtimeRefreshConfig(): RealtimeRefreshConfig
SaveRealtimeRefreshConfig(config: RealtimeRefreshConfig): RealtimeRefreshConfig
GetRefreshStatus(): RefreshStatus
RunRefreshNow(scope: "watchlist" | "positions" | "all"): TaskRun
GetTaskLogs(query?: TaskLogQuery): TaskLogPage
ExportReport(reportId: string, format: "markdown" | "html" | "pdf"): ExportResult
```

## HTTP 映射

```text
SearchAssets              GET    /api/assets/search?keyword=&market=
GetWatchlists             GET    /api/watchlists
SaveWatchlistItem          POST   /api/watchlists/items
RemoveWatchlistItem        DELETE /api/watchlists/items?assetId=
GetPortfolio              GET    /api/portfolio
SavePosition              POST   /api/positions
RemovePosition            DELETE /api/positions?assetId=
ClearPortfolioPositions    POST   /api/positions/clear
PreviewImport             POST   /api/imports/preview
CommitImport              POST   /api/imports/commit
PreviewBrokerReconciliation POST /api/reconciliation/preview
CreateDatabaseBackup      POST   /api/data/backups
ClearDemoData             POST   /api/data/demo/clear
ImportPositions           POST   /api/positions/import (兼容旧入口，等同 CommitImport)
GetTransactions           GET    /api/transactions?assetId=
SaveTransaction           POST   /api/transactions
UpdateTransaction         PUT    /api/transactions
RemoveTransaction         DELETE /api/transactions?id=
GetCorporateActions       GET    /api/corporate-actions?assetId=
SaveCorporateAction       POST   /api/corporate-actions
UpdateCorporateAction     PUT    /api/corporate-actions
RemoveCorporateAction     DELETE /api/corporate-actions?id=
GetDividendTaxRules       GET    /api/dividend-tax-rules
SaveDividendTaxRule       POST   /api/dividend-tax-rules
RemoveDividendTaxRule     DELETE /api/dividend-tax-rules?id=
GetAccountTransfers       GET    /api/account-transfers?assetId=
SaveAccountTransfer       POST   /api/account-transfers
UpdateAccountTransfer     PUT    /api/account-transfers
RemoveAccountTransfer     DELETE /api/account-transfers?id=
GetMarketSnapshot         GET    /api/market/snapshot?market=
RefreshMarketSnapshot     POST   /api/market/snapshot/refresh
GetQuote                  GET    /api/quotes?assetId=
GetQuotes                 POST   /api/quotes/batch { assetIds: string[] }
GetKLines                 GET    /api/klines?assetId=&period=&start=&end=
SyncMarketCatalog         POST   /api/market/catalog/sync
GetIndicators             GET    /api/indicators?assetId=&period=&indicators=MA,MACD,RSI
GetSignals                GET    /api/signals?assetId=&period=
GetHoldingRiskAlerts      GET    /api/holding-risk-alerts
GetHotRecommendations     GET    /api/hot-recommendations?market=
RunBacktest               GET    /api/backtests?assetId=&strategy=
AnalyzeStock              GET    /api/reports/stock?assetId=
GetStockEvidence          GET    /api/analysis/evidence?assetId=&refresh=0|1
GetAnalysisSnapshots      GET    /api/analysis/snapshots?assetId=&limit=
AnalyzePortfolio          GET    /api/reports/portfolio
GetResearchItems          GET    /api/research?assetId=
GetDailyResearchPublish   GET    /api/research/daily?market=
CreateAlertRule           POST   /api/alerts
GetAlertRules             GET    /api/alerts?assetId=
RemoveAlertRule           DELETE /api/alerts?id=
GetTasks                  GET    /api/tasks
RunTask                   POST   /api/tasks/run
GetRealtimeRefreshConfig  GET    /api/realtime-refresh/config
SaveRealtimeRefreshConfig POST   /api/realtime-refresh/config
GetRefreshStatus          GET    /api/realtime-refresh/status
RunRefreshNow             POST   /api/realtime-refresh/run
GetTaskLogs               GET    /api/task-logs?page=&pageSize=&taskId=&status=
ExportReport              GET    /api/reports/export?assetId=&format=markdown
```

## CSV 导入契约

CSV 在前端本地解析后传入结构化行，不将文件路径或二进制交给后端。支持 UTF-8 CSV、引号包裹字段和英文/中文列头映射。

```ts
type ImportRequest = {
  kind: "positions" | "transactions" | "corporate_actions"
  sourceName?: string
  rows: Array<Record<string, string>>
  createBackup?: boolean
  clearDemoData?: boolean
}

type ImportIssue = { row: number; field: string; message: string; value?: string }
type ImportPreview = {
  kind: "positions" | "transactions" | "corporate_actions"
  total: number
  valid: number
  invalid: number
  columns: string[]
  sample: ImportRow[]
  errors: ImportIssue[]
  ready: boolean
  updatedAt: string
}
type ImportResult = {
  importId?: string
  kind: "positions" | "transactions" | "corporate_actions"
  total: number
  imported: number
  skipped: number
  errors: ImportIssue[]
  backup?: { path: string; createdAt: string; sizeBytes: number }
  demoDataCleared: boolean
}
```

- 持仓必填：`code`、`quantity`、`cost`；可选：`name`、`market`、`exchange`、`account`、`stopLoss`、`takeProfit`。
- 交易必填：`code`、`side`、`date`、`price`、`quantity`；可选：`name`、`market`、`exchange`、`fee`、`account`。
- 公司行为必填：`code`、`type`、`date`；现金分红还需要 `cashPerShare`，拆并股还需要 `splitRatio`。可选：`name`、`market`、`exchange`、`taxAmount`、`note`。`type` 支持 `dividend`/`现金分红` 与 `split`/`拆股` 等中英文别名。
- 预览或提交出现任一校验错误时，前端不得允许写入；后端也会再次校验。
- 提交使用单一 SQLite 事务。交易流水按日期与原 CSV 行号排序；任何卖出数量不足等错误都会回滚整批写入，并按 CSV 行号返回错误报告。
- `clearDemoData=true` 会在同一导入事务内清理预置演示资产及关联数据，且写入设置标记，后续启动不会重新 seed 演示数据。该操作强制先创建 SQLite 备份。

## 交易账本规则

- 交易记录允许编辑日期、方向、成交价格、数量和手续费；暂不允许在编辑时变更标的，避免把一笔历史交易悄悄移入另一份账本。
- 更新或删除交易后，后端从该标的的 `position_bases` 期初持仓开始，按日期和交易 ID 重放全部流水，重新写入 `positions` 的数量和平均成本。
- 若编辑后任一卖出发生在可用持仓之前，整个操作会回滚，已有交易与持仓保持不变。
- 直接录入、且当时没有交易流水的持仓会成为该标的期初持仓；已有历史账本的期初余额需要在导入或录入时人工核对。

## 公司行为与收益规则

- `CorporateAction.type` 支持 `dividend` 与 `split`。现金分红按生效日各账户持股分摊总税额后计入 `totalDividendIncome`，保证多账户合计只扣除一次税费；税费必须由用户按实际到账信息录入。
- 拆股/合股以 `splitRatio` 调整持仓数量与平均成本。例如 `10 转 5` 填写 `1.5`；合股可填写小于 1 的比例。
- 卖出已实现盈亏按加权平均成本计算：`成交价 * 数量 - 手续费 - 当时平均成本 * 数量`，汇总为 `totalRealizedPnl`。
- 公司行为可新增、编辑、删除；与交易一样会在同一 SQLite 事务中重放账本。编辑时不能变更标的。
- `GetPortfolio` 新增 `totalRealizedPnl`、`totalDividendIncome`、`totalReturn`、`industryExposure` 与 `accountExposure`，同一标的可在多个账户独立分仓。

## 多账户账本规则

- 持仓与交易均绑定账户；同一股票可在多个账户独立持有，卖出收益按交易所属账户计算。
- 账户转仓不计入卖出收益。未手动指定成本时，系统读取转仓日之前转出账户的历史账面成本，并将数量、成本和转仓手续费带入转入账户。
- 转仓、交易或公司行为发生变更后，系统会重放该标的所有账户账本，再写回聚合持仓与账户暴露。
- 公司行为支持手动维护与 CSV 导入。`taxMode="manual"` 保留手工税额；`taxMode="auto"` 按市场、有效期匹配启用中的税率模板，并将规则和税率固化在该分红事件中。

```ts
type DividendTaxRule = {
  id: string; name: string; market: "全部" | Market; rate: number // 0 至 1
  effectiveFrom?: string; effectiveTo?: string; enabled: boolean
}
```

- 不预置税率。未匹配模板的自动分红税额为 0，用户应按实际持有期限和到账规则维护模板。

## 券商账单对账契约

```ts
type ReconciliationRequest = { sourceName?: string; rows: Array<Record<string, string>> }
type ReconciliationReport = {
  total: number; valid: number; matched: number
  missingLocal: number; missingBroker: number; differences: number
  errors: ImportIssue[]
  records: Array<{ status: "matched" | "missing_local" | "missing_broker" | "difference"; differences?: string[] }>
  updatedAt: string
}
```

- 券商账单使用与交易 CSV 相同的字段映射，但只读，不写入 SQLite。
- 对账按账单中的标的和日期范围比较本地交易；精确匹配成交方向、日期、数量、价格、手续费和可选账户。
- 输出“本地缺失”“账单缺失”“字段差异”三类记录，用户确认后再通过交易导入或编辑修正账本。

## 最小数据模型

```ts
type Asset = {
  id: string
  code: string
  name: string
  market: "A股" | "港股" | "美股" | "ETF" | "基金"
  exchange: string
  industry?: string
  pinyin?: string
}

type Quote = {
  assetId: string
  price: number
  change: number
  changePercent: number
  high: number
  low: number
  amount: number
  turnover?: number
  pe?: number
  pb?: number
  source: string
  fetchedAt: string
  tradingDay: string
  cached: boolean
  cacheExpireAt: string
}

type KLine = {
  assetId: string
  date: string
  open: number
  high: number
  low: number
  close: number
  volume: number
  amount: number
  source: string
  fetchedAt: string
  tradingDay: string
  cached: boolean
  cacheExpireAt: string
}

type Position = {
  assetId: string
  quantity: number
  cost: number
  account: string
  stopLoss?: number
  takeProfit?: number
}

type TransactionInput = {
  assetId: string
  side: "buy" | "sell"
  date: string             // YYYY-MM-DD
  price: number
  quantity: number
  fee: number
}

type Transaction = TransactionInput & {
  id: string
}

type CorporateActionInput = {
  assetId: string
  type: "dividend" | "split"
  date: string
  cashPerShare: number // dividend required
  taxAmount: number    // dividend optional, total amount
  splitRatio: number   // split required
  note?: string
}

type CorporateAction = CorporateActionInput & { id: string }

type AccountTransferInput = {
  assetId: string
  fromAccount: string
  toAccount: string
  date: string
  quantity: number
  cost?: number // 留空时由后端取转出账户账面成本
  fee: number
  note?: string
}

type AccountTransfer = AccountTransferInput & { id: string; cost: number }

type AlertRule = {
  id: string
  assetId: string
  ruleType: "price_above" | "price_below" | "change_percent" | "volume_change"
  threshold: number
  enabled: boolean
}

type Signal = {
  signal_type: string
  direction: "watch_buy" | "watch_sell" | "risk" | "risk_control" | "neutral"
  strength: number
  reason: string
  trigger_price: number
  invalid_price: number
  created_at: string
  data_timestamp: string
}

type TradingSession = {
  start: string
  end: string
}

type RealtimeRefreshConfig = {
  enabled: boolean
  scope: "watchlist" | "positions" | "all"
  intervalSeconds: number
  tradingHours: string
  tradingSessions: TradingSession[]
  dataSources: string[]        // UI 兼容字段，例如 ["EastMoney", "本地缓存"]
  sourcePriority: string[]     // 后端执行字段，例如 ["eastmoney", "cache"]
  retryTimes: number
  cacheTtlSeconds: number
  tradingDayOnly: boolean
  refreshOnTradingDaysOnly: boolean
  alertOnRisk: boolean
  updatedAt: string
  disclaimer: "仅供研究，不构成投资建议"
}

type RefreshStatus = {
  enabled: boolean
  running: boolean
  mode: "scheduled" | "manual" | "idle"
  scope: "watchlist" | "positions" | "all"
  lastRunAt: string
  nextRunAt: string
  refreshedAssets: number
  failedAssets: number
  source: string
  cached: boolean
  message: string
  inTradingSession: boolean
  sourcePriority: string[]
  disclaimer: "仅供研究，不构成投资建议"
}

type DataSourceConfig = {
  id: "eastmoney" | "akshare" | "cninfo" | "tencent" | "tdx" | "yfinance" | "tushare"
  name: string
  enabled: boolean
  baseUrl: string
  requiresApiKey: boolean
  apiKeyConfigured: boolean
  markets: string[]
  capabilities: string[]
  description: string
  // apiKey / clearApiKey are write-only. Plaintext keys are stored only in macOS Keychain.
}

type DataSourceTestResult = {
  id: string
  name: string
  ok: boolean
  status: "ok" | "disabled" | "missing_key" | "error"
  latencyMs: number
  message: string
  checkedAt: string
}

type TaskRun = {
  id: string
  taskId: string
  taskName?: string
  scope?: string
  status: "success" | "failed" | "running"
  startedAt: string
  finishedAt?: string
  message: string
  durationMs: number
  source?: string
  successCount: number
  failureCount: number
  failedCount: number       // 前端兼容字段，同 failureCount
  failureReason?: string
}

type TaskLogQuery = {
  page?: number
  pageSize?: number
  taskId?: string
  status?: string
}

type TaskLogPage = {
  rows: TaskRun[]
  total: number
  page: number
  pageSize: number
}
```

## 实时刷新第一阶段说明

- `GET /api/data-sources` 读取本机数据源配置与能力说明；不会返回 API Key 明文。
- `PUT /api/data-sources` 保存来源开关、Base URL 和写入型 API Key / Token。Key 仅进入 macOS Keychain，SQLite 只保存非敏感配置。
- `POST /api/data-sources/test`，body 为 `{ "id": "eastmoney" }`，执行一次真实连通性与数据抓取验证，返回 `DataSourceTestResult`。
- 报价来源：EastMoney 的 `ulist` 批量接口一次刷新 A股/ETF 组合；Yahoo Finance 负责已启用的美股/港股公开报价。批量请求返回 `quotes` 和逐标的 `errors`，不生成合成报价。
- K线来源：EastMoney -> 腾讯财经 -> 通达信；每根 K线的 `source` 记录实际成功来源。三者失败时仅返回已有真实缓存，否则返回错误。
- 个股资金流：优先使用 EastMoney；若请求失败且用户已启用本机 AKTools，则调用 `/api/public/stock_individual_fund_flow` 作为 AKShare 备用。返回证据必须记录实际成功来源。
- 证券主数据：`POST /api/market/catalog/sync` 或任务 `task-market-catalog` 同步 A股/ETF 目录至 SQLite。同步成功后搜索不再按关键字频繁请求公网。
- Tushare：不在 `RealtimeRefreshConfig` 中参与盘中报价；`task-tushare-eod` 仅允许交易日 15:30 后同步日线，财务、复权因子和交易日历保留为收盘后同步职责。
- 证据同步：任务 `task-analysis-evidence` 只读取 SQLite 中自选与持仓的 A 股标的；当前查看股票由 `GetStockEvidence` 按需同步。不得使用 `all` 范围逐股抓取证据。
- 本地缓存是保护机制，不是外部数据源；外部来源不可用时必须显示缓存状态和失败原因，不能伪装为实时数据或生成 fallback 行情。
- `RunRefreshNow` 会刷新目标范围 Quote，并重新计算市场快照、持仓风险提示、热股推荐；日志写入 `task_runs`。
- 自动 scheduler 只做本地后台刷新，不做交易、不推送真实通知。

## 用户数据写入规则

- Local API 在线时，自选、持仓、交易新增/编辑/删除、预警、导入、备份和演示数据清理失败必须向前端返回错误，不允许静默写入 Mock 后仍提示成功。
- 后端完全不可用或用户明确选择 Mock 模式时，前端可使用会话级 Mock 数据完成演示，但必须显示 `Mock fallback`。
- 录入买入交易会按原持仓和本次费用重算平均成本；卖出只减少数量，全部卖出会清空持仓，卖出数量不得超过当前持仓。
- 直接编辑持仓用于初始化和校正；日常流水优先使用交易记录。

## 分析报告输出

```ts
type EvidenceStatus =
  | "available"
  | "confirmed_empty"
  | "unavailable"
  | "failed"
  | "stale"

type EvidenceItem = {
  id: string
  dimension: "技术面" | "基本面" | "资金面" | "消息面"
  label: string
  rawValue: unknown
  value: string
  unit: string
  direction: "positive" | "neutral" | "negative"
  source: string
  sourceUrl: string
  dataTime: string
  reportPeriod: string
  tradingDay: string
  fetchedAt: string
  judgmentRule: string
  qualityStatus: "valid" | "missing" | "missing_time" | "insufficient_history" | "unverified" | "informational"
  scoreContribution: number | null
  evidenceGroup?: string
  sourceLevel?: "official_announcement" | "statutory_disclosure" | "authoritative_financial_media" | "ordinary_news"
  factStatus?: "confirmed_fact" | "unaudited_forecast" | "media_summary" | "unverified"
  mergedSourceCount?: number
  cached: boolean
  eventType?: string
  relevance?: number
  dedupKey?: string
}

type DimensionAnalysis = {
  name: "技术面" | "基本面" | "资金面" | "消息面"
  status: EvidenceStatus
  conclusion: string
  evidence: EvidenceItem[]
  sources: string[]
  dataTime: string
  cached: boolean
  error?: string
  methodology?: string
  qualityStatus: string
  evidenceConfidence: number
}

type DimensionScoreBreakdown = {
  name: "技术面" | "基本面" | "资金面" | "消息面"
  status: EvidenceStatus
  rawScore: number | null
  weight: number
  normalizedWeight: number | null
  contribution: number | null
  positiveEvidenceIds: string[]
  negativeEvidenceIds: string[]
  neutralEvidenceIds: string[]
  evidenceContributions: Array<{ evidenceId: string; contribution: number }>
  evidenceConfidence: number | null
  notScoredReason: string
}

type ScoreBreakdown = {
  scoringVersion: "stock-analysis-evidence-v1"
  overallScore: number | null
  scoreAllowed: boolean
  availableWeight: number
  dimensions: DimensionScoreBreakdown[]
  methodology: string
}

type OverallAnalysisPoint = {
  dimension: "技术面" | "基本面" | "资金面" | "消息面"
  text: string
  evidenceIds: string[]
}

type OverallAnalysis = {
  stance: "偏积极观察" | "中性偏积极" | "中性等待" | "谨慎观察" | "数据不足"
  conclusion: string
  investmentJudgment: string
  dimensionViews: Array<{
    name: "技术面" | "基本面" | "资金面" | "消息面"
    status: EvidenceStatus
    score: number | null
    signal: "偏强" | "中性偏强" | "中性" | "中性偏弱" | "偏弱" | "数据不足"
    conclusion: string
  }>
  supportingPoints: OverallAnalysisPoint[]
  riskPoints: OverallAnalysisPoint[]
  methodology: string
}

type AnalysisCoverage = {
  coveredDimensions: number
  totalDimensions: number
  percent: number
  missingDimensions: string[]
  scoreAllowed: boolean
}

type StockEvidenceContext = {
  assetId: string
  dimensions: DimensionAnalysis[]
  coverage: AnalysisCoverage
  fetchedAt: string
}

type AnalysisReport = {
  assetId: string
  title: string
  score: number | null
  scoringVersion: "stock-analysis-evidence-v1"
  scoreBreakdown: ScoreBreakdown
  overallAnalysis: OverallAnalysis
  trend: "强势" | "震荡" | "弱势" | "数据不足"
  confidence: number
  evidenceConfidence: number
  coverage: AnalysisCoverage
  dataTimestamp: string
  sections: DimensionAnalysis[]
  risks: string[]
  triggers: string[]
  invalidConditions: string[]
  checklist: string[]
  signals: Signal[]
  narrativePolicy: string
}

type AnalysisSnapshot = {
  id: string
  assetId: string
  tradingDay: string
  score: number | null
  coveragePercent: number
  trend: string
  scoringVersion: string
  source: string
  createdAt: string
  payload: AnalysisReport
}
```

证据状态约束：

- `available`：数据源成功返回了可用于判断的证据。
- `confirmed_empty`：相关数据源均查询成功，并明确确认查询窗口内无事件；只适用于消息面等可验证空结果。
- `unavailable`：当前市场或资产类型尚未接入该维度，不等于确认无事件。
- `failed`：数据源请求失败且没有可用真实缓存。
- `stale`：本次刷新失败，返回最近一次已过期的真实缓存；不计入覆盖率。
- 技术面、基本面、资金面、消息面按四个维度计算覆盖率。覆盖率低于 `60%` 时 `score=null`，禁止生成综合评分。
- `score` 与 `scoreBreakdown.overallScore` 是同一个四维综合评分；界面圆环不得再把它标记为单独的趋势分。
- `overallAnalysis` 必须由四维评分、有效权重、证据 ID、触发条件和失效条件生成，包含跨维度总结、支持因素、风险因素与投资观察判断。
- AI 模型只允许总结 `sections[].evidence`，不得自行补写行情、财务、资金流、公告或新闻事实。
- 低成本证据只对当前查看股票按需刷新；任务只允许处理自选和持仓。基本面缓存 24 小时，资金流、公告和新闻缓存 30 分钟。
- `GetStockEvidence` 返回的是进入分析侧车前的基本面、资金面、消息面三项上游覆盖；`AnalysisReport.coverage` 才是加入技术面后的最终四维评分覆盖率。
- 行业模板判定为不适用、或数据源缺失的指标保持 `null`，不得转换为 `0`；综合分只在覆盖率达到 `60%` 后按可用维度权重归一化。
- 新闻证据返回 `eventType`、`relevance`、`dedupKey`；公告固定为高相关，新闻低于相关性阈值时不进入结论。
- 每次成功生成单股报告后写入同交易日同评分版本的每日快照；`score=null` 原样持久化，不得写成 `0`。
- `stock-analysis-evidence-v1` 的四维基础权重固定为各 `25%`；质量不合格维度为 `null`，达到覆盖门槛后仅对有效维度等权归一化。
- 维度原始分固定按 `50 + Σ evidence.scoreContribution` 反算；综合分固定等于各维度 `contribution` 之和。
- 技术面只返回 `trend`、`momentum`、`volume_price`、`risk_position` 四组评分证据，相关指标不得跨组重复扣分；RSI 超卖只作为趋势风险与修复观察条件。
- 基本面按成长、盈利质量、现金流、资产负债和估值分组；必查营业收入、归母净利润、扣非净利润、经营活动现金流、ROE、毛利率和资产负债率。缺失保持 `null`，无一致预期证据时禁止输出“超预期”。
- 资金面必须有明确 `tradingDay` 且具备连续 3/5/10 日窗口方可评分；只有单日或时间缺失时 `qualityStatus` 不合格，分数为 `null`。
- 消息来源优先级固定为官方公告、法定披露、权威财经媒体、普通新闻；公告和转载按事件键合并，只计一次。未读取公告正文时不得判断方向。
- `tradingDay` 必须来自上游行情时间、K 线日期或明确交易日字段，不得用请求当天代替；`fetchedAt` 只表示抓取时间。
- 方向敏感法定公告必须在读取正文成功后才能产生 `scoreContribution`；正文读取失败时 `factStatus=unverified`、贡献为 `null`。
- 事件类型以标题为主、正文为辅；报告期别名统一为 `一季度/半年度/三季度/年度`，其中“上半年、半年报、中报”均归一为“半年度”。
- `overallScore` 使用未舍入有效权重计算；展示层各维 `contribution` 必须经尾差校准，逐项求和严格等于 `overallScore`。
- MCP 资金请求必须对单证券传递 `start/end`，返回值按明确交易日去重后才可生成3/5/10日连续资金证据。
- MCP 资金历史窗口固定为45、90、180个自然日：首次45天请求成功但不足10个明确交易日时扩到90天，仍不足再扩到180天；45天已满足时不得追加请求。
- 连接、授权或传输失败不触发扩窗；后续扩窗失败时只能保留上一次成功取得的真实证据并禁评，不得生成或补齐缺失交易日。
- 180天后仍不足10个明确交易日时，资金维度必须保持 `qualityStatus=insufficient_history`、`score=null`；没有带日期逐日明细也属于该边界。
- `MainNetFlow5D/10D` 等上游汇总字段不能替代逐日序列；只有汇总时证据标记为 `summary_only`，资金维度 `qualityStatus=insufficient_history`、分数为 `null`。
- 当资金维度 `status=available` 且 `qualityStatus=insufficient_history` 时，界面固定显示“已连接，历史证据不足”，不得显示“数据源连接失败”。
- `MainInflowCircRate` 不属于净流入占成交额比例；比例必须由同交易日主力净额与可追溯成交额原值反算。

## 金融 MCP Provider v1

```text
GetMCPProviders          GET    /api/mcp/providers
StartMCPOAuth            POST   /api/mcp/oauth/start { providerId }
CompleteMCPOAuth         GET    /api/mcp/oauth/callback?state=&code=
TestMCP                  POST   /api/mcp/test { providerId }
DisconnectMCP            POST   /api/mcp/disconnect { providerId }
QueryMCP                 POST   /api/mcp/query { operation, assetId?, assetIds?, keyword?, period?, start?, end? }
GetMCPFacts              GET    /api/mcp/facts?assetId=&operation=
```

`operation` 只允许 `search`、`quotes`、`kline`、`fundamentals`、`money_flow`、`news`、`announcements`。

- 传输固定为 Streamable HTTP，同时兼容 JSON 与 SSE 响应。
- OAuth 使用授权码、PKCE S256 和动态客户端注册；腾讯只申请 `read`，通达信只申请 `mcp.read`。
- macOS 发布版对通达信使用应用内独立授权窗口。通达信授权页返回 WorkBuddy 自定义协议时，原生壳只提取 `code/state` 并转交当前本机 `/api/mcp/oauth/callback`，成功后自动刷新 Provider 状态；不会把授权结果发送给其他应用。
- Token、refresh token 和可能返回的 client secret 只存 macOS 钥匙串。
- 后端不提供任意 MCP 工具调用接口。远端写自选、写提醒和模拟交易工具即使存在也不可调用。
- 除搜索外，只允许自选、持仓或当前查看证券。批量请求包含范围外证券时整体拒绝。
- MCP 失败时先读 MCP 真实缓存，再读现有 Quote/KLine/证据/研究缓存；无缓存返回结构化错误，不生成模拟数据。
- 标准事实按证券、操作和事实键去重；来源值冲突时 `conflict=true`，保留全部来源而不静默覆盖。
