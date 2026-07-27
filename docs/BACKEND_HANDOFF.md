# 后端与分析引擎开发对话交接说明

开始前必须先读取：

```text
docs/SHARED_WORK_CONTEXT.md
```

该文件是前端与后端两个开发对话统一获取的当前工作内容。本文件只补充后端与分析引擎侧执行细节。

## 目标

当前 Go + SQLite + Python 分析侧车和第一轮用户数据 CRUD 已完成。下一阶段优先实现个人持仓/交易导入、账本完整性和演示数据清理，再扩展外部数据源与 LLM Agent。

## 金融 MCP Provider v1

- `internal/backend/mcp_provider.go`：OAuth 发现、PKCE、动态注册、令牌刷新、Streamable HTTP、只读白名单、缓存和标准事实。
- `internal/backend/mcp_market_adapter.go`：腾讯自选股/通达信工具映射及 Asset、Quote、KLine、EvidenceItem、ResearchItem 归一化。
- `migrations/014_financial_mcp_provider_v1.sql`：Provider 状态、OAuth 会话、响应缓存、标准事实和来源冲突表。
- 不得增加通用 `CallTool(name,args)` API；新增能力必须先进入只读操作白名单、固定工具映射和证券范围校验。

## 推荐架构

```text
desktop shell: Wails v2
backend: Go
database: SQLite
analysis sidecar: Python FastAPI 或本地 Python 子进程
cache: SQLite 起步，后续加入 Parquet / DuckDB
model adapter: OpenAI-compatible API + Ollama / LM Studio
```

## Go 模块

```text
internal/
  api/              # Wails 绑定方法
  store/            # SQLite repository
  marketdata/       # 数据源适配
  portfolio/        # 自选、持仓、交易、成本
  scheduler/        # 任务调度
  alerting/         # 价格、涨跌幅、放量、新闻预警
  reports/          # Markdown/HTML/PDF 导出
  agent/            # AI 助手工具调用
```

## Python 模块

```text
analysis/
  indicators.py     # MA/EMA/MACD/RSI/KDJ/BOLL/ATR/ADX/CCI/OBV/VWAP
  signals.py        # 信号生成
  backtest.py       # 均线/MACD/ATR/RSI 回测
  factors.py        # IC/RankIC/分层收益
  report_builder.py # 结构化 AI 报告输入
```

## 第一阶段必须实现

- SQLite schema：Asset、Quote、KLine、WatchlistGroup、WatchlistItem、Position、Transaction、AlertRule、Signal、BacktestRun、AnalysisReport、Task。
- 数据源：至少接入一个 A 股历史 K 线数据源；失败时返回统一错误结构。
- 指标：MA、EMA、MACD、RSI、KDJ、BOLL、ATR、ADX、CCI、OBV、VWAP。
- 信号：均线金叉/死叉、MACD 金叉/死叉、RSI 超买/超卖、BOLL 突破/跌破、ATR 止损、放量突破。
- 回测：均线、MACD、ATR 止损三种策略，包含手续费、滑点、收益曲线、最大回撤、胜率、盈亏比。
- 报告：单股报告、组合报告、Markdown 导出。

## 当前后端落地状态

已新增 Go + SQLite + Python 分析侧车实现：

```text
cmd/backend/main.go          # 本地 HTTP API 入口，后续可平移为 Wails 绑定
internal/backend/backend.go  # SQLite migration/CRUD/cache、EastMoney、API handler、sidecar client
migrations/001_init.sql      # 第一阶段 schema
migrations/002_realtime_refresh.sql # 实时刷新配置和任务日志扩展
analysis/sidecar.py          # 指标、信号、回测、单股/组合报告、Markdown 导出
scripts/migrate_db.sh        # SQLite migration runner
scripts/backend_dev.sh       # 本地 API 服务
internal/backend/realtime_refresh_test.go # 实时刷新 API 集成测试
internal/backend/usability_loop_test.go # 持仓、交易和预警闭环集成测试
```

默认后端地址：

```text
http://127.0.0.1:8765
```

已覆盖：

- `SearchAssets`
- `GetWatchlists`
- `SaveWatchlistItem`
- `RemoveWatchlistItem`
- `GetPortfolio`
- `SavePosition`
- `RemovePosition`
- `ImportPositions` 占位返回
- `GetTransactions`
- `SaveTransaction`
- `GetMarketSnapshot`
- `GetQuote`
- `GetKLines`
- `GetIndicators`
- `GetSignals`
- `GetHoldingRiskAlerts`
- `GetHotRecommendations`
- `RunBacktest`
- `AnalyzeStock`
- `AnalyzePortfolio`
- `GetResearchItems`
- `CreateAlertRule`
- `GetAlertRules`
- `RemoveAlertRule`
- `GetTasks`
- `RunTask`
- `GetRealtimeRefreshConfig`
- `SaveRealtimeRefreshConfig`
- `GetRefreshStatus`
- `RunRefreshNow`
- `GetTaskLogs`
- `ExportReport`

数据链路：

```text
SQLite seed/cache -> EastMoney A股报价/K线优先 -> fallback 保底 -> Python sidecar 分析
```

实时刷新链路：

```text
SQLite realtime_refresh_config -> scheduler ticker -> RunRefreshNow(scope)
  -> Quote refresh(EastMoney/cache/fallback)
  -> market snapshot / holding risk alerts / hot recommendations
  -> task_runs log
```

说明：AkShare、Tushare、YFinance、OpenBB 目前是 source priority 配置占位；第一阶段实际执行 `eastmoney`、`cache`、`fallback`。

已验证：

```bash
npm run check:backend
npm run db:migrate
```

并完成本地接口烟测：`/health`、资产搜索、K线、指标、信号、回测、单股报告、组合报告。
新增 `TestRealtimeRefreshAPI` 使用 `httptest` 覆盖 `/api/realtime-refresh/config`、`/api/realtime-refresh/run`、`/api/realtime-refresh/status`、`/api/task-logs`。
新增 `TestPortfolioTransactionAndAlertLoop` 覆盖建仓、买入、卖出、预警新增/删除和清仓。

## 分析约束

- 不输出确定性投资话术。
- 每个结论必须有证据字段。
- 每个操作观察必须有触发条件与失效条件。
- 所有报告必须显示数据时间戳和数据源。
- AI 必须先使用工具取数，再生成回答。
- 单股基本面、资金流、公告和新闻先写成结构化证据；AI 只能总结这些证据。
- 个股资金流优先 EastMoney，可选本机 AKShare/AKTools 备用；任务同步范围只允许自选和持仓，当前查看股票按需刷新。

## 验收

- 前端切换到真实 API 后无需改页面结构。
- 数据源异常不会导致应用崩溃。
- 至少一个市场能完成搜索、K线、指标、信号、回测、单股报告、组合报告。
- 所有接口符合 `docs/API_CONTRACT.md`。
