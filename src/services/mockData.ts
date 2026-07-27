import type {
  Asset,
  DailyResearchPublish,
  HoldingRiskAlert,
  HotRecommendation,
  KLine,
  MarketSnapshot,
  Position,
  ProviderSettings,
  RealtimeRefreshConfig,
  RefreshStatus,
  ResearchItem,
  Task,
  TaskLog,
  WatchlistGroup,
  WatchlistItem
} from "./types";

export const today = "2026-07-09";

function seededNoise(seed: number) {
  let value = seed % 2147483647;
  return () => {
    value = (value * 16807) % 2147483647;
    return (value - 1) / 2147483646;
  };
}

function round(value: number, digits = 2) {
  return Number(value.toFixed(digits));
}

function buildKLines(assetId: string, base: number, drift: number, seed: number, days = 180): KLine[] {
  const random = seededNoise(seed);
  const rows: KLine[] = [];
  let close = base;
  let cursor = 0;

  while (rows.length < days) {
    const date = new Date("2025-10-13T00:00:00+08:00");
    date.setDate(date.getDate() + cursor);
    cursor += 1;
    const weekday = date.getDay();
    if (weekday === 0 || weekday === 6) continue;

    const shock = (random() - 0.5) * 0.035 + drift;
    const open = close * (1 + (random() - 0.5) * 0.012);
    close = Math.max(1, open * (1 + shock));
    const high = Math.max(open, close) * (1 + random() * 0.018);
    const low = Math.min(open, close) * (1 - random() * 0.018);
    const volume = Math.round(1200000 + random() * 9800000);

    rows.push({
      assetId,
      date: date.toISOString().slice(0, 10),
      open: round(open),
      high: round(high),
      low: round(low),
      close: round(close),
      volume,
      amount: round((volume * close) / 100000000, 2),
      source: "mock",
      fetchedAt: `${today} 15:10:00`,
      tradingDay: today,
      cached: true,
      cacheExpireAt: `${today} 23:59:59`
    });
  }

  return rows;
}

export const assets: Asset[] = [
  { id: "600519.SH", code: "600519", name: "贵州茅台", market: "A股", exchange: "SH", industry: "白酒", pinyin: "gzmj" },
  { id: "300750.SZ", code: "300750", name: "宁德时代", market: "A股", exchange: "SZ", industry: "电池", pinyin: "ndsd" },
  { id: "00700.HK", code: "00700", name: "腾讯控股", market: "港股", exchange: "HK", industry: "互联网", pinyin: "txkg" },
  { id: "AAPL.US", code: "AAPL", name: "Apple", market: "美股", exchange: "NASDAQ", industry: "消费电子", pinyin: "apple" },
  { id: "510300.SH", code: "510300", name: "沪深300ETF", market: "ETF", exchange: "SH", industry: "宽基ETF", pinyin: "hs300etf" },
  { id: "000001.SZ", code: "000001", name: "平安银行", market: "A股", exchange: "SZ", industry: "银行", pinyin: "payh" }
];

export const watchlistGroups: WatchlistGroup[] = [
  { id: "all", name: "全部" },
  { id: "focus", name: "关注" },
  { id: "holding", name: "持仓" },
  { id: "short", name: "短线观察" },
  { id: "long", name: "长线观察" }
];

export const watchlistItems: WatchlistItem[] = [
  { assetId: "600519.SH", groupId: "long", alarm: "跌破 1420 提醒" },
  { assetId: "300750.SZ", groupId: "holding", alarm: "涨跌超过 4%" },
  { assetId: "00700.HK", groupId: "focus", alarm: "突破 420 提醒" },
  { assetId: "AAPL.US", groupId: "focus", alarm: "回踩 210 提醒" },
  { assetId: "510300.SH", groupId: "holding", alarm: "偏离成本 3%" },
  { assetId: "000001.SZ", groupId: "short", alarm: "放量异动" }
];

