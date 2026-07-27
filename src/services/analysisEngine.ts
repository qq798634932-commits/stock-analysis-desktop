import type { AnalysisReport, Asset, BacktestRun, IndicatorBundle, KLine, Position, Quote, ResearchItem, Signal } from "./types";

export function money(value: number | undefined | null, digits = 2) {
  if (Number.isNaN(value) || value === undefined || value === null) return "-";
  return Number(value).toFixed(digits);
}

export function percent(value: number | undefined | null) {
  if (Number.isNaN(value) || value === undefined || value === null) return "-";
  const sign = value > 0 ? "+" : "";
  return `${sign}${Number(value).toFixed(2)}%`;
}

export function changeClass(value: number | undefined | null) {
  if ((value ?? 0) > 0) return "rise";
  if ((value ?? 0) < 0) return "fall";
  return "flat";
}

function round(value: number, digits = 2) {
  return Number(value.toFixed(digits));
}

function lastValid(values: Array<number | undefined>) {
  for (let index = values.length - 1; index >= 0; index -= 1) {
    const value = values[index];
    if (value !== undefined && !Number.isNaN(value)) return value;
  }
  return undefined;
}

export function sma(values: number[], period: number): Array<number | undefined> {
  return values.map((_, index) => {
    if (index + 1 < period) return undefined;
    const slice = values.slice(index + 1 - period, index + 1);
    return slice.reduce((sum, value) => sum + value, 0) / period;
  });
}

export function ema(values: number[], period: number) {
  const alpha = 2 / (period + 1);
  const output: number[] = [];
  values.forEach((value, index) => {
    if (index === 0) output.push(value);
    else output.push(value * alpha + output[index - 1] * (1 - alpha));
  });
  return output;
}

export function macd(closes: number[]) {
  const ema12 = ema(closes, 12);
  const ema26 = ema(closes, 26);
  const dif = closes.map((_, index) => ema12[index] - ema26[index]);
  const dea = ema(dif, 9);
  const hist = dif.map((value, index) => (value - dea[index]) * 2);
  return { dif, dea, hist };
}

export function rsi(closes: number[], period = 14): Array<number | undefined> {
  const output: Array<number | undefined> = [];
  for (let index = 0; index < closes.length; index += 1) {
    if (index < period) {
      output.push(undefined);
      continue;
    }
    let gains = 0;
    let losses = 0;
    for (let cursor = index - period + 1; cursor <= index; cursor += 1) {
      const diff = closes[cursor] - closes[cursor - 1];
      if (diff >= 0) gains += diff;
      else losses += Math.abs(diff);
    }
    const rs = losses === 0 ? 100 : gains / losses;
    output.push(100 - 100 / (1 + rs));
  }
  return output;
}

export function boll(closes: number[], period = 20, multiplier = 2) {
  const mid = sma(closes, period);
  const upper: Array<number | undefined> = [];
  const lower: Array<number | undefined> = [];
  closes.forEach((_, index) => {
    if (index + 1 < period) {
      upper.push(undefined);
      lower.push(undefined);
      return;
    }
    const slice = closes.slice(index + 1 - period, index + 1);
    const mean = mid[index] ?? 0;
    const variance = slice.reduce((sum, value) => sum + (value - mean) ** 2, 0) / period;
    const std = Math.sqrt(variance);
    upper.push(mean + multiplier * std);
    lower.push(mean - multiplier * std);
  });
  return { mid, upper, lower };
}

export function atr(klines: KLine[], period = 14): Array<number | undefined> {
  const trueRanges = klines.map((row, index) => {
    if (index === 0) return row.high - row.low;
    const previousClose = klines[index - 1].close;
    return Math.max(row.high - row.low, Math.abs(row.high - previousClose), Math.abs(row.low - previousClose));
  });
  return sma(trueRanges, period);
}

export function obv(klines: KLine[]) {
  const output = [0];
  for (let index = 1; index < klines.length; index += 1) {
    const direction = klines[index].close > klines[index - 1].close ? 1 : klines[index].close < klines[index - 1].close ? -1 : 0;
    output.push(output[index - 1] + direction * klines[index].volume);
  }
  return output;
}

