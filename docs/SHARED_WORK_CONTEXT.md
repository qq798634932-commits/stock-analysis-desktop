# 两个开发对话统一工作内容

更新时间：2026-07-18

本文件是前端开发对话、后端开发对话和 PRD 复核对话共同读取的统一上下文。后续任何对话开始工作前，先读取本文件，再读取对应交接文档：

- 前端对话：`docs/FRONTEND_HANDOFF.md`
- 后端对话：`docs/BACKEND_HANDOFF.md`
- 共同接口：`docs/API_CONTRACT.md`
- 当前完成度：`docs/PRD_STATUS.md`

## 1. 当前项目位置

```text
stock-analysis-desktop
```

当前项目是 clean-room 独立实现，不复制、不依赖 `go-stock` 源码、资源、原始文案、VIP/付费逻辑。可以借鉴公开功能形态和分析方法，但实现必须重新写。

## 2. 当前阶段

当前已从“无依赖静态原型”推进到：

```text
Vue 3 + Vite + Naive UI 前端
Go 本地 HTTP API
SQLite 本地存储
Python 分析侧车
开发环境 Mock API
macOS arm64 正式应用包
```

前端开发时可显式使用 mock API 浏览页面；正式包不包含 mock fallback。运行时调用顺序为：

1. Wails `window.go?.App`
2. 本地 Go HTTP API：`http://127.0.0.1:8765`

正式环境的数据源失败只允许返回真实缓存或结构化错误，不生成模拟行情、模拟推荐或模拟分析。

## 3. 当前已完成内容

前端：

- `index.html` 已切到 Vue 入口。
- `src/main.ts` 启动 Vue 应用。
- `src/App.vue` 承载九个主页面和主要交互。
- `src/services/mockData.ts` 提供 mock 数据。
- `src/services/analysisEngine.ts` 提供前端 fallback 分析逻辑。
- `src/services/mockApi.ts` 提供 mock API facade。
- `src/services/api.ts` 提供 Wails / Go HTTP 调用；mock 只用于显式开发模式并从正式构建中移除。
- `src/services/types.ts` 定义前端共享类型。
- `src/styles.css` 已按 Naive UI 工作台重写。
- 自选、分组、持仓、交易和预警已形成表单操作闭环。
- CSV 持仓/交易/公司行为导入已形成闭环：文件预览、字段映射、本地校验、SQLite 原子写入、行级错误报告、导入前备份、演示数据清理和组合复算。
- 交易记录支持新增、编辑和删除；每次修改会从期初持仓重放该标的流水，原子重算数量与平均成本。
- 已实现盈亏、现金分红、拆股/合股已纳入账本回放；自选页展示行业与账户市值暴露。
- 同一标的支持多账户独立持仓、账户内交易与账户间转仓；聚合持仓继续兼容既有自选页。
- 券商交易账单支持只读差异对账，按标的和账单日期范围报告本地缺失、账单缺失与字段差异。
- 分红税率模板支持市场、有效期、启停管理；自动分红会把命中的规则和税率固化在事件中，手工税额可覆盖。
- 页面显示 API 运行模式与行情来源/时间/缓存状态，部分接口失败会单独提示；启动阶段已隔离核心与可选接口，单个推荐/研究接口失败不再造成全局白屏。
- Naive UI 已按需注册并拆包，生产构建无大 chunk 警告。

后端：

- `cmd/backend/main.go` 启动 Go HTTP API。
- `internal/backend/backend.go` 实现 API handler、SQLite、EastMoney 批量报价、腾讯/通达信 K线备用、证券目录同步、Python 侧车调用与真实缓存错误策略。
- `migrations/001_init.sql` 提供 SQLite schema。
- `migrations/002_realtime_refresh.sql` 提供实时抓取配置、刷新任务和扩展任务日志字段。
- `migrations/003_import_workflow.sql` 提供导入运行审计表。
- `migrations/004_transaction_ledger.sql` 提供期初持仓账本基线，支持交易回放重算。
- `migrations/005_corporate_actions.sql` 提供现金分红、拆股/合股等公司行为事件。
- `migrations/006_multi_account_ledger.sql` 提供账户级持仓、期初基线、交易账户字段和账户转仓事件。
- `migrations/007_ledger_accuracy.sql` 为公司行为缓存每股税费；`migrations/008_import_corporate_actions.sql` 扩展导入审计类型。
- `migrations/009_dividend_tax_templates.sql` 提供分红税率模板与自动税率快照字段。
- `migrations/011_analysis_evidence.sql` 提供单股四维证据缓存和巨潮证券映射缓存。
- `migrations/012_tracked_evidence_sync.sql` 注册仅覆盖自选与持仓的证据同步任务。
- `analysis/sidecar.py` 提供指标、信号、回测、单股报告、组合报告；单股报告只总结后端传入的结构化证据。
- `scripts/migrate_db.sh` 执行数据库迁移。
- `scripts/backend_dev.sh` 启动后端开发服务。