export const quotes = {
  "600519.SH": { assetId: "600519.SH", price: 1518.9, change: 18.2, changePercent: 1.21, high: 1527.3, low: 1494.2, amount: 68.2, turnover: 0.37, pe: 25.4, pb: 8.6, source: "mock", fetchedAt: `${today} 15:10:00`, tradingDay: today, cached: true, cacheExpireAt: `${today} 23:59:59` },
  "300750.SZ": { assetId: "300750.SZ", price: 211.42, change: -3.18, changePercent: -1.48, high: 216.85, low: 209.7, amount: 86.7, turnover: 1.12, pe: 23.1, pb: 4.5, source: "mock", fetchedAt: `${today} 15:10:00`, tradingDay: today, cached: true, cacheExpireAt: `${today} 23:59:59` },
  "00700.HK": { assetId: "00700.HK", price: 408.6, change: 6.4, changePercent: 1.59, high: 411.2, low: 399.8, amount: 102.3, turnover: 0.48, pe: 18.2, pb: 3.9, source: "mock", fetchedAt: `${today} 15:10:00`, tradingDay: today, cached: true, cacheExpireAt: `${today} 23:59:59` },
  "AAPL.US": { assetId: "AAPL.US", price: 217.31, change: 1.88, changePercent: 0.87, high: 219.1, low: 214.5, amount: 148.5, turnover: 0.64, pe: 31.2, pb: 43.8, source: "mock", fetchedAt: `${today} 04:05:00`, tradingDay: "2026-07-08", cached: true, cacheExpireAt: `${today} 23:59:59` },
  "510300.SH": { assetId: "510300.SH", price: 4.21, change: 0.03, changePercent: 0.72, high: 4.23, low: 4.17, amount: 47.1, turnover: 0.92, pe: 12.5, pb: 1.38, source: "mock", fetchedAt: `${today} 15:10:00`, tradingDay: today, cached: true, cacheExpireAt: `${today} 23:59:59` },
  "000001.SZ": { assetId: "000001.SZ", price: 12.48, change: -0.05, changePercent: -0.4, high: 12.66, low: 12.37, amount: 22.6, turnover: 0.71, pe: 5.8, pb: 0.61, source: "mock", fetchedAt: `${today} 15:10:00`, tradingDay: today, cached: true, cacheExpireAt: `${today} 23:59:59` }
};

export const positions: Position[] = [
  { assetId: "300750.SZ", quantity: 300, cost: 198.5, account: "长线账户", stopLoss: 205.8, takeProfit: 248 },
  { assetId: "510300.SH", quantity: 12000, cost: 4.06, account: "指数账户", stopLoss: 3.92, takeProfit: 4.45 },
  { assetId: "000001.SZ", quantity: 2000, cost: 12.96, account: "观察账户", stopLoss: 12.2, takeProfit: 13.8 }
];