export function cci(klines: KLine[], period = 20): Array<number | undefined> {
  const typical = klines.map((row) => (row.high + row.low + row.close) / 3);
  const ma = sma(typical, period);
  return typical.map((value, index) => {
    if (index + 1 < period) return undefined;
    const slice = typical.slice(index + 1 - period, index + 1);
    const meanDeviation = slice.reduce((sum, item) => sum + Math.abs(item - (ma[index] ?? 0)), 0) / period;
    return meanDeviation === 0 ? 0 : (value - (ma[index] ?? 0)) / (0.015 * meanDeviation);
  });
}

export function adx(klines: KLine[], period = 14): Array<number | undefined> {
  const dx = klines.map((row, index) => {
    if (index === 0) return undefined;
    const prev = klines[index - 1];
    const upMove = row.high - prev.high;
    const downMove = prev.low - row.low;
    const plusDm = upMove > downMove && upMove > 0 ? upMove : 0;
    const minusDm = downMove > upMove && downMove > 0 ? downMove : 0;
    const tr = Math.max(row.high - row.low, Math.abs(row.high - prev.close), Math.abs(row.low - prev.close));
    const plusDi = tr === 0 ? 0 : (plusDm / tr) * 100;
    const minusDi = tr === 0 ? 0 : (minusDm / tr) * 100;
    return plusDi + minusDi === 0 ? 0 : (Math.abs(plusDi - minusDi) / (plusDi + minusDi)) * 100;
  });
  return sma(dx.map((value) => value ?? 0), period);
}

function calcVolatility(closes: number[]) {
  if (closes.length < 2) return 0;
  const returns: number[] = [];
  for (let index = 1; index < closes.length; index += 1) {
    returns.push((closes[index] - closes[index - 1]) / closes[index - 1]);
  }
  const mean = returns.reduce((sum, value) => sum + value, 0) / returns.length;
  const variance = returns.reduce((sum, value) => sum + (value - mean) ** 2, 0) / returns.length;
  return Math.sqrt(variance * 252);
}

function calcMaxDrawdown(closes: number[]) {
  let peak = closes[0];
  let maxDrawdown = 0;
  closes.forEach((close) => {
    peak = Math.max(peak, close);
    maxDrawdown = Math.min(maxDrawdown, (close - peak) / peak);
  });
  return Math.abs(maxDrawdown);
}

export function buildIndicators(klines: KLine[]): IndicatorBundle {
  const closes = klines.map((row) => row.close);
  const volumes = klines.map((row) => row.volume);
  const ma5 = sma(closes, 5);
  const ma20 = sma(closes, 20);
  const ma60 = sma(closes, 60);
  const ema20 = ema(closes, 20);
  const macdResult = macd(closes);
  const rsi14 = rsi(closes, 14);
  const bollResult = boll(closes);
  const atr14 = atr(klines, 14);
  const obvResult = obv(klines);
  const cci20 = cci(klines, 20);
  const adx14 = adx(klines, 14);
  const volumeMa5 = sma(volumes, 5);
  const latestClose = closes[closes.length - 1] ?? 0;
  const recentHigh = Math.max(...klines.slice(-30).map((row) => row.high));
  const recentLow = Math.min(...klines.slice(-30).map((row) => row.low));

  return {
    series: { ma5, ma20, ma60, ema20, macd: macdResult, rsi14, boll: bollResult, atr14, obv: obvResult, cci20, adx14, volumeMa5 },
    latest: {
      ma5: round(lastValid(ma5) ?? latestClose),
      ma20: round(lastValid(ma20) ?? latestClose),
      ma60: round(lastValid(ma60) ?? latestClose),
      ema20: round(lastValid(ema20) ?? latestClose),
      macdDif: round(lastValid(macdResult.dif) ?? 0, 3),
      macdDea: round(lastValid(macdResult.dea) ?? 0, 3),
      macdHist: round(lastValid(macdResult.hist) ?? 0, 3),
      rsi14: round(lastValid(rsi14) ?? 50, 2),
      atr14: round(lastValid(atr14) ?? 0, 2),
      cci20: round(lastValid(cci20) ?? 0, 2),
      adx14: round(lastValid(adx14) ?? 0, 2),
      obv: Math.round(lastValid(obvResult) ?? 0),
      support: round(recentLow),
      resistance: round(recentHigh),
      volatility: round(calcVolatility(closes.slice(-30)) * 100, 2),
      maxDrawdown: round(calcMaxDrawdown(closes) * 100, 2)
    }
  };
}

