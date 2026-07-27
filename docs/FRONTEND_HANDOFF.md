# 前端开发对话交接说明

开始前必须先读取：

```text
docs/SHARED_WORK_CONTEXT.md
```

该文件是前端与后端两个开发对话统一获取的当前工作内容。本文件只补充前端侧执行细节。

## 目标

当前 Vue 3 + Vite + Naive UI 迁移和第一轮可用性闭环已完成。下一阶段拆分 `App.vue` 页面组件、接入正式图表，并实现个人数据导入预览，不改变现有信息架构和 API contract。

## 必须保持

- 九个主导航页面不减少。
- 顶部深色标题栏、底部导航、右侧 AI 助手入口保留。
- 表格是主信息载体，卡片只用于摘要、指标、报告块。
- 红涨绿跌为默认，可在设置中切换。
- 所有页面必须有加载、空状态、错误状态。
- 不出现任何第三方项目原始文案、资源、图标或付费提示。

## 建议组件拆分

```text
src/
  app/
    AppShell.vue
    TopBar.vue
    BottomNav.vue
    AssistantDrawer.vue
  pages/
    WatchlistPage.vue
    MarketPage.vue
    KlinePage.vue
    AiDecisionPage.vue
    StrategyLabPage.vue
    ResearchPage.vue
    TaskCenterPage.vue
    SettingsPage.vue
    AboutPage.vue
  components/
    DataTable.vue
    MetricBlock.vue
    StatusBanner.vue
    KlineChart.vue
    EquityCurve.vue
    SignalList.vue
    ReportSection.vue
  services/
    api.ts
    mockApi.ts
```

## 当前数据策略

前端默认使用 Local API，后端不可用时由 `mockApi.ts` 独立运行。用户数据写入在 Local API 已连接但接口失败时不得静默回退；Mock 数据结构以 `docs/API_CONTRACT.md` 为准。

## 验收

- `npm run dev` 可以完整浏览所有页面。
- 自选、市场、K线、AI、策略、研究、任务、设置页面均有真实结构数据。
- 切换股票后，K线、报告、回测、研究信息同步变化。
- 导出报告按钮可生成 Markdown。
- 1280x720 到 1440x900 下不出现文字溢出和控件重叠。
- 自选、分组、持仓、交易和预警操作必须同时支持 Local API 与明确标记的 Mock 模式。
- 后续组件拆分必须保持现有 9/9 页面浏览测试通过。