export const marketSnapshot: Record<string, MarketSnapshot> = {
  A股: {
    market: "A股",
    indices: [
      { name: "上证指数", value: 3548.21, changePercent: 0.64 },
      { name: "深证成指", value: 11263.4, changePercent: -0.18 },
      { name: "创业板指", value: 2318.76, changePercent: -0.72 },
      { name: "科创50", value: 1007.35, changePercent: 1.03 }
    ],
    breadth: { up: 2864, down: 2142, flat: 214, amount: 10234, northbound: 48.2, temperature: 68 },
    sectors: [
      { name: "半导体", changePercent: 3.24, inflow: 42.6, strength: 86 },
      { name: "白酒", changePercent: 1.42, inflow: 19.5, strength: 72 },
      { name: "银行", changePercent: -0.36, inflow: -8.4, strength: 45 },
      { name: "光伏设备", changePercent: -1.18, inflow: -21.9, strength: 38 }
    ],
    hotEvents: [
      { id: "mock-a-1", assetId: "688981.SH", code: "688981", name: "中芯国际", eventType: "快速上涨", detail: "中芯国际盘中快速上涨", impact: "偏强", confidence: 72, changePercent: 3.24, time: "14:35:00", source: "mock" }
    ],
    hotStocks: assets.slice(0, 5), source: "mock", fetchedAt: "2026-01-15T10:30:00+08:00", tradingDay: "2026-01-15", cached: false, cacheExpireAt: "2026-01-15T10:31:00+08:00"
  },
  港股: {
    market: "港股",
    indices: [
      { name: "恒生指数", value: 18946.5, changePercent: 1.18 },
      { name: "恒生科技", value: 4258.3, changePercent: 2.04 }
    ],
    breadth: { up: 846, down: 521, flat: 73, amount: 1458, southbound: 35.9, temperature: 71 },
    sectors: [
      { name: "互联网", changePercent: 2.28, inflow: 31.4, strength: 78 },
      { name: "医药", changePercent: 0.74, inflow: 6.8, strength: 62 },
      { name: "地产", changePercent: -0.91, inflow: -5.7, strength: 41 }
    ],
    hotEvents: [
      { id: "mock-hk-1", assetId: "00700.HK", code: "00700", name: "腾讯控股", eventType: "成交异动", detail: "腾讯控股成交明显放大", impact: "偏强", confidence: 70, changePercent: 1.59, time: "11:26:00", source: "mock" }
    ],
    hotStocks: assets.filter((asset) => asset.market === "港股").slice(0, 5), source: "mock", fetchedAt: "2026-01-15T10:30:00+08:00", tradingDay: "2026-01-15", cached: false, cacheExpireAt: "2026-01-15T10:31:00+08:00"
  },
  美股: {
    market: "美股",
    indices: [
      { name: "S&P 500", value: 6321.2, changePercent: 0.43 },
      { name: "NASDAQ", value: 21586.7, changePercent: 0.71 },
      { name: "Dow Jones", value: 40118.5, changePercent: -0.12 }
    ],
    breadth: { up: 3210, down: 2386, flat: 412, amount: 6120, temperature: 64 },
    sectors: [
      { name: "AI 基础设施", changePercent: 2.1, inflow: 88.4, strength: 84 },
      { name: "消费电子", changePercent: 0.92, inflow: 41.3, strength: 69 },
      { name: "公用事业", changePercent: -0.42, inflow: -7.3, strength: 46 }
    ],
    hotEvents: [
      { id: "mock-us-1", assetId: "AAPL.US", code: "AAPL", name: "Apple", eventType: "盘中走强", detail: "Apple 盘中成交活跃", impact: "偏强", confidence: 68, changePercent: 0.71, time: "13:42:00", source: "mock" }
    ],
    hotStocks: assets.filter((asset) => asset.market === "美股").slice(0, 5), source: "mock", fetchedAt: "2026-01-15T10:30:00-05:00", tradingDay: "2026-01-15", cached: false, cacheExpireAt: "2026-01-15T10:31:00-05:00"
  }
};

export const rankings = [
  { name: "涨幅榜", rows: [{ code: "688981", name: "中芯国际", value: "8.26%" }, { code: "002475", name: "立讯精密", value: "6.18%" }, { code: "00700", name: "腾讯控股", value: "1.59%" }] },
  { name: "成交额榜", rows: [{ code: "300750", name: "宁德时代", value: "86.7亿" }, { code: "600519", name: "贵州茅台", value: "68.2亿" }, { code: "510300", name: "沪深300ETF", value: "47.1亿" }] },
  { name: "换手榜", rows: [{ code: "301236", name: "软通动力", value: "18.6%" }, { code: "688041", name: "海光信息", value: "9.8%" }, { code: "000001", name: "平安银行", value: "0.71%" }] }
];

export const hotEvents = [
  { title: "半导体设备订单预期改善", type: "行业新闻", impact: "偏利好", confidence: 72, time: "14:35" },
  { title: "多家上市公司披露中报预告", type: "财报", impact: "分化", confidence: 66, time: "13:10" },
  { title: "港股互联网板块成交明显放大", type: "资金异动", impact: "偏利好", confidence: 70, time: "11:26" }
];