export function generateSignals(asset: Asset, quote: Quote, klines: KLine[], sectorStrength = 60): Signal[] {
  const indicators = buildIndicators(klines);
  const closes = klines.map((row) => row.close);
  const last = closes.length - 1;
  const previous = last - 1;
  const signals: Signal[] = [];
  const now = new Date().toISOString();
  const latest = indicators.latest;

  const add = (signalType: string, direction: Signal["direction"], strength: number, reason: string, triggerPrice: number, invalidPrice: number) => {
    signals.push({
      signal_type: signalType,
      direction,
      strength,
      reason,
      trigger_price: round(triggerPrice),
      invalid_price: round(invalidPrice),
      created_at: now,
      data_timestamp: quote.fetchedAt
    });
  };

  const ma5 = indicators.series.ma5;
  const ma20 = indicators.series.ma20;
  if ((ma5[previous] ?? 0) < (ma20[previous] ?? 0) && (ma5[last] ?? 0) >= (ma20[last] ?? 0)) {
    add("均线金叉", "watch_buy", 72, "MA5 上穿 MA20，短期趋势开始强于中期趋势。", quote.price, latest.support);
  }
  if ((ma5[previous] ?? 0) > (ma20[previous] ?? 0) && (ma5[last] ?? 0) <= (ma20[last] ?? 0)) {
    add("均线死叉", "watch_sell", 70, "MA5 下穿 MA20，短期动能转弱。", quote.price, latest.resistance);
  }

  const macdValue = indicators.series.macd;
  if (macdValue.dif[previous] < macdValue.dea[previous] && macdValue.dif[last] >= macdValue.dea[last]) {
    add("MACD 金叉", "watch_buy", 68, "DIF 上穿 DEA，需成交量继续确认。", quote.price, latest.support);
  }
  if (latest.rsi14 > 72) add("RSI 超买", "risk", 62, "RSI 高于 72，短期追高风险上升。", quote.price, latest.ma20);
  if (latest.rsi14 < 30) add("RSI 超卖", "watch_buy", 58, "RSI 低于 30，存在修复观察价值，但需要趋势确认。", quote.price, latest.support);

  const bollValue = indicators.series.boll;
  if (quote.price > (bollValue.upper[last] ?? Number.POSITIVE_INFINITY)) add("BOLL 突破", "watch_buy", 64, "收盘价突破布林上轨，若放量可观察趋势延续。", quote.price, latest.ma20);
  if (quote.price < (bollValue.lower[last] ?? Number.NEGATIVE_INFINITY)) add("BOLL 跌破", "risk", 66, "价格跌破布林下轨，需警惕波动放大。", quote.price, latest.ma20);

  const latestVolume = klines[last].volume;
  const volumeMa5 = indicators.series.volumeMa5[last] || latestVolume;
  if (latestVolume > volumeMa5 * 1.6 && quote.price > latest.ma20) {
    add("放量突破", "watch_buy", 78, "成交量显著高于 5 日均量，且价格位于 MA20 上方。", quote.price, latest.ma20 - latest.atr14);
  }

  if (latest.atr14 > 0) {
    add("ATR 止损", "risk_control", 60, "用近期波动率设置观察止损，防止单日噪声误判。", quote.price, quote.price - latest.atr14 * 2);
  }

  if (sectorStrength >= 75 && quote.changePercent > 0) {
    add("个股强于行业", "watch_buy", 74, `${asset.industry} 板块强度较高，个股同步上涨。`, quote.price, latest.ma20);
  }

  if (signals.length === 0) {
    add("趋势观察", "neutral", 50, "主要指标未形成强共振，先保持观察。", quote.price, latest.support);
  }

  return signals;
}