已覆盖能力：

- 九个页面：股票自选、市场行情、K线分析、AI决策、策略实验室、研究中心、任务中心、设置、关于。
- 自选、分组、持仓、交易记录、成本、组合盈亏。
- 自选新增/删除/调整分组，持仓新增/编辑/清空，交易录入/查询/编辑/删除，预警新增/查询/删除。
- 公司行为新增/查询/编辑/删除，卖出已实现盈亏、分红收益、行业暴露和账户暴露汇总。
- 多账户建仓、账户内交易和账户转仓；转仓不计入卖出已实现盈亏。
- Quote、K线、指标、信号、回测、单股报告、组合报告。
- 持仓风险提示、热股推荐、研究项、任务、Markdown 导出。
- A 股/ETF Quote 使用 EastMoney 批量报价；K线按 EastMoney -> 腾讯财经 -> 通达信回退。生产端只允许真实缓存，不生成 fallback 行情。
- 单股基本面来自 EastMoney F10，资金流按 EastMoney -> 用户本机 AKShare/AKTools 回退，消息面来自巨潮资讯公告与 EastMoney 个股新闻；实际来源和数据时间写入证据及 SQLite 缓存。
- `task-analysis-evidence` 只同步 SQLite 自选与持仓中的 A 股标的；当前查看股票由分析入口按需同步，不做全市场逐股抓取。
- 指标和报告优先走 Python sidecar。
- 场外基金使用 `.FUND` 独立资产类型，支持真实搜索、盘中估值、约一年历史净值、日/周/月净值曲线、持仓、指标、回测和基金专用分析报告。
- 实时抓取配置已写入 SQLite，支持读取、保存、状态查询、手动刷新和任务日志分页。
- 后台 scheduler 已接入：启用后按配置在交易时段刷新自选/持仓/全部范围 Quote，并重新计算风险提示和热股推荐。
- 导入持仓会自动加入“持仓”分组；导入交易和公司行为会按日期顺序写入并重新计算数量、平均成本与收益。
- 导入或手动清理演示数据前可创建 SQLite 备份；清理后 seed 演示数据不会在下次启动时恢复。

## 4. 运行方式

前端：

```bash
cd stock-analysis-desktop
npm run dev
```

访问：

```text
http://127.0.0.1:5174/
```

后端：

```bash
cd stock-analysis-desktop
npm run db:migrate
npm run backend:dev
```

后端默认：

```text
http://127.0.0.1:8765
```

检查：

```bash
npm run check
npm run check:backend
```

## 5. 当前关键文件

```text
index.html
package.json
vite.config.ts
tsconfig.json
src/main.ts
src/App.vue
src/services/api.ts
src/services/mockApi.ts
src/services/mockData.ts
src/services/analysisEngine.ts
src/services/types.ts
src/styles.css
cmd/backend/main.go
internal/backend/backend.go
internal/backend/fund_data.go
migrations/001_init.sql
migrations/002_realtime_refresh.sql
migrations/003_import_workflow.sql
migrations/004_transaction_ledger.sql
migrations/005_corporate_actions.sql
migrations/006_multi_account_ledger.sql
analysis/sidecar.py
scripts/backend_dev.sh
scripts/migrate_db.sh
internal/backend/realtime_refresh_test.go
internal/backend/usability_loop_test.go
internal/backend/import_workflow_test.go
internal/backend/transaction_ledger_test.go
internal/backend/corporate_action_test.go
internal/backend/multi_account_test.go
internal/backend/fund_data_test.go
docs/API_CONTRACT.md
docs/FRONTEND_HANDOFF.md
docs/BACKEND_HANDOFF.md
docs/PRD_STATUS.md
docs/FEATURE_GAP_AND_FUND_ROADMAP.md
```

早期静态原型文件 `src/app.js`、`src/mock-data.js`、`src/analysis-engine.js` 已确认无引用并删除。

## 6. 当前验证结果

