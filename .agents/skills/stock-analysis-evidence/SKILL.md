---
name: stock-analysis-evidence
description: Enforce the stock-analysis-desktop four-dimension evidence workflow for technical, fundamental, money-flow, and message analysis. Use when implementing, reviewing, testing, or generating a single-stock evidence report, score breakdown, evidence cache, event merge, or AI summary in this project.
---

# Stock Analysis Evidence

Apply this workflow to project code and report generation. Treat the Skill as a process contract; implement every runtime rule in the Go backend or Python sidecar. Never use prompts as the only enforcement layer.

## Execution order

1. Resolve the asset from SQLite. Process only the current asset, watchlist assets, or held assets.
2. Load real structured evidence from configured read-only sources or an existing real SQLite cache.
3. Record source, source URL, report period or trading day, fetch time, unit, raw value, judgment rule, direction, quality status, and score contribution.
4. Mark missing, stale, conflicting, or unverified facts explicitly. Never convert missing values to zero.
5. Merge duplicate message events before scoring.
6. Score each valid dimension from its evidence contributions.
7. Build the overall score from four 25% base weights. Keep an invalid dimension `null`; never treat it as zero.
8. Return `evidenceConfidence` separately from the score.
9. Let AI summarize only the returned structured evidence and citations.

## Dimension rules

### Technical

- Use exactly four independent groups: trend, momentum, volume-price, and risk position.
- Count each group once. Do not penalize correlated moving averages, MACD, KDJ, RSI, and price position repeatedly.
- Treat RSI oversold as trend risk plus a repair observation condition. Never describe it as a confirmed reversal.
- Keep the actual trading day separate from fetch time.

### Fundamental

- Analyze growth, profit quality, cash flow, balance sheet, and valuation.
- Check revenue, attributable net profit, deducted non-recurring profit, operating cash flow, ROE, gross margin, and debt ratio.
- Mark an earnings forecast as unaudited.
- Never write “超预期” unless a traceable consensus estimate is present in structured evidence.

### Money flow

- Require an explicit trading day. Without it, return the dimension as `null` for scoring.
- Use daily and continuous 3/5/10-trading-day net flow, net-flow-to-turnover ratio, and flow-price divergence.
- If only one day is available, return a prompt-only observation and no score.

### Messages

- Apply source priority: official announcement, statutory disclosure, authoritative financial media, ordinary news.
- Merge an announcement and its reposts into one event. Score the event once.
- Read announcement body evidence before assigning direction. If body evidence is unavailable, mark it unverified and neutral.
- Distinguish confirmed facts, unaudited forecasts, media summaries, and unverified information.

## Quality gates

Reject or null a dimension when required time, source, or evidence quality is missing. Preserve conflicts rather than choosing an unsupported value. Ensure every scored evidence item has a non-null contribution and that:

```text
dimension raw score = 50 + sum(item scoreContribution)
overall score = sum(dimension raw score * normalized valid weight)
```

Before completion, run the 奥普光电 `002338.SZ` regression:

- Merge the half-year earnings forecast announcement and news into one positive, unaudited event.
- Merge the controlling-shareholder reduction announcement and news into one negative event.
- Do not count the reduction twice.
- Do not score money-flow evidence without a trading day.
- Do not double-penalize correlated technical indicators.

Run the existing Go, Python, frontend type, and production build checks. Do not package the formal desktop application unless explicitly requested.