export function runBacktest(asset: Asset, klines: KLine[], config: { strategy?: string; feeRate?: number; slippage?: number; initialCash?: number; maxHoldingDays?: number } = {}): BacktestRun {
  const strategy = config.strategy || "ma-cross";
  const feeRate = Number(config.feeRate ?? 0.0003);
  const slippage = Number(config.slippage ?? 0.001);
  const initialCash = Number(config.initialCash ?? 100000);
  const maxHoldingDays = Number(config.maxHoldingDays ?? 40);
  const indicators = buildIndicators(klines);
  let cash = initialCash;
  let shares = 0;
  let entryPrice = 0;
  let entryIndex = 0;
  const trades: BacktestRun["trades"] = [];
  const equityCurve: BacktestRun["equityCurve"] = [];

  for (let index = 61; index < klines.length; index += 1) {
    const row = klines[index];
    const previous = index - 1;
    const buySignal = shouldBuy(strategy, indicators, index, previous, row);
    const sellSignal = shouldSell(strategy, indicators, index, previous, row, entryPrice, index - entryIndex, maxHoldingDays);

    if (shares === 0 && buySignal) {
      const buyPrice = row.close * (1 + slippage);
      shares = Math.floor(cash / buyPrice / 100) * 100;
      if (shares > 0) {
        const cost = shares * buyPrice * (1 + feeRate);
        cash -= cost;
        entryPrice = buyPrice;
        entryIndex = index;
        trades.push({ date: row.date, side: "buy", price: round(buyPrice), quantity: shares, reason: buySignal });
      }
    } else if (shares > 0 && sellSignal) {
      const sellPrice = row.close * (1 - slippage);
      const income = shares * sellPrice * (1 - feeRate);
      const pnl = income - shares * entryPrice;
      cash += income;
      trades.push({ date: row.date, side: "sell", price: round(sellPrice), quantity: shares, pnl: round(pnl), reason: sellSignal });
      shares = 0;
      entryPrice = 0;
      entryIndex = 0;
    }

    const equity = cash + shares * row.close;
    equityCurve.push({ date: row.date, value: round(equity, 2) });
  }

  const lastClose = klines[klines.length - 1].close;
  const finalValue = cash + shares * lastClose;
  const closedTrades = trades.filter((trade) => trade.side === "sell");
  const wins = closedTrades.filter((trade) => (trade.pnl ?? 0) > 0);
  const losses = closedTrades.filter((trade) => (trade.pnl ?? 0) <= 0);
  const totalProfit = wins.reduce((sum, trade) => sum + (trade.pnl ?? 0), 0);
  const totalLoss = Math.abs(losses.reduce((sum, trade) => sum + (trade.pnl ?? 0), 0));
  const returns = equityCurve.map((point) => point.value);

  return {
    assetId: asset.id,
    assetName: asset.name,
    strategy,
    metrics: {
      totalReturn: round(((finalValue - initialCash) / initialCash) * 100, 2),
      maxDrawdown: round(calcMaxDrawdown(returns) * 100, 2),
      winRate: closedTrades.length ? round((wins.length / closedTrades.length) * 100, 2) : 0,
      profitFactor: totalLoss === 0 ? round(totalProfit || 0) : round(totalProfit / totalLoss, 2),
      tradeCount: trades.length,
      holdingDaysAvg: closedTrades.length ? round((trades.length / 2) * 8, 1) : 0,
      sharpe: calcSharpe(equityCurve)
    },
    trades,
    equityCurve,
    dataTimestamp: klines[klines.length - 1].fetchedAt
  };
}

function shouldBuy(strategy: string, indicators: IndicatorBundle, index: number, previous: number, row: KLine) {
  const ma5 = indicators.series.ma5;
  const ma20 = indicators.series.ma20;
  const macdValue = indicators.series.macd;
  const atr14 = indicators.series.atr14;
  const rsi14 = indicators.series.rsi14;

  if (strategy === "ma-cross" && (ma5[previous] ?? 0) < (ma20[previous] ?? 0) && (ma5[index] ?? 0) >= (ma20[index] ?? 0)) return "MA5 上穿 MA20";
  if (strategy === "macd-trend" && macdValue.dif[previous] < macdValue.dea[previous] && macdValue.dif[index] >= macdValue.dea[index]) return "MACD 金叉";
  if (strategy === "atr-stop" && row.close > (ma20[index] ?? 0) && (atr14[index] ?? 0) > 0 && row.close > row.open) return "突破 MA20 后启用 ATR 止损";
  if (strategy === "rsi-reversal" && (rsi14[index] ?? 0) < 32 && row.close > row.open) return "RSI 超卖后阳线修复";
  return "";
}