已在 2026-07-18 对 macOS arm64 正式包重新验证：

```bash
npm run check
npm run check:backend
```

结果：

- 前端 `vue-tsc --noEmit && vite build` 通过。
- 后端 `go test ./...` 通过。
- Python `analysis/sidecar.py` 编译检查通过。
- `./scripts/build_release_macos.sh` 通过，应用和内置后端均为 arm64 Mach-O。
- `codesign --verify --deep --strict` 通过；当前为本地 ad-hoc 签名，尚未做 Developer ID 公证。
- 正式构建产物未包含 `mockApi` chunk。
- 正式应用首页处于 `Local API / 正常`，9/9 主导航可进入，浏览器控制台 warn/error 为 0。
- 真实验证 `161725.FUND` 的搜索、估算净值、历史净值曲线和基金结构化分析报告。
- 从基金 K 线进入 AI 决策后，“当前查看”标的、报告和顶部证券选择保持一致。
- 市场快照使用东方财富行情时间戳标记实际交易日，周末复测显示最近交易日 `2026-07-17`。
- 新增 `TestRealtimeRefreshAPI` 使用 `httptest` 覆盖实时刷新配置、保存、手动刷新、状态和日志 API。
- 新增 `TestPortfolioTransactionAndAlertLoop` 覆盖建仓、买入、卖出、预警新增/删除和清仓。
- 新增 `TestTransactionEditDeleteRebuildsLedger` 与 `TestTransactionUpdateDeleteAPI`，覆盖历史交易编辑、删除、账本重放、非法卖出回滚及 HTTP `PUT/DELETE` 接口。
- 新增公司行为账本与 API 测试，覆盖现金分红、拆股比例修改、分红删除、卖出已实现盈亏与 HTTP CRUD。
- 新增多账户账本测试，覆盖独立建仓、账户内买入、账户间转仓、账户内卖出收益和转仓删除恢复。
- 真实 Local API 下九个主页面均通过浏览器复测，新增控制台 warn/error 为 0。
- 浏览器完成持仓新增/清空、交易表单/历史、预警新增/删除和分组入口验证；测试数据已清理。
- 修复空数组响应被 `omitempty` 丢弃后导致前端白屏的问题。
- 生产构建拆分为 `index`、`vue-vendor`、`naive-ui`，单个 chunk 均低于 500 kB。

用户从其他开发对话回流的烟测结果：

- `npm install` 完成，0 vulnerabilities。
- Vite dev server 已启动过，`http://127.0.0.1:5174/` 返回 200。
- 本地 API 烟测已通过 `/health`、Quote、K线、指标、信号、回测、单股报告、组合报告、持仓风险、热股推荐。
- Quote/K线已测到 EastMoney 数据。

## 7. 当前剩余重点

产品和前端：

- 用正式图表库替换当前图表展示。
- Excel 直读、导入模板下载、导入历史查看与恢复。
- 将 `App.vue` 按九个页面拆分，降低后续并行开发冲突。

后端和分析：

- 港股/美股真实数据源。
- 研报、宏观新闻与跨来源去重仍未接入；A 股个股公告和新闻证据已接入真实来源。
- LLM 工具调用，且必须先取数再回答。
- scheduler 已有第一阶段本地 ticker；仍需交易日历、任务配置 UI、预警触发和推送渠道。
- PDF/HTML 导出。
- fallback 规则配置化。
- 更完整的回测参数、手续费、滑点、交易日历和样本风险提示。
- 导入当前仅支持 CSV；真实个人数据导入后仍需人工核对证券代码、成本和交易日期。
- 基金前十大持仓、底层行业穿透、同类/基准比较、费率和申赎状态需要继续实现。

## 8. 共同开发约束

- 不复制 `go-stock` 代码。
- 不绕过任何付费/VIP限制。
- 不使用未审计许可证的源码。
- 所有投资分析输出必须保留风险提示。
- “更精准”定义为：证据更清楚、触发/失效条件更明确、能回测、能复盘，而不是承诺预测正确。
# 2026-07-16 市场与研究闭环更新