export const funds = [
  { code: "510300", name: "沪深300ETF", nav: 4.21, changePercent: 0.72, index: "沪深300", holding: "金融、消费、制造" },
  { code: "159915", name: "创业板ETF", nav: 2.18, changePercent: -0.68, index: "创业板指", holding: "新能源、医药、科技" },
  { code: "513050", name: "中概互联ETF", nav: 1.03, changePercent: 1.86, index: "中国互联网50", holding: "互联网平台" }
];

export const researchItems: ResearchItem[] = [
  { assetId: "300750.SZ", type: "公告", title: "海外产能项目进度更新", summary: "公告显示海外客户认证稳步推进，但汇率与产能爬坡仍需跟踪。", impact: "中性偏利好", url: "#" },
  { assetId: "300750.SZ", type: "新闻", title: "动力电池装机量环比改善", summary: "行业数据显示头部厂商份额保持稳定，价格压力较前期缓和。", impact: "利好", url: "#" },
  { assetId: "600519.SH", type: "财务", title: "高端白酒动销节奏观察", summary: "渠道库存仍是关键变量，批价稳定性决定估值修复弹性。", impact: "中性", url: "#" },
  { assetId: "00700.HK", type: "新闻", title: "游戏与广告业务保持韧性", summary: "市场关注新品上线节奏与广告库存变现效率。", impact: "偏利好", url: "#" }
];

export const tasks: Task[] = [
  { id: "task-realtime-refresh", name: "自选/持仓行情刷新", type: "行情", status: "running", schedule: "交易时段每 60 秒", channel: "本地缓存" },
  { id: "task-risk", name: "持仓风险扫描", type: "风险", status: "running", schedule: "刷新后自动运行", channel: "本地日志" },
  { id: "task-analysis-evidence", name: "跟踪标的证据同步", type: "研究数据", status: "idle", schedule: "按需 / 手动", channel: "本地 SQLite" },
  { id: "task-close", name: "每日收盘分析", type: "AI 日报", status: "idle", schedule: "交易日 15:30", channel: "本地报告" },
  { id: "task-publish", name: "研究摘要发布", type: "研究", status: "done", schedule: "交易日 16:10", channel: "本地报告" }
];

export const realtimeRefreshConfig: RealtimeRefreshConfig = {
  enabled: true,
  scope: "positions",
  intervalSeconds: 60,
  tradingHours: "09:30-11:30,13:00-15:00",
  dataSources: ["EastMoney", "AkShare", "Yahoo Finance"],
  retryTimes: 2,
  cacheTtlSeconds: 45,
  tradingDayOnly: true,
  alertOnRisk: true
};

export const refreshStatus: RefreshStatus = {
  running: true,
  mode: "scheduled",
  lastRunAt: `${today} 14:59:18`,
  nextRunAt: `${today} 15:00:18`,
  refreshedAssets: 6,
  failedAssets: 0,
  source: "EastMoney + cache",
  cached: false,
  message: "已刷新自选与持仓 Quote，并重新计算 3 条风险提示。"
};

export const taskLogs: TaskLog[] = [
  {
    id: "log-refresh-145918",
    taskName: "自选/持仓行情刷新",
    scope: "positions",
    status: "success",
    startedAt: `${today} 14:59:18`,
    durationMs: 842,
    source: "EastMoney",
    successCount: 6,
    failedCount: 0,
    message: "Quote、市场快照和风险提示已刷新。"
  },
  {
    id: "log-risk-145920",
    taskName: "持仓风险扫描",
    scope: "positions",
    status: "success",
    startedAt: `${today} 14:59:20`,
    durationMs: 318,
    source: "local-rules",
    successCount: 3,
    failedCount: 0,
    message: "宁德时代触发清仓警戒，沪深300ETF 进入减仓观察。"
  },
  {
    id: "log-refresh-145818",
    taskName: "自选/持仓行情刷新",
    scope: "positions",
    status: "success",
    startedAt: `${today} 14:58:18`,
    durationMs: 1206,
    source: "EastMoney fallback cache",
    successCount: 5,
    failedCount: 1,
    message: "AAPL.US 使用缓存快照，其余标的刷新成功。"
  }
];