function shouldSell(strategy: string, indicators: IndicatorBundle, index: number, previous: number, row: KLine, entryPrice: number, holdingDays: number, maxHoldingDays: number) {
  const ma5 = indicators.series.ma5;
  const ma20 = indicators.series.ma20;
  const macdValue = indicators.series.macd;
  const atr14 = indicators.series.atr14;
  const rsi14 = indicators.series.rsi14;
  if (holdingDays >= maxHoldingDays) return "达到最大持仓天数";
  if (entryPrice > 0 && atr14[index] && row.close < entryPrice - (atr14[index] ?? 0) * 2) return "ATR 止损触发";
  if (strategy === "ma-cross" && (ma5[previous] ?? 0) > (ma20[previous] ?? 0) && (ma5[index] ?? 0) <= (ma20[index] ?? 0)) return "MA5 下穿 MA20";
  if (strategy === "macd-trend" && macdValue.hist[index] < 0 && macdValue.hist[previous] >= 0) return "MACD 柱体转弱";
  if (strategy === "rsi-reversal" && (rsi14[index] ?? 0) > 62) return "RSI 修复到高位";
  return "";
}

function calcSharpe(equityCurve: BacktestRun["equityCurve"]) {
  if (equityCurve.length < 3) return 0;
  const returns: number[] = [];
  for (let index = 1; index < equityCurve.length; index += 1) {
    returns.push((equityCurve[index].value - equityCurve[index - 1].value) / equityCurve[index - 1].value);
  }
  const mean = returns.reduce((sum, value) => sum + value, 0) / returns.length;
  const variance = returns.reduce((sum, value) => sum + (value - mean) ** 2, 0) / returns.length;
  const std = Math.sqrt(variance);
  return std === 0 ? 0 : round((mean / std) * Math.sqrt(252), 2);
}