- A 股市场快照已支持完整板块分页：当前东方财富返回 496 个板块层级，字段包括涨跌幅、主力净流入、净流入占比、领涨股和强度。
- 热点事件改为真实盘中异动接口，市场页不再读取生产环境静态目录。
- 顶部和 K 线搜索加载 SQLite 本地证券主数据，支持名称/代码直接切换标的；远程搜索仅补充本地缺失证券。
- 研究中心新增 `GET /api/research/daily?market=A股`，输出市场摘要、行业方向、持仓摘要和候选观察股。
- 候选观察股过滤 ST、退市、负向异动，仍只作为观察清单，不构成投资建议。
- 新增 `POST /api/positions/clear`：先创建数据库备份，再清空 `positions` 与 `account_positions`，保留交易和公司行为历史。
- 正式数据库已于 2026-07-16 18:18 完成清空：当前持仓 0，自选 2，交易历史 5；备份位于用户 Application Support 的 `backups` 目录。

# 2026-07-18 稳定性与基金闭环更新

- 修复 `GetHotRecommendations` 失败导致整个应用初始化失败：核心自选/持仓独立加载，可选模块按模块降级。
- 热股推荐直接复用真实市场异动与板块快照，移除额外的 200 标的行情批量请求。
- 空数据库也保持九个页面、搜索、设置和导入入口可用。
- 场外基金搜索识别 `OTCFUND / 150.*`，ID 为 `{code}.FUND`；同代码场内 LOF/ETF 保留交易所后缀。
- 已真实验证 `161725.FUND`：搜索、盘中估值、260 个净值交易日分页、日/周/月曲线、持仓市值与盈亏、指标、回测和基金专用报告。
- 新增 `docs/FEATURE_GAP_AND_FUND_ROADMAP.md`，记录 `go-stock` 功能差距、GitHub 项目选择、许可证和下一阶段顺序。

# 2026-07-22 证据质量与评分可解释 v2

- 证券主数据同步和远程补漏入口增加严格代码/市场/交易所校验；异常记录写入 `asset_catalog_rejections`，仅自动清理没有用户账本引用的异常目录数据。
- 基本面改为行业模板：银行、非银金融、成长行业、消费行业和制造/通用企业分别选择适用指标；不适用或缺失指标保持空值，不计 0 分。
- 消息面增加证券相关性评分、事件分类、影响初筛和跨来源标题去重；低相关市场泛新闻不会进入个股结论。
- 资金面增加 3/10 日连续净流、净流入天数、主力净流入占成交额比例及五日资金/价格背离证据。
- 报告返回 `scoreBreakdown`，包含四维原始分、基础权重、有效权重、贡献和正负中性证据 ID；覆盖率低于 60% 仍禁止综合评分。
- 每次成功分析保存 `analysis_snapshots` 每日快照，同证券、交易日和评分版本幂等更新，为后续历史命中率与失效条件验证保留原始证据。

# 2026-07-22 金融 MCP Provider v1

- 新增腾讯自选股和通达信两个 Streamable HTTP MCP Provider。
- OAuth 使用授权码、PKCE S256、动态客户端注册；腾讯默认只申请 `read`，通达信默认只申请 `mcp.read`。
- 访问令牌、刷新令牌和客户端密钥只写入 macOS 钥匙串；SQLite 只保存公开端点、client_id、状态与过期时间。
- 只映射搜索、批量行情、K线、财务、资金流、新闻和公告；没有任意工具调用、自选写入、提醒写入或模拟交易入口。
- 行情、K线和单股三维证据已进入 MCP 回退链；MCP 失败后读取现有真实缓存，无缓存返回错误。
- 除搜索外，仅同步 SQLite 自选、持仓和当前查看证券；批量请求包含范围外证券时拒绝。
- 新增标准事实与来源表：同义字段归一，重复来源合并，不同来源值不一致时保留冲突和全部来源。
- 设置页沿用现有视觉体系，增加连接授权、状态刷新、只读测试和断开入口。

## 2026-07-22 通达信 OAuth 回调兼容

- 根因：通达信官方授权页完成授权后可能返回 WorkBuddy 自定义协议，而不是请求中的本机 HTTP 回调，因此浏览器显示“授权完成”但本地 Provider 一直停留在 `authorization_pending`。
- macOS 发布壳现对 `auth.tdx.com.cn` 使用独立授权窗口，并拦截授权页生成的非 HTTP 客户端协议；仅在同时取得 OAuth `state` 与 `code/error` 时转交当前本机回调。
- 回调成功后授权窗口自动关闭，主页面收到 `mcp-oauth-complete` 事件并刷新 Provider 状态。
- 腾讯自选股仍使用系统浏览器授权，不受本兼容处理影响。
- 通达信已于 2026-07-22 17:27 完成真实账号授权，Token 有效期记录至 2026-08-01；2026-07-23 只读测试以 365ms 返回 15 个远端工具，应用仍只允许七类读取能力。
- 首次回调成功后 macOS 壳曾在关闭 OAuth 窗口动画期间触发 `EXC_BAD_ACCESS`。现改为 `orderOut` 隐藏并复用授权窗口，同时设置 `releasedWhenClosed=NO`，避免在 AppKit 动画提交期间释放窗口和 WebView。
- 当前代码、前端构建、Go/Python 测试、原生壳编译、签名、压缩包校验和新包本地健康检查均已通过。