export const providerSettings: ProviderSettings = {
  dataSources: [
    { name: "AkShare", enabled: true, health: "ok", latency: "320ms" },
    { name: "Tushare", enabled: false, health: "missing-token", latency: "-" },
    { name: "Yahoo Finance", enabled: true, health: "ok", latency: "410ms" },
    { name: "Baostock", enabled: true, health: "ok", latency: "530ms" },
    { name: "手动 CSV", enabled: true, health: "local", latency: "0ms" }
  ],
  models: [
    { name: "OpenAI Compatible", enabled: true, endpoint: "https://api.example.com/v1" },
    { name: "Ollama", enabled: false, endpoint: "http://localhost:11434" },
    { name: "LM Studio", enabled: false, endpoint: "http://localhost:1234/v1" },
    { name: "DeepSeek Compatible", enabled: false, endpoint: "https://api.deepseek.example/v1" }
  ]
};

export const klineStore: Record<string, KLine[]> = {
  "600519.SH": buildKLines("600519.SH", 1380, 0.0012, 519),
  "300750.SZ": buildKLines("300750.SZ", 180, 0.0016, 750),
  "00700.HK": buildKLines("00700.HK", 350, 0.001, 700),
  "AAPL.US": buildKLines("AAPL.US", 186, 0.0011, 101),
  "510300.SH": buildKLines("510300.SH", 3.82, 0.0008, 300),
  "000001.SZ": buildKLines("000001.SZ", 11.8, 0.0002, 1)
};

export const strategyTemplates = [
  { id: "ma-cross", name: "均线交叉", description: "短均线上穿长均线观察趋势延续，下穿离场。" },
  { id: "macd-trend", name: "MACD 趋势", description: "DIF 上穿 DEA 且柱体转强时进场，柱体转弱离场。" },
  { id: "atr-stop", name: "ATR 止损", description: "突破入场后用波动率止损控制回撤。" },
  { id: "rsi-reversal", name: "RSI 反转", description: "超卖修复作为观察信号，需趋势确认。" },
  { id: "sector-rotation", name: "板块强度轮动", description: "个股强于行业且行业强于大盘时提高优先级。" }
];

export const holdingRiskAlerts: HoldingRiskAlert[] = [
  {
    id: "risk-300750",
    asset: assets[1],
    level: "high",
    action: "清仓警戒",
    price: 211.42,
    changePercent: -1.48,
    anomaly: "盘中放量下跌，距离 205.80 止损位约 2.7%，电池板块资金同步走弱。",
    basis: ["接近止损线", "成交量放大", "板块资金流出"],
    trigger: "若跌破 205.80 且收盘无法收回，原持仓假设失效，优先评估减仓或清仓。",
    invalidation: "重新站回 216.80 且板块资金转正。",
    updatedAt: `${today} 14:55`
  },
  {
    id: "risk-600519",
    asset: assets[0],
    level: "opportunity",
    action: "加仓观察",
    price: 1518.9,
    changePercent: 1.21,
    anomaly: "价格重新站上短期均线，白酒板块分歧收敛，但资金连续性还未确认。",
    basis: ["趋势修复", "未触及止损", "资金等待确认"],
    trigger: "若放量站稳 1530，可进入加仓观察；若跌回 1488 下方则取消加仓计划。",
    invalidation: "放量跌破 20 日均线。",
    updatedAt: `${today} 15:00`
  },
  {
    id: "risk-510300",
    asset: assets[4],
    level: "medium",
    action: "减仓观察",
    price: 4.21,
    changePercent: 0.72,
    anomaly: "宽基 ETF 已接近止盈观察区，继续上涨空间需要指数成交量配合。",
    basis: ["接近止盈区", "指数缩量", "仓位占比较高"],
    trigger: "若冲高接近 4.45 但指数成交量未放大，可考虑分批锁定收益并上移保护线。",
    invalidation: "指数放量突破且行业扩散改善。",
    updatedAt: `${today} 15:00`
  }
];