export function analyzeStock(asset: Asset, quote: Quote, klines: KLine[], items: ResearchItem[] = [], position?: Position): AnalysisReport {
  const indicators = buildIndicators(klines);
  const latest = indicators.latest;
  const sectorScore = quote.changePercent > 0 ? 16 : 8;
  const trendScore = latest.ma5 > latest.ma20 ? 25 : latest.ma20 > latest.ma60 ? 16 : 8;
  const momentumScore = latest.macdHist > 0 ? 18 : 9;
  const riskPenalty = latest.rsi14 > 75 || latest.maxDrawdown > 22 ? 10 : 0;
  const score = Math.max(0, Math.min(100, Math.round(42 + trendScore + momentumScore + sectorScore - riskPenalty)));
  const trend = score >= 72 ? "强势" : score >= 52 ? "震荡" : "弱势";
  const signals = generateSignals(asset, quote, klines);
  const costText = position ? `当前价较持仓成本 ${position.cost} 的浮动为 ${percent(((quote.price - position.cost) / position.cost) * 100)}。` : "未录入持仓成本，仓位建议只做观察。";
  const evidence = (dimension: "技术面" | "基本面" | "资金面" | "消息面", id: string, label: string, value: string, direction: "positive" | "neutral" | "negative" = "neutral") => ({
    id,
    dimension,
    label,
    value,
    direction,
    source: "mock",
    dataTime: quote.fetchedAt,
    cached: false
  });

  return {
    assetId: asset.id,
    title: `${asset.name} 结构化分析`,
    score,
    trend,
    confidence: score >= 72 ? 76 : score >= 52 ? 64 : 55,
    coverage: { coveredDimensions: 4, totalDimensions: 4, percent: 100, missingDimensions: [], scoreAllowed: true },
    dataTimestamp: quote.fetchedAt,
    sections: [
      {
        name: "技术面", status: "available", conclusion: `${asset.name} 当前位于 MA20 ${quote.price >= latest.ma20 ? "上方" : "下方"}。`,
        evidence: [evidence("技术面", "ma5", "MA5", String(latest.ma5)), evidence("技术面", "ma20", "MA20", String(latest.ma20)), evidence("技术面", "macd", "MACD 柱", String(latest.macdHist))],
        sources: ["mock"], dataTime: quote.fetchedAt, cached: false
      },
      {
        name: "基本面", status: "available", conclusion: `演示估值 PE ${quote.pe}、PB ${quote.pb}。`,
        evidence: [evidence("基本面", "pe", "PE", String(quote.pe)), evidence("基本面", "pb", "PB", String(quote.pb))],
        sources: ["mock"], dataTime: quote.fetchedAt, cached: false
      },
      {
        name: "资金面", status: "available", conclusion: `演示成交额 ${quote.amount} 亿，换手率 ${quote.turnover}%。`,
        evidence: [evidence("资金面", "change", "涨跌幅", percent(quote.changePercent)), evidence("资金面", "amount", "成交额", `${quote.amount} 亿`)],
        sources: ["mock"], dataTime: quote.fetchedAt, cached: false
      },
      {
        name: "消息面", status: items.length ? "available" : "confirmed_empty",
        conclusion: items.length ? items[0].summary : "Mock 会话确认无演示事件。",
        evidence: items.length
          ? items.slice(0, 3).map((item, index) => evidence("消息面", `item-${index}`, item.type, item.title))
          : [evidence("消息面", "message-check", "事件检查", "确认无事件")],
        sources: ["mock"], dataTime: quote.fetchedAt, cached: false
      }
    ],
    risks: [
      `跌破 ${latest.support} 后短期结构转弱。`,
      latest.rsi14 > 70 ? "RSI 偏高，追涨性价比下降。" : "当前动能未过热，但仍需观察成交量。",
      "当前为 Mock 会话，所有结论仅用于界面演示，不构成投资建议。"
    ],
    triggers: signals.slice(0, 3).map((signal) => `${signal.signal_type}：${signal.reason}`),
    invalidConditions: [`收盘跌破 ${latest.support}`, "放量下跌且 MACD 柱体持续转负", "行业强度明显弱于大盘"],
    checklist: ["确认最新公告和财报是否有突发变化", "观察成交量是否高于 5 日均量", "根据自己的持仓成本设置分批止损/止盈", costText],
    signals,
    narrativePolicy: "AI 只能总结 sections.evidence 中的结构化证据。"
  };
}

export function exportMarkdownReport(stockReport: AnalysisReport, backtest: BacktestRun) {
  const stockSections = stockReport.sections.map((section) => {
    const evidenceText = section.evidence.map((item) => `${item.label}: ${item.value}${item.unit || ""} [${item.source} / ${item.dataTime}]`).join("；");
    return `## ${section.name} [${section.status}]\n${section.conclusion}\n\n证据：${evidenceText || "无"}`;
  }).join("\n\n");
  const overallText = stockReport.overallAnalysis
    ? `## 四维综合结论\n${stockReport.overallAnalysis.conclusion}\n\n**投资观察判断：** ${stockReport.overallAnalysis.investmentJudgment}\n\n`
    : "";
  return `# ${stockReport.title}

- 综合评分：${stockReport.score ?? "数据覆盖不足，未生成"}
- 趋势判断：${stockReport.trend}
- 置信度：${stockReport.confidence}
- 数据覆盖率：${stockReport.coverage.percent}%
- 数据时间：${stockReport.dataTimestamp}

${overallText}
${stockSections}

## 风险点
${stockReport.risks.map((item) => `- ${item}`).join("\n")}

## 触发条件
${stockReport.triggers.map((item) => `- ${item}`).join("\n")}

## 失效条件
${stockReport.invalidConditions.map((item) => `- ${item}`).join("\n")}

## 回测摘要
- 策略：${backtest.strategy}
- 总收益：${backtest.metrics.totalReturn}%
- 最大回撤：${backtest.metrics.maxDrawdown}%
- 胜率：${backtest.metrics.winRate}%

> 本报告基于本地已保存的数据与规则计算；数据源不可用时会明确标注。仅供研究，不构成投资建议。`;
}