# 2026-07-23 页面内手动行情刷新

- 股票自选页标题区新增“更新行情”：只批量请求当前自选证券，更新表格 Quote 后重算组合和持仓风险；不需要前往任务中心。
- 市场行情页标题区新增“更新行情”：A 股整体快照会绕过 45 秒缓存直接请求真实上游，同时更新当前搜索结果的证券报价。
- 刷新按钮包含进行中状态，结束后显示实际数据源、抓取时间、成功数量和失败数量；失败时继续遵守“真实缓存或明确错误”，不生成模拟行情。
- 新增 `POST /api/market/snapshot/refresh`，用于用户主动刷新市场快照；普通页面读取仍保留短缓存以控制请求成本。
- 2026-07-23 发布版真实烟测：`cached=false`，交易日 `2026-07-23`，返回 3 个指数、496 个板块和 40 条盘中热点，来源 `eastmoney_realtime+eastmoney_sector_delay+eastmoney_stock_changes`。
- 前端构建、Go/Python 测试、缓存绕过回归测试、macOS 签名和 ZIP 完整性检查均通过。

# 2026-07-23 四维综合评分与投资观察总结

- AI 决策圆环由“趋势状态”改为明确的“四维综合评分”；原有强势/震荡/弱势保留为综合状态标签，不再与分数含义混淆。
- 报告新增 `overallAnalysis`：汇总技术面、基本面、资金面和消息面的维度分、强弱信号、结论、支持因素、风险因素和投资观察判断。
- 综合结论会检测四维分数是否明显分化；投资观察判断引用当前信号与技术失效价，不输出“必涨、稳赚、确定买卖”等话术。
- 支持/风险要点保留参与评分的证据 ID，可回到下方维度证据核对来源与数据时间。
- 缺失维度保持 `null`，不转换为 0；覆盖率低于 60% 时仍禁止综合评分和投资方向判断。
- Markdown 导出同步增加“四维综合结论”和“投资观察判断”。

# 2026-07-26 AI 决策页面分层

- AI 功能采用内部两级页面，不增加底部导航项：`AI决策总览 -> AI股票分析详情`。
- 总览用于选择标的、查看行情/持仓/最近评分/覆盖率和数据状态；唯一主要入口按钮为 `AI分析该股票`。
- 进入详情前调用现有实时分析链路刷新结构化证据、Quote、日线、指标和信号；失败时停留总览并显示真实错误，不展示旧报告为新结果。
- 详情只承载四维证据、综合评分、总评、评分贡献、触发条件、失效条件和观察清单；热点与组合事项保留在总览。
- 前端新增 `aiPageView` 内部状态，API 和后端数据模型未变化。
- macOS 正式构建曾出现标题区按钮复用导致 AI 按钮误开 CSV 弹窗；已将唯一分析入口移至静态 `分析标的` 区域并增加独立 key。生产构建、签名和正式应用内真实分析跳转均已复验通过。

# 2026-07-26 四维证据分析 Skill v1

- 新增项目 Skill：`.agents/skills/stock-analysis-evidence/SKILL.md`，固定来源、时间、缺失、冲突、事件合并、评分贡献和引用检查；Skill 只规定流程，正式规则均落在 Go 后端与 Python 侧车。
- 评分版本升级为 `stock-analysis-evidence-v1`：技术面、基本面、资金面、消息面基础权重各 25%；质量不合格维度为 `null`，不按 0 分。
- 每条评分证据返回原值、单位、报告期/交易日、抓取时间、来源、链接、判断规则、方向、质量状态和分数贡献；维度分按 `50 + Σ证据贡献`、综合分按维度贡献和反算。
- 技术面收敛为趋势、动量、量价、风险位置四组；组内相关指标不重复扣分。RSI 超卖只表述为趋势风险和修复观察条件，交易日与抓取时间分离。
- 基本面覆盖成长、盈利质量、现金流、资产负债和估值，显式检查营业收入、归母净利润、扣非净利润、经营现金流、ROE、毛利率和资产负债率；缺失保持空值，无一致预期证据时禁止“超预期”结论。
- 资金面要求明确交易日和连续 3/5/10 日窗口；单日或缺少交易日只提示不评分，并保留净流入占成交额比例与资金/价格背离。
- 消息面按官方公告、法定披露、权威财经媒体、普通新闻排序；公告与转载按事件键合并。未读取公告正文的公告保持待核实和中性。
- 固定回归 `002338.SZ`：半年度业绩预告与新闻合并为一个正面未审计事件；控股股东减持不超过 1% 的公告与新闻合并为一个负面事件，减持只计一次。
- 本轮未增加数据源、未改整体视觉方向、未打包正式应用；同步范围仍只允许 SQLite 自选、持仓和当前查看证券。