export const hotRecommendations: HotRecommendation[] = [
  {
    id: "hot-1",
    rank: 1,
    asset: { id: "688981.SH", code: "688981", name: "中芯国际", market: "A股", exchange: "SH", industry: "半导体", pinyin: "zxgj" },
    heatScore: 91,
    changePercent: 8.26,
    moneyFlow: 18.2,
    reason: "半导体方向资金回流，成交额放大，价格突破近 20 日平台。",
    risk: "短线涨幅过大，若次日缩量高开容易回落。",
    action: "等待回踩",
    tags: ["半导体", "放量突破", "高波动"]
  },
  {
    id: "hot-2",
    rank: 2,
    asset: { id: "002475.SZ", code: "002475", name: "立讯精密", market: "A股", exchange: "SZ", industry: "消费电子", pinyin: "lxjm" },
    heatScore: 84,
    changePercent: 6.18,
    moneyFlow: 9.6,
    reason: "消费电子链热度升温，资金从高位方向向低位修复标的扩散。",
    risk: "订单和利润弹性仍需公告验证。",
    action: "复核公告",
    tags: ["消费电子", "低位修复", "公告验证"]
  }
];

export const dailyResearchPublish: DailyResearchPublish = {
  asOf: `${today} 16:10`,
  publishTime: "16:30",
  nextRun: "2026-07-10 16:30",
  status: "published",
  apiEndpoint: "POST /api/research/daily-publish",
  source: "mock",
  tradingDay: today,
  marketSummary: "A股市场震荡，观察资金持续性与行业扩散。",
  holdingSummaries: [
    {
      symbol: "300750.SZ",
      name: "宁德时代",
      industry: "电池",
      action: "风险复核",
      summary: "价格靠近止损观察区，需确认板块资金是否继续流出。",
      keyPoints: ["接近止损", "行业资金偏弱", "公告未见突发利空"]
    },
    {
      symbol: "510300.SH",
      name: "沪深300ETF",
      industry: "宽基ETF",
      action: "止盈跟踪",
      summary: "收益接近目标区，重点观察指数成交量与行业扩散。",
      keyPoints: ["接近止盈", "仓位占比较高", "适合上移保护线"]
    }
  ],
  industryBriefs: [
    {
      industry: "半导体",
      signal: "资金回流",
      direction: "偏强",
      summary: "设备和制造链成交明显放大，适合作为热股筛选方向。",
      risk: "短期涨幅扩大后需防范资金分歧。",
      changePercent: 2.18,
      inflow: 36.5,
      inflowPercent: 4.1,
      strength: 82,
      leaderName: "中芯国际",
      leaderCode: "688981",
      relatedHoldings: []
    },
    {
      industry: "电池",
      signal: "弱修复",
      direction: "震荡",
      summary: "装机量数据改善，但价格竞争仍压制估值修复斜率。",
      risk: "价格竞争和库存变化仍需跟踪。",
      changePercent: 0.48,
      inflow: 4.2,
      inflowPercent: 0.6,
      strength: 58,
      leaderName: "宁德时代",
      leaderCode: "300750",
      relatedHoldings: ["300750.SZ"]
    }
  ],
  stockCandidates: hotRecommendations.map((item) => ({
    rank: item.rank,
    asset: item.asset,
    score: item.heatScore,
    action: item.action,
    reason: item.reason,
    risk: item.risk,
    industry: item.asset.industry || "未分类",
    changePercent: item.changePercent,
    tags: item.tags,
    source: "mock"
  })),
  disclaimer: "候选股票仅用于观察与复盘，不构成投资建议。"
};