# 2026-07-26 四维证据分析正式应用更新

- Quote 和 K 线的实际交易日改为读取上游行情时间或每根 K 线日期，`fetchedAt` 继续单独记录抓取时间；周末回归不再把 `2026-07-26` 误写成交易日。
- 巨潮方向敏感公告在参与消息评分前下载并读取 PDF 正文；正文读取失败时保持 `unverified/null`，不根据标题猜测方向。PDF 下载限制 8 MiB、文本限制 2 MiB，只处理业绩、增减持、回购、监管、重大合同和重组等事件。
- 事件类型优先由公告标题确定，正文只用于方向判断；`上半年/半年报/中报/半年度` 等报告期别名统一，避免官方公告与媒体摘要重复计分。
- 综合分先按精确有效权重计算，再校准展示贡献尾差，保证 `scoreBreakdown.dimensions[].contribution` 逐项相加严格等于 `overallScore`。
- 奥普光电 `002338.SZ` 真实回归（实际交易日 `2026-07-24`）：技术面 35、基本面 56、资金面 `null`、消息面 50，综合分 47.00，`evidenceConfidence=75`。业绩预告为正面未审计事件、控股股东减持为负面确认事件，公告与新闻均各合并为一个事件；资金源失败时不评分。
- `npm run check`、完整 Go/Python 后端检查均通过；正式 macOS arm64 应用已重建并通过 ad-hoc 签名、ZIP 完整性、无 Mock 前端和包内后端真实分析烟测。
- 发布产物：`build/release/知行股析.app` 与 `build/release/知行股析-0.1.0-macos-arm64.zip`；ZIP SHA-256 为 `4e084af03374f7ce19144b00419440e659f2ab7470e93f697f4ca1f248705d50`。

# 2026-07-26 MCP 连续资金明细

- 腾讯自选股 MCP 的 `data_fund_flow` 支持单证券 `start/end` 历史区间；资金适配器改为请求近45个自然日，并按明确交易日去重，不再只取当日快照。
- 连续明细用于计算当日、3/5/10交易日主力净流、近10日净流入天数和5日资金/价格关系；所有评分证据共享最新明确交易日。
- 主力净流入/成交额比例优先由同一 MCP 日记录的主力流入与散户流入合计作为成交额原值反算；不再把 `MainInflowCircRate` 错当成净流入占成交额比例。
- 如果上游只返回当日和5/10日汇总，汇总证据使用 `summary_only`，维度显示“已连接，历史证据不足”，保持 `null` 且不参与评分。
- 奥普光电真实临时库回归读取31个交易日：3/5/10日净流均为负，主力净流入/成交额约 `-5.23%`，近5日价格上涨约 `0.48%` 但资金净流出；资金面30分、四维覆盖100%、综合分42.75。正式用户数据库未被测试写入。

# 2026-07-26 MCP 资金历史自适应扩窗

- 资金适配器首次请求近45个自然日；只有请求成功但去重后不足10个明确交易日时，才依次扩展到90天、最多180天。
- 连接、授权或传输失败不会通过扩大日期范围重试；若扩窗阶段失败，保留最近一次成功取得的真实明细并继续禁评。
- 扩展到180天后仍不足10个明确交易日（包括没有返回带日期逐日数据），维度保持 `status=available`、`qualityStatus=insufficient_history`、分数 `null`。
- 45天已经取得至少10个明确交易日时只调用一次；三个窗口分别使用现有 MCP 缓存，资金证据继续按30分钟缓存，避免每次界面渲染重复请求。
- 适配器回归覆盖45天直接满足、45→90天满足、45→90→180天仍不足以及0个带日期明细四种边界。
