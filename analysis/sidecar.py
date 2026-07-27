from __future__ import annotations

import argparse
import json
import math
import statistics
import sys
from datetime import datetime
from typing import Any


DISCLAIMER = "仅供研究，不构成投资建议"


def round_value(value: float | int | None, digits: int = 2) -> float:
    if value is None or isinstance(value, bool):
        return 0.0
    if isinstance(value, float) and (math.isnan(value) or math.isinf(value)):
        return 0.0
    return round(float(value), digits)


def last_valid(values: list[float | None], default: float = 0) -> float:
    for value in reversed(values):
        if value is not None and not math.isnan(value):
            return float(value)
    return default


def sma(values: list[float], period: int) -> list[float | None]:
    output: list[float | None] = []
    for index, _ in enumerate(values):
        if index + 1 < period:
            output.append(None)
            continue
        window = values[index + 1 - period : index + 1]
        output.append(sum(window) / period)
    return output


def ema(values: list[float], period: int) -> list[float]:
    if not values:
        return []
    alpha = 2 / (period + 1)
    output = [float(values[0])]
    for value in values[1:]:
        output.append(float(value) * alpha + output[-1] * (1 - alpha))
    return output


def macd(closes: list[float]) -> dict[str, list[float]]:
    ema12 = ema(closes, 12)
    ema26 = ema(closes, 26)
    dif = [a - b for a, b in zip(ema12, ema26)]
    dea = ema(dif, 9)
    hist = [(value - dea[index]) * 2 for index, value in enumerate(dif)]
    return {"dif": dif, "dea": dea, "hist": hist}


def rsi(closes: list[float], period: int = 14) -> list[float | None]:
    output: list[float | None] = []
    for index, _ in enumerate(closes):
        if index < period:
            output.append(None)
            continue
        gains = 0.0
        losses = 0.0
        for cursor in range(index - period + 1, index + 1):
            diff = closes[cursor] - closes[cursor - 1]
            if diff >= 0:
                gains += diff
            else:
                losses += abs(diff)
        rs = 100 if losses == 0 else gains / losses
        output.append(100 - 100 / (1 + rs))
    return output


def boll(closes: list[float], period: int = 20, multiplier: float = 2) -> dict[str, list[float | None]]:
    mid = sma(closes, period)
    upper: list[float | None] = []
    lower: list[float | None] = []
    for index, _ in enumerate(closes):
        if index + 1 < period or mid[index] is None:
            upper.append(None)
            lower.append(None)
            continue
        window = closes[index + 1 - period : index + 1]
        mean = float(mid[index])
        std = statistics.pstdev(window)
        upper.append(mean + multiplier * std)
        lower.append(mean - multiplier * std)
    return {"mid": mid, "upper": upper, "lower": lower}


def atr(klines: list[dict[str, Any]], period: int = 14) -> list[float | None]:
    true_ranges: list[float] = []
    for index, row in enumerate(klines):
        high = float(row["high"])
        low = float(row["low"])
        if index == 0:
            true_ranges.append(high - low)
            continue
        previous_close = float(klines[index - 1]["close"])
        true_ranges.append(max(high - low, abs(high - previous_close), abs(low - previous_close)))
    return sma(true_ranges, period)


def obv(klines: list[dict[str, Any]]) -> list[float]:
    if not klines:
        return []
    output = [0.0]
    for index in range(1, len(klines)):
        close = float(klines[index]["close"])
        previous = float(klines[index - 1]["close"])
        direction = 1 if close > previous else -1 if close < previous else 0
        output.append(output[-1] + direction * float(klines[index]["volume"]))
    return output


def cci(klines: list[dict[str, Any]], period: int = 20) -> list[float | None]:
    typical = [(float(row["high"]) + float(row["low"]) + float(row["close"])) / 3 for row in klines]
    ma = sma(typical, period)
    output: list[float | None] = []
    for index, value in enumerate(typical):
        if index + 1 < period or ma[index] is None:
            output.append(None)
            continue
        window = typical[index + 1 - period : index + 1]
        mean_deviation = sum(abs(item - float(ma[index])) for item in window) / period
        output.append(0 if mean_deviation == 0 else (value - float(ma[index])) / (0.015 * mean_deviation))
    return output


def adx(klines: list[dict[str, Any]], period: int = 14) -> list[float | None]:
    dx: list[float] = []
    for index, row in enumerate(klines):
        if index == 0:
            dx.append(0)
            continue
        prev = klines[index - 1]
        up_move = float(row["high"]) - float(prev["high"])
        down_move = float(prev["low"]) - float(row["low"])
        plus_dm = up_move if up_move > down_move and up_move > 0 else 0
        minus_dm = down_move if down_move > up_move and down_move > 0 else 0
        tr = max(
            float(row["high"]) - float(row["low"]),
            abs(float(row["high"]) - float(prev["close"])),
            abs(float(row["low"]) - float(prev["close"])),
        )
        plus_di = 0 if tr == 0 else plus_dm / tr * 100
        minus_di = 0 if tr == 0 else minus_dm / tr * 100
        dx.append(0 if plus_di + minus_di == 0 else abs(plus_di - minus_di) / (plus_di + minus_di) * 100)
    return sma(dx, period)


def kdj(klines: list[dict[str, Any]], period: int = 9) -> dict[str, list[float | None]]:
    k_values: list[float | None] = []
    d_values: list[float | None] = []
    j_values: list[float | None] = []
    k_prev = 50.0
    d_prev = 50.0
    for index, row in enumerate(klines):
        if index + 1 < period:
            k_values.append(None)
            d_values.append(None)
            j_values.append(None)
            continue
        window = klines[index + 1 - period : index + 1]
        low = min(float(item["low"]) for item in window)
        high = max(float(item["high"]) for item in window)
        rsv = 50 if high == low else (float(row["close"]) - low) / (high - low) * 100
        k_now = (2 / 3) * k_prev + (1 / 3) * rsv
        d_now = (2 / 3) * d_prev + (1 / 3) * k_now
        j_now = 3 * k_now - 2 * d_now
        k_prev = k_now
        d_prev = d_now
        k_values.append(k_now)
        d_values.append(d_now)
        j_values.append(j_now)
    return {"k": k_values, "d": d_values, "j": j_values}


def vwap(klines: list[dict[str, Any]]) -> list[float]:
    output: list[float] = []
    total_amount = 0.0
    total_volume = 0.0
    for row in klines:
        volume = float(row["volume"])
        typical = (float(row["high"]) + float(row["low"]) + float(row["close"])) / 3
        total_amount += typical * volume
        total_volume += volume
        output.append(typical if total_volume == 0 else total_amount / total_volume)
    return output


def calc_volatility(closes: list[float]) -> float:
    if len(closes) < 2:
        return 0
    returns = [(closes[index] - closes[index - 1]) / closes[index - 1] for index in range(1, len(closes)) if closes[index - 1] != 0]
    if not returns:
        return 0
    mean = sum(returns) / len(returns)
    variance = sum((value - mean) ** 2 for value in returns) / len(returns)
    return math.sqrt(variance * 252)


def calc_max_drawdown(values: list[float]) -> float:
    if not values:
        return 0
    peak = values[0]
    max_drawdown = 0.0
    for value in values:
        peak = max(peak, value)
        if peak:
            max_drawdown = min(max_drawdown, (value - peak) / peak)
    return abs(max_drawdown)


def calc_sharpe(equity_curve: list[dict[str, Any]]) -> float:
    if len(equity_curve) < 3:
        return 0
    returns = []
    for index in range(1, len(equity_curve)):
        previous = float(equity_curve[index - 1]["value"])
        if previous:
            returns.append((float(equity_curve[index]["value"]) - previous) / previous)
    if not returns:
        return 0
    mean = sum(returns) / len(returns)
    variance = sum((value - mean) ** 2 for value in returns) / len(returns)
    std = math.sqrt(variance)
    return 0 if std == 0 else round_value((mean / std) * math.sqrt(252), 2)


def build_snapshot(klines: list[dict[str, Any]]) -> dict[str, Any]:
    closes = [float(row["close"]) for row in klines]
    volumes = [float(row["volume"]) for row in klines]
    ma5 = sma(closes, 5)
    ma20 = sma(closes, 20)
    ma60 = sma(closes, 60)
    ema20 = ema(closes, 20)
    macd_result = macd(closes)
    rsi14 = rsi(closes, 14)
    boll_result = boll(closes, 20, 2)
    atr14 = atr(klines, 14)
    obv_result = obv(klines)
    cci20 = cci(klines, 20)
    adx14 = adx(klines, 14)
    kdj_result = kdj(klines, 9)
    vwap_result = vwap(klines)
    volume_ma5 = sma(volumes, 5)
    latest_close = closes[-1] if closes else 0
    recent = klines[-30:] if len(klines) >= 30 else klines
    recent_high = max(float(row["high"]) for row in recent) if recent else latest_close
    recent_low = min(float(row["low"]) for row in recent) if recent else latest_close
    latest = {
        "ma5": round_value(last_valid(ma5, latest_close)),
        "ma20": round_value(last_valid(ma20, latest_close)),
        "ma60": round_value(last_valid(ma60, latest_close)),
        "ema20": round_value(last_valid(ema20, latest_close)),
        "macdDif": round_value(last_valid(macd_result["dif"], 0), 3),
        "macdDea": round_value(last_valid(macd_result["dea"], 0), 3),
        "macdHist": round_value(last_valid(macd_result["hist"], 0), 3),
        "rsi14": round_value(last_valid(rsi14, 50), 2),
        "kdjK": round_value(last_valid(kdj_result["k"], 50), 2),
        "kdjD": round_value(last_valid(kdj_result["d"], 50), 2),
        "kdjJ": round_value(last_valid(kdj_result["j"], 50), 2),
        "atr14": round_value(last_valid(atr14, 0), 2),
        "cci20": round_value(last_valid(cci20, 0), 2),
        "adx14": round_value(last_valid(adx14, 0), 2),
        "obv": round(last_valid(obv_result, 0)),
        "vwap": round_value(last_valid(vwap_result, latest_close), 2),
        "support": round_value(recent_low),
        "resistance": round_value(recent_high),
        "volatility": round_value(calc_volatility(closes[-30:]) * 100, 2),
        "maxDrawdown": round_value(calc_max_drawdown(closes) * 100, 2),
    }
    return {
        "series": {
            "ma5": ma5,
            "ma20": ma20,
            "ma60": ma60,
            "ema20": ema20,
            "macd": macd_result,
            "rsi14": rsi14,
            "boll": boll_result,
            "atr14": atr14,
            "obv": obv_result,
            "cci20": cci20,
            "adx14": adx14,
            "kdj": kdj_result,
            "vwap": vwap_result,
            "volumeMa5": volume_ma5,
        },
        "latest": latest,
    }


def indicator_values(payload: dict[str, Any]) -> dict[str, Any]:
    asset_id = payload.get("assetId") or payload.get("asset", {}).get("id", "")
    period = payload.get("period", "日线")
    klines = payload["klines"]
    requested = [item.upper() for item in payload.get("indicators") or ["MA", "EMA", "MACD", "RSI", "KDJ", "BOLL", "ATR", "ADX", "CCI", "OBV", "VWAP"]]
    snapshot = build_snapshot(klines)
    latest = snapshot["latest"]
    last_row = klines[-1]
    fetched_at = last_row.get("fetchedAt") or datetime.now().isoformat()
    common = {
        "assetId": asset_id,
        "period": period,
        "source": "python_sidecar",
        "fetchedAt": fetched_at,
        "tradingDay": last_row.get("tradingDay", last_row.get("date", "")),
        "cached": False,
        "cacheExpireAt": last_row.get("cacheExpireAt", ""),
    }
    rows: list[dict[str, Any]] = []

    def add(name: str, value: Any, explanation: str) -> None:
        rows.append({**common, "name": name, "value": value, "explanation": explanation})

    if "MA" in requested:
        add("MA", {"ma5": latest["ma5"], "ma20": latest["ma20"], "ma60": latest["ma60"]}, "均线用于判断短中长期趋势是否同向。")
    if "EMA" in requested:
        add("EMA", {"ema20": latest["ema20"]}, "EMA 对近期价格更敏感，用于观察趋势变化速度。")
    if "MACD" in requested:
        add("MACD", {"dif": latest["macdDif"], "dea": latest["macdDea"], "hist": latest["macdHist"]}, "MACD 柱体反映趋势动能变化。")
    if "RSI" in requested:
        add("RSI", latest["rsi14"], "RSI 高位提示追涨风险，低位只代表修复观察，不代表确定反转。")
    if "KDJ" in requested:
        add("KDJ", {"k": latest["kdjK"], "d": latest["kdjD"], "j": latest["kdjJ"]}, "KDJ 用于观察短线超买超卖和转折敏感度。")
    if "BOLL" in requested:
        add("BOLL", {"support": latest["support"], "resistance": latest["resistance"]}, "布林与近端高低点共同用于识别波动边界。")
    if "ATR" in requested:
        add("ATR", latest["atr14"], "ATR 用于设置波动率风控位，避免用固定比例处理不同波动标的。")
    if "ADX" in requested:
        add("ADX", latest["adx14"], "ADX 衡量趋势强度，不直接判断方向。")
    if "CCI" in requested:
        add("CCI", latest["cci20"], "CCI 用于观察价格偏离典型价格均值的程度。")
    if "OBV" in requested:
        add("OBV", latest["obv"], "OBV 观察量价累积方向。")
    if "VWAP" in requested:
        add("VWAP", latest["vwap"], "VWAP 用于观察成交量加权均价附近的成本带。")
    snapshot["values"] = rows
    snapshot["source"] = "python_sidecar"
    snapshot["fetchedAt"] = fetched_at
    snapshot["tradingDay"] = common["tradingDay"]
    snapshot["cached"] = False
    snapshot["cacheExpireAt"] = common["cacheExpireAt"]
    return snapshot


def crossed_up(prev_a: Any, prev_b: Any, now_a: Any, now_b: Any) -> bool:
    return None not in (prev_a, prev_b, now_a, now_b) and float(prev_a) < float(prev_b) and float(now_a) >= float(now_b)


def crossed_down(prev_a: Any, prev_b: Any, now_a: Any, now_b: Any) -> bool:
    return None not in (prev_a, prev_b, now_a, now_b) and float(prev_a) > float(prev_b) and float(now_a) <= float(now_b)


def generate_signals(payload: dict[str, Any]) -> list[dict[str, Any]]:
    asset = payload.get("asset") or {"id": payload.get("assetId", ""), "name": payload.get("assetId", ""), "industry": ""}
    quote = payload.get("quote") or {}
    klines = payload["klines"]
    snapshot = build_snapshot(klines)
    latest = snapshot["latest"]
    series = snapshot["series"]
    last = len(klines) - 1
    previous = max(0, last - 1)
    price = float(quote.get("price") or klines[-1]["close"])
    now = datetime.now().isoformat()
    data_timestamp = quote.get("fetchedAt") or klines[-1].get("fetchedAt") or now
    market_meta = {
        "source": "python_sidecar",
        "fetchedAt": data_timestamp,
        "tradingDay": klines[-1].get("date") or klines[-1].get("tradingDay") or quote.get("tradingDay", ""),
        "cached": False,
        "cacheExpireAt": quote.get("cacheExpireAt") or klines[-1].get("cacheExpireAt", ""),
    }
    signals: list[dict[str, Any]] = []

    def add(signal_type: str, direction: str, strength: float, reason: str, trigger: float, invalid: float, evidence: list[str]) -> None:
        signals.append({
            **market_meta,
            "signal_type": signal_type,
            "direction": direction,
            "strength": round_value(strength, 1),
            "reason": reason,
            "trigger_price": round_value(trigger),
            "invalid_price": round_value(invalid),
            "created_at": now,
            "data_timestamp": data_timestamp,
            "evidence": evidence,
            "disclaimer": DISCLAIMER,
        })

    ma5 = series["ma5"]
    ma20 = series["ma20"]
    if crossed_up(ma5[previous], ma20[previous], ma5[last], ma20[last]):
        add("均线金叉", "watch_buy", 72, "MA5 上穿 MA20，短期趋势开始强于中期趋势。", price, latest["support"], [f"MA5={latest['ma5']}", f"MA20={latest['ma20']}"])
    if crossed_down(ma5[previous], ma20[previous], ma5[last], ma20[last]):
        add("均线死叉", "watch_sell", 70, "MA5 下穿 MA20，短期动能转弱。", price, latest["resistance"], [f"MA5={latest['ma5']}", f"MA20={latest['ma20']}"])

    macd_result = series["macd"]
    if crossed_up(macd_result["dif"][previous], macd_result["dea"][previous], macd_result["dif"][last], macd_result["dea"][last]):
        add("MACD 金叉", "watch_buy", 68, "DIF 上穿 DEA，需成交量继续确认。", price, latest["support"], [f"DIF={latest['macdDif']}", f"DEA={latest['macdDea']}"])
    if crossed_down(macd_result["dif"][previous], macd_result["dea"][previous], macd_result["dif"][last], macd_result["dea"][last]):
        add("MACD 死叉", "watch_sell", 68, "DIF 下穿 DEA，趋势动能转弱。", price, latest["resistance"], [f"DIF={latest['macdDif']}", f"DEA={latest['macdDea']}"])

    if latest["rsi14"] > 72:
        add("RSI 超买", "risk", 62, "RSI 高于 72，短期追高风险上升。", price, latest["ma20"], [f"RSI14={latest['rsi14']}"])
    if latest["rsi14"] < 30:
        add("RSI 超卖", "watch_buy", 58, "RSI 低于 30，存在修复观察价值，但需要趋势确认。", price, latest["support"], [f"RSI14={latest['rsi14']}"])

    boll_result = series["boll"]
    upper = boll_result["upper"][last]
    lower = boll_result["lower"][last]
    if upper is not None and price > float(upper):
        add("BOLL 突破", "watch_buy", 64, "价格突破布林上轨，若放量可观察趋势延续。", price, latest["ma20"], [f"上轨={round_value(upper)}", f"现价={round_value(price)}"])
    if lower is not None and price < float(lower):
        add("BOLL 跌破", "risk", 66, "价格跌破布林下轨，需警惕波动放大。", price, latest["ma20"], [f"下轨={round_value(lower)}", f"现价={round_value(price)}"])

    latest_volume = float(klines[last]["volume"])
    volume_ma5 = series["volumeMa5"][last] or latest_volume
    if latest_volume > float(volume_ma5) * 1.6 and price > latest["ma20"]:
        add("放量突破", "watch_buy", 78, "成交量显著高于 5 日均量，且价格位于 MA20 上方。", price, latest["ma20"] - latest["atr14"], [f"成交量={round_value(latest_volume, 0)}", f"5日均量={round_value(volume_ma5, 0)}"])

    if latest["atr14"] > 0:
        add("ATR 止损", "risk_control", 60, "用近期波动率设置观察止损，防止单日噪声误判。", price, price - latest["atr14"] * 2, [f"ATR14={latest['atr14']}"])

    if not signals:
        add("趋势观察", "neutral", 50, "主要指标未形成强共振，先保持观察。", price, latest["support"], [f"支撑={latest['support']}", f"压力={latest['resistance']}"])
    return signals


def should_buy(strategy: str, snapshot: dict[str, Any], index: int, previous: int, row: dict[str, Any]) -> str:
    series = snapshot["series"]
    if strategy == "ma-cross" and crossed_up(series["ma5"][previous], series["ma20"][previous], series["ma5"][index], series["ma20"][index]):
        return "MA5 上穿 MA20"
    macd_result = series["macd"]
    if strategy == "macd-trend" and crossed_up(macd_result["dif"][previous], macd_result["dea"][previous], macd_result["dif"][index], macd_result["dea"][index]):
        return "MACD 金叉"
    atr14 = series["atr14"][index]
    ma20 = series["ma20"][index]
    if strategy == "atr-stop" and ma20 is not None and atr14 is not None and float(row["close"]) > float(ma20) and float(row["close"]) > float(row["open"]):
        return "突破 MA20 后启用 ATR 止损"
    rsi14 = series["rsi14"][index]
    if strategy == "rsi-reversal" and rsi14 is not None and float(rsi14) < 32 and float(row["close"]) > float(row["open"]):
        return "RSI 超卖后阳线修复"
    return ""


def should_sell(strategy: str, snapshot: dict[str, Any], index: int, previous: int, row: dict[str, Any], entry_price: float, holding_days: int, max_holding_days: int) -> str:
    if holding_days >= max_holding_days:
        return "达到最大持仓天数"
    atr14 = snapshot["series"]["atr14"][index]
    if entry_price > 0 and atr14 is not None and float(row["close"]) < entry_price - float(atr14) * 2:
        return "ATR 止损触发"
    if strategy == "ma-cross" and crossed_down(snapshot["series"]["ma5"][previous], snapshot["series"]["ma20"][previous], snapshot["series"]["ma5"][index], snapshot["series"]["ma20"][index]):
        return "MA5 下穿 MA20"
    macd_result = snapshot["series"]["macd"]
    if strategy == "macd-trend" and macd_result["hist"][index] < 0 <= macd_result["hist"][previous]:
        return "MACD 柱体转弱"
    rsi14 = snapshot["series"]["rsi14"][index]
    if strategy == "rsi-reversal" and rsi14 is not None and float(rsi14) > 62:
        return "RSI 修复到高位"
    return ""


def run_backtest(payload: dict[str, Any]) -> dict[str, Any]:
    asset = payload.get("asset") or {"id": payload.get("assetId", ""), "name": payload.get("assetId", "")}
    klines = payload["klines"]
    config = payload.get("strategyConfig") or payload.get("config") or {}
    strategy = config.get("strategy") or config.get("strategyId") or "ma-cross"
    fee_rate = float(config.get("feeRate", 0.0003))
    slippage = float(config.get("slippage", 0.001))
    initial_cash = float(config.get("initialCash", 100000))
    max_holding_days = int(config.get("maxHoldingDays", 40))
    snapshot = build_snapshot(klines)
    cash = initial_cash
    shares = 0
    entry_price = 0.0
    entry_index = 0
    trades: list[dict[str, Any]] = []
    equity_curve: list[dict[str, Any]] = []

    start = min(61, max(1, len(klines) - 1))
    for index in range(start, len(klines)):
        row = klines[index]
        previous = index - 1
        buy_signal = should_buy(strategy, snapshot, index, previous, row)
        sell_signal = should_sell(strategy, snapshot, index, previous, row, entry_price, index - entry_index, max_holding_days)
        close = float(row["close"])
        if shares == 0 and buy_signal:
            buy_price = close * (1 + slippage)
            shares = math.floor(cash / buy_price / 100) * 100
            if shares > 0:
                cost = shares * buy_price * (1 + fee_rate)
                cash -= cost
                entry_price = buy_price
                entry_index = index
                trades.append({"date": row["date"], "side": "buy", "price": round_value(buy_price), "quantity": shares, "reason": buy_signal})
        elif shares > 0 and sell_signal:
            sell_price = close * (1 - slippage)
            income = shares * sell_price * (1 - fee_rate)
            pnl = income - shares * entry_price
            cash += income
            trades.append({"date": row["date"], "side": "sell", "price": round_value(sell_price), "quantity": shares, "pnl": round_value(pnl), "reason": sell_signal})
            shares = 0
            entry_price = 0
            entry_index = 0
        equity_curve.append({"date": row["date"], "value": round_value(cash + shares * close, 2)})

    final_value = cash + shares * float(klines[-1]["close"])
    closed = [trade for trade in trades if trade["side"] == "sell"]
    wins = [trade for trade in closed if float(trade.get("pnl", 0)) > 0]
    losses = [trade for trade in closed if float(trade.get("pnl", 0)) <= 0]
    total_profit = sum(float(trade.get("pnl", 0)) for trade in wins)
    total_loss = abs(sum(float(trade.get("pnl", 0)) for trade in losses))
    equity_values = [float(point["value"]) for point in equity_curve]
    return {
        "id": f"bt-{asset['id']}-{strategy}-{datetime.now().strftime('%Y%m%d%H%M%S')}",
        "assetId": asset["id"],
        "assetName": asset.get("name", asset["id"]),
        "strategy": strategy,
        "metrics": {
            "totalReturn": round_value((final_value - initial_cash) / initial_cash * 100, 2),
            "maxDrawdown": round_value(calc_max_drawdown(equity_values) * 100, 2),
            "winRate": round_value(len(wins) / len(closed) * 100, 2) if closed else 0,
            "profitFactor": round_value(total_profit / total_loss, 2) if total_loss else round_value(total_profit, 2),
            "tradeCount": len(trades),
            "holdingDaysAvg": round_value((len(trades) / 2) * 8, 1) if closed else 0,
            "sharpe": calc_sharpe(equity_curve),
        },
        "trades": trades,
        "equityCurve": equity_curve,
        "parameters": {"feeRate": fee_rate, "slippage": slippage, "initialCash": initial_cash, "maxHoldingDays": max_holding_days},
        "warnings": ["历史不代表未来，回测只用于检验纪律，不构成投资建议。", "默认包含手续费和滑点。"],
        "dataTimestamp": klines[-1].get("fetchedAt", datetime.now().isoformat()),
        "source": "python_sidecar",
        "fetchedAt": klines[-1].get("fetchedAt", datetime.now().isoformat()),
        "tradingDay": klines[-1].get("tradingDay", klines[-1].get("date", "")),
        "cached": False,
        "cacheExpireAt": klines[-1].get("cacheExpireAt", ""),
    }


def percent(value: float) -> str:
    sign = "+" if value > 0 else ""
    return f"{sign}{value:.2f}%"


def evidence_item(
    item_id: str,
    dimension: str,
    label: str,
    value: str,
    source: str,
    data_time: str,
    *,
    unit: str = "",
    direction: str = "neutral",
    source_url: str = "",
    cached: bool = False,
    report_period: str = "",
    trading_day: str = "",
    fetched_at: str = "",
    judgment_rule: str = "",
    quality_status: str = "valid",
    score_contribution: float | None = None,
    evidence_group: str = "",
    raw_value: Any = None,
) -> dict[str, Any]:
    return {
        "id": item_id,
        "dimension": dimension,
        "label": label,
        "rawValue": value if raw_value is None else raw_value,
        "value": value,
        "unit": unit,
        "direction": direction,
        "source": source,
        "sourceUrl": source_url,
        "dataTime": data_time,
        "reportPeriod": report_period,
        "tradingDay": trading_day,
        "fetchedAt": fetched_at,
        "judgmentRule": judgment_rule,
        "qualityStatus": quality_status,
        "scoreContribution": score_contribution,
        "evidenceGroup": evidence_group,
        "cached": cached,
    }


def technical_dimension(payload: dict[str, Any], snapshot: dict[str, Any]) -> dict[str, Any]:
    asset = payload["asset"]
    quote = payload["quote"]
    klines = payload["klines"]
    latest = snapshot["latest"]
    fetched_at = quote.get("fetchedAt") or klines[-1].get("fetchedAt", "")
    trading_day = klines[-1].get("date") or klines[-1].get("tradingDay") or quote.get("tradingDay", "")
    data_time = trading_day
    kline_source = klines[-1].get("source", "K线")
    quote_source = quote.get("source", "行情")
    asset_id = str(asset.get("id", ""))
    market_url = quote.get("sourceUrl") or klines[-1].get("sourceUrl", "")
    if not market_url and asset_id.endswith((".SZ", ".SH")):
        code, exchange = asset_id.split(".", 1)
        market_url = f"https://quote.eastmoney.com/{exchange.lower()}{code}.html"
    price = float(quote.get("price", 0))
    above_ma20 = price >= float(latest["ma20"])
    above_ma60 = price >= float(latest["ma60"])
    trend_direction = "positive" if above_ma20 and above_ma60 else "negative" if not above_ma20 and not above_ma60 else "neutral"
    momentum_direction = "positive" if latest["macdHist"] > 0 else "negative" if latest["macdHist"] < 0 else "neutral"
    latest_volume = float(klines[-1].get("volume", 0))
    volume_ma5 = last_valid(snapshot["series"]["volumeMa5"], latest_volume)
    volume_ratio = latest_volume / volume_ma5 if volume_ma5 > 0 else 0
    previous_close = float(klines[-2].get("close", price)) if len(klines) > 1 else price
    price_change = (price - previous_close) / previous_close * 100 if previous_close > 0 else 0
    volume_price_direction = (
        "positive" if price_change > 0 and volume_ratio >= 1
        else "negative" if price_change < 0 and volume_ratio >= 1
        else "neutral"
    )
    support_distance = (price - float(latest["support"])) / price * 100 if price > 0 else 0
    resistance_distance = (float(latest["resistance"]) - price) / price * 100 if price > 0 else 0
    risk_direction = "negative" if support_distance < 2 or latest["maxDrawdown"] >= 20 else "positive" if support_distance >= 5 and latest["volatility"] < 35 else "neutral"
    rsi_observation = (
        "RSI 超卖只标记趋势风险；修复观察条件为 RSI 重回 30 上方且价格重新站上 MA20。"
        if latest["rsi14"] < 30
        else "RSI 过热提示追涨风险。" if latest["rsi14"] > 70
        else "RSI 位于中性区间。"
    )
    conclusion = (
        f"{asset['name']}按趋势、动量、量价、风险位置四组检查：价格位于 MA20 "
        f"{'上方' if above_ma20 else '下方'}，MACD 柱 {latest['macdHist']}，"
        f"量比 {round_value(volume_ratio, 2)}。{rsi_observation}"
    )
    common = {
        "trading_day": trading_day,
        "fetched_at": fetched_at,
        "cached": bool(quote.get("cached")) or bool(klines[-1].get("cached")),
    }
    return {
        "name": "技术面",
        "status": "available",
        "conclusion": conclusion,
        "evidence": [
            evidence_item(
                "technical_trend", "技术面", "趋势", str({"price": price, "ma20": latest["ma20"], "ma60": latest["ma60"]}),
                f"{quote_source} + {kline_source}", data_time, direction=trend_direction,
                source_url=market_url,
                judgment_rule="价格同时位于 MA20、MA60 上方记偏正面；同时位于下方记偏负面；相关均线只作为一组贡献。",
                score_contribution=5.0 if trend_direction == "positive" else -5.0 if trend_direction == "negative" else 0.0,
                evidence_group="trend", raw_value={"price": price, "ma20": latest["ma20"], "ma60": latest["ma60"]}, **common,
            ),
            evidence_item(
                "technical_momentum", "技术面", "动量", str({"macdHist": latest["macdHist"], "rsi14": latest["rsi14"]}),
                kline_source, data_time, direction=momentum_direction,
                source_url=market_url,
                judgment_rule="MACD 柱决定动量方向；RSI 只用于过热风险或超卖修复观察，不独立重复扣分。",
                score_contribution=5.0 if momentum_direction == "positive" else -5.0 if momentum_direction == "negative" else 0.0,
                evidence_group="momentum", raw_value={"macdHist": latest["macdHist"], "rsi14": latest["rsi14"]}, **common,
            ),
            evidence_item(
                "technical_volume_price", "技术面", "量价", str({"priceChangePercent": round_value(price_change, 2), "volumeRatio5": round_value(volume_ratio, 2)}),
                kline_source, data_time, direction=volume_price_direction,
                source_url=market_url,
                judgment_rule="放量上涨记偏正面，放量下跌记偏负面，缩量或方向不一致记中性。",
                score_contribution=5.0 if volume_price_direction == "positive" else -5.0 if volume_price_direction == "negative" else 0.0,
                evidence_group="volume_price", raw_value={"priceChangePercent": round_value(price_change, 2), "volumeRatio5": round_value(volume_ratio, 2)}, **common,
            ),
            evidence_item(
                "technical_risk_position", "技术面", "风险位置",
                str({"support": latest["support"], "resistance": latest["resistance"], "supportDistancePercent": round_value(support_distance, 2), "resistanceDistancePercent": round_value(resistance_distance, 2), "volatility": latest["volatility"], "maxDrawdown": latest["maxDrawdown"]}),
                kline_source, data_time, direction=risk_direction,
                source_url=market_url,
                judgment_rule="临近支撑或最大回撤较高记风险；距支撑有缓冲且波动率可控记偏正面；只计一组位置风险。",
                score_contribution=5.0 if risk_direction == "positive" else -5.0 if risk_direction == "negative" else 0.0,
                evidence_group="risk_position", raw_value={"support": latest["support"], "resistance": latest["resistance"], "supportDistancePercent": round_value(support_distance, 2), "resistanceDistancePercent": round_value(resistance_distance, 2), "volatility": latest["volatility"], "maxDrawdown": latest["maxDrawdown"]}, **common,
            ),
        ],
        "sources": sorted(set([quote_source, kline_source])),
        "dataTime": data_time,
        "cached": bool(quote.get("cached")) or bool(klines[-1].get("cached")),
        "error": "",
        "qualityStatus": "valid" if trading_day else "missing_time",
        "evidenceConfidence": 100 if trading_day else 0,
        "methodology": "技术面仅使用趋势、动量、量价、风险位置四组证据；组内相关指标不重复计分。",
    }


def normalize_dimension(raw: dict[str, Any], expected_name: str) -> dict[str, Any]:
    return {
        "name": raw.get("name") or expected_name,
        "status": raw.get("status") or "unavailable",
        "conclusion": raw.get("conclusion") or "未获取到可用于判断的数据。",
        "evidence": raw.get("evidence") or [],
        "sources": raw.get("sources") or [],
        "dataTime": raw.get("dataTime") or "",
        "cached": bool(raw.get("cached")),
        "error": raw.get("error") or "",
        "methodology": raw.get("methodology") or "",
        "qualityStatus": raw.get("qualityStatus") or ("valid" if raw.get("status") in {"available", "confirmed_empty"} else "unavailable"),
        "evidenceConfidence": raw.get("evidenceConfidence"),
    }


def dimension_score(dimension: dict[str, Any]) -> float | None:
    if dimension["status"] not in {"available", "confirmed_empty"}:
        return None
    if dimension["status"] == "confirmed_empty":
        return 50.0
    if dimension.get("qualityStatus") not in {None, "", "valid"}:
        return None
    contributions = [
        float(item["scoreContribution"])
        for item in dimension["evidence"]
        if item.get("qualityStatus", "valid") == "valid" and item.get("scoreContribution") is not None
    ]
    if not contributions:
        return None
    return max(20.0, min(80.0, 50.0 + sum(contributions)))


def report_coverage(dimensions: list[dict[str, Any]]) -> dict[str, Any]:
    def is_covered(item: dict[str, Any]) -> bool:
        if item["status"] == "confirmed_empty":
            return True
        return item["status"] == "available" and item.get("qualityStatus", "valid") == "valid"

    covered = [item for item in dimensions if is_covered(item)]
    missing = [item["name"] for item in dimensions if not is_covered(item)]
    coverage = round_value(len(covered) / len(dimensions) * 100 if dimensions else 0, 2)
    return {
        "coveredDimensions": len(covered),
        "totalDimensions": len(dimensions),
        "percent": coverage,
        "missingDimensions": missing,
        "scoreAllowed": coverage >= 60,
    }


SCORING_VERSION = "stock-analysis-evidence-v1"
DIMENSION_WEIGHTS = {"技术面": 0.25, "基本面": 0.25, "资金面": 0.25, "消息面": 0.25}


def build_score_breakdown(dimensions: list[dict[str, Any]], coverage: dict[str, Any]) -> dict[str, Any]:
    scored = [(item, dimension_score(item)) for item in dimensions]
    available_weight = sum(DIMENSION_WEIGHTS.get(item["name"], 0) for item, value in scored if value is not None)
    allow_score = bool(coverage["scoreAllowed"]) and available_weight > 0
    exact_contributions = [
        float(raw_score) * DIMENSION_WEIGHTS.get(item["name"], 0) / available_weight
        if allow_score and raw_score is not None else None
        for item, raw_score in scored
    ]
    overall_score = round_value(sum(value for value in exact_contributions if value is not None), 2) if allow_score else None
    rounded_contributions = [round_value(value, 2) if value is not None else None for value in exact_contributions]
    scored_indexes = [index for index, value in enumerate(rounded_contributions) if value is not None]
    if overall_score is not None and scored_indexes:
        residual = round_value(overall_score - sum(value for value in rounded_contributions if value is not None), 2)
        last_index = scored_indexes[-1]
        rounded_contributions[last_index] = round_value(float(rounded_contributions[last_index]) + residual, 2)
    details = []
    for index, (item, raw_score) in enumerate(scored):
        base_weight = DIMENSION_WEIGHTS.get(item["name"], 0)
        normalized_weight = base_weight / available_weight if raw_score is not None and available_weight > 0 else None
        rounded_contribution = rounded_contributions[index]
        evidence = item.get("evidence") or []
        evidence_contributions = [
            {"evidenceId": entry.get("id"), "contribution": entry.get("scoreContribution")}
            for entry in evidence
            if entry.get("id") and entry.get("scoreContribution") is not None
        ]
        details.append({
            "name": item["name"],
            "status": item["status"],
            "rawScore": round_value(float(raw_score), 2) if raw_score is not None else None,
            "weight": round_value(base_weight, 4),
            "normalizedWeight": round_value(normalized_weight, 4) if normalized_weight is not None else None,
            "contribution": rounded_contribution,
            "positiveEvidenceIds": [entry.get("id") for entry in evidence if entry.get("direction") == "positive" and entry.get("id")],
            "negativeEvidenceIds": [entry.get("id") for entry in evidence if entry.get("direction") == "negative" and entry.get("id")],
            "neutralEvidenceIds": [entry.get("id") for entry in evidence if entry.get("direction") == "neutral" and entry.get("id")],
            "evidenceContributions": evidence_contributions,
            "evidenceConfidence": item.get("evidenceConfidence"),
            "notScoredReason": "" if raw_score is not None else dimension_not_scored_reason(item),
        })
    return {
        "scoringVersion": SCORING_VERSION,
        "overallScore": overall_score,
        "scoreAllowed": allow_score,
        "availableWeight": round_value(available_weight, 4),
        "dimensions": details,
        "methodology": "四维基础权重各 25%；维度原始分等于 50 加逐项证据贡献。质量不合格维度保持 null，覆盖率达到 60% 后按可用维度等权归一化。",
    }


def dimension_not_scored_reason(dimension: dict[str, Any]) -> str:
    if dimension.get("name") == "资金面" and dimension.get("status") == "available":
        if dimension.get("qualityStatus") == "insufficient_history":
            return "已连接，历史证据不足；当前仅展示，不参与评分"
        if dimension.get("qualityStatus") == "missing_time":
            return "已连接，但资金证据缺少明确交易日；当前不参与评分"
    return "该维度证据质量不合格、缺少明确时间或当前指标不适用"


def weighted_report_score(dimensions: list[dict[str, Any]], coverage: dict[str, Any]) -> float | None:
    return build_score_breakdown(dimensions, coverage)["overallScore"]


def dimension_signal(score: float | None, status: str) -> str:
    if score is None:
        return "数据不足" if status != "confirmed_empty" else "中性"
    if score >= 65:
        return "偏强"
    if score >= 55:
        return "中性偏强"
    if score >= 45:
        return "中性"
    if score >= 35:
        return "中性偏弱"
    return "偏弱"


def build_overall_analysis(
    asset: dict[str, Any],
    dimensions: list[dict[str, Any]],
    score_breakdown: dict[str, Any],
    coverage: dict[str, Any],
    signals: list[dict[str, Any]],
    support_price: float,
) -> dict[str, Any]:
    breakdown_by_name = {item["name"]: item for item in score_breakdown.get("dimensions", [])}
    views = []
    supporting_points = []
    risk_points = []
    available_scores = []

    for dimension in dimensions:
        detail = breakdown_by_name.get(dimension["name"], {})
        raw_score = detail.get("rawScore")
        signal = dimension_signal(raw_score, dimension.get("status", "unavailable"))
        view = {
            "name": dimension["name"],
            "status": dimension.get("status", "unavailable"),
            "score": raw_score,
            "signal": signal,
            "conclusion": dimension.get("conclusion") or "未获取到可用于判断的数据。",
        }
        views.append(view)
        if raw_score is not None:
            available_scores.append(float(raw_score))
        positive_ids = detail.get("positiveEvidenceIds") or []
        negative_ids = detail.get("negativeEvidenceIds") or []
        if raw_score is not None and float(raw_score) >= 55:
            supporting_points.append({
                "dimension": dimension["name"],
                "text": view["conclusion"],
                "evidenceIds": positive_ids,
            })
        if raw_score is not None and float(raw_score) < 45:
            risk_points.append({
                "dimension": dimension["name"],
                "text": view["conclusion"],
                "evidenceIds": negative_ids,
            })
        elif raw_score is None:
            risk_points.append({
                "dimension": dimension["name"],
                "text": f"{dimension['name']}数据不足，当前综合判断未获得该维度的完整支持。",
                "evidenceIds": [],
            })

    if not supporting_points:
        scored_views = [item for item in views if item["score"] is not None]
        if scored_views:
            strongest = max(scored_views, key=lambda item: float(item["score"]))
            supporting_points.append({
                "dimension": strongest["name"],
                "text": f"相对较强维度：{strongest['conclusion']}",
                "evidenceIds": breakdown_by_name.get(strongest["name"], {}).get("positiveEvidenceIds") or [],
            })

    overall_score = score_breakdown.get("overallScore")
    if overall_score is None:
        stance = "数据不足"
        conclusion = (
            f"{asset['name']}当前四维数据覆盖率为 {coverage['percent']}%，"
            f"低于生成综合评分所需的 60%；暂不形成整体强弱判断。"
        )
        investment_judgment = "暂缓形成投资判断，先补齐缺失维度并核对来源时间，再重新分析。"
    else:
        score_value = float(overall_score)
        stance = "偏积极观察" if score_value >= 68 else "中性偏积极" if score_value >= 55 else "中性等待" if score_value >= 45 else "谨慎观察"
        dimension_text = "、".join(
            f"{item['name']}{item['signal']}（{item['score'] if item['score'] is not None else '未评分'}）"
            for item in views
        )
        spread = max(available_scores) - min(available_scores) if len(available_scores) > 1 else 0
        consistency = "四维证据分化明显" if spread >= 20 else "可用维度方向相对接近"
        decision_context = "维度分化明显" if spread >= 20 else "多空证据接近"
        conclusion = (
            f"{asset['name']}综合评分 {overall_score}/100，综合状态为{stance}；"
            f"{dimension_text}。{consistency}，判断置信度受数据覆盖率 {coverage['percent']}% 约束。"
        )
        first_trigger = signals[0].get("reason") if signals else "价格与资金方向形成同向确认"
        if score_value >= 68:
            investment_judgment = f"偏积极观察：等待“{first_trigger}”确认后再考虑分批决策；收盘跌破 {support_price} 时本判断失效，避免追涨。"
        elif score_value >= 55:
            investment_judgment = f"中性偏积极：已有部分维度支持，但仍需弱项改善并确认“{first_trigger}”；跌破 {support_price} 时转为风险控制优先。"
        elif score_value >= 45:
            investment_judgment = f"中性等待：{decision_context}，暂不依据单一指标做买卖决定；重点等待资金、价格或事件形成同向确认，跌破 {support_price} 时降低预期。"
        else:
            investment_judgment = f"谨慎观察：当前负向证据占优，风险控制优先；只有弱项改善且价格重新确认关键结构后再评估，跌破 {support_price} 时判断进一步转弱。"

    return {
        "stance": stance,
        "conclusion": conclusion,
        "investmentJudgment": investment_judgment,
        "dimensionViews": views,
        "supportingPoints": supporting_points[:3],
        "riskPoints": risk_points[:3],
        "methodology": "综合结论仅由四维结构化证据、维度评分、有效权重和触发/失效条件生成；缺失维度不计 0 分。",
    }


def analyze_stock(payload: dict[str, Any]) -> dict[str, Any]:
    asset = payload["asset"]
    quote = payload["quote"]
    klines = payload["klines"]
    position = payload.get("position")
    snapshot = build_snapshot(klines)
    latest = snapshot["latest"]
    signals = generate_signals(payload)
    technical = technical_dimension(payload, snapshot)
    raw_dimensions = {
        item.get("name"): item
        for item in (payload.get("evidenceContext") or {}).get("dimensions", [])
        if isinstance(item, dict)
    }
    dimensions = [
        technical,
        normalize_dimension(raw_dimensions.get("基本面") or {}, "基本面"),
        normalize_dimension(raw_dimensions.get("资金面") or {}, "资金面"),
        normalize_dimension(raw_dimensions.get("消息面") or {}, "消息面"),
    ]
    coverage = report_coverage(dimensions)
    score_breakdown = build_score_breakdown(dimensions, coverage)
    score = score_breakdown["overallScore"]
    trend = "数据不足" if score is None else "强势" if score >= 68 else "震荡" if score >= 45 else "弱势"
    overall_analysis = build_overall_analysis(asset, dimensions, score_breakdown, coverage, signals, latest["support"])
    valid_confidences = [
        float(item.get("evidenceConfidence"))
        for item in dimensions
        if item.get("evidenceConfidence") is not None and dimension_score(item) is not None
    ]
    evidence_confidence = round_value(
        (sum(valid_confidences) / len(valid_confidences)) * coverage["percent"] / 100
        if valid_confidences else 0,
        0,
    )
    confidence = evidence_confidence
    if position:
        pnl = (float(quote["price"]) - float(position["cost"])) / float(position["cost"]) * 100
        cost_text = f"当前价较持仓成本 {position['cost']} 的浮动为 {percent(pnl)}。"
    else:
        cost_text = "未录入持仓成本，仓位建议只做观察。"
    risks = [
        f"收盘跌破 {latest['support']} 后短期价格结构转弱。",
        "RSI 偏高，追涨性价比下降。" if latest["rsi14"] > 70 else "当前动能未过热，但仍需结合成交量和资金流复核。",
        *([f"数据覆盖率仅 {coverage['percent']}%，缺少：{'、'.join(coverage['missingDimensions'])}，因此不生成综合评分。"] if not coverage["scoreAllowed"] else []),
        DISCLAIMER,
    ]
    checklist = [
        "优先打开证据来源原文，核对财报口径、公告正文和新闻出处",
        "观察资金流方向是否与价格和成交量同步",
        "根据自己的持仓成本设置分批止损/止盈",
        cost_text,
    ]
    report = {
        "assetId": asset["id"],
        "title": f"{asset['name']} 证据闭环分析",
        "score": score,
        "scoringVersion": SCORING_VERSION,
        "scoreBreakdown": score_breakdown,
        "overallAnalysis": overall_analysis,
        "trend": trend,
        "confidence": confidence,
        "evidenceConfidence": evidence_confidence,
        "coverage": coverage,
        "dataTimestamp": quote.get("fetchedAt") or klines[-1].get("fetchedAt"),
        "sections": dimensions,
        "risks": risks,
        "triggers": [f"{signal['signal_type']}：{signal['reason']}" for signal in signals[:3]],
        "invalidConditions": [f"收盘跌破 {latest['support']}", "放量下跌且 MACD 柱体持续转负", "行业强度明显弱于大盘"],
        "checklist": checklist,
        "signals": signals,
        "source": "structured_evidence",
        "fetchedAt": quote.get("fetchedAt") or klines[-1].get("fetchedAt"),
        "tradingDay": klines[-1].get("date") or klines[-1].get("tradingDay") or quote.get("tradingDay", ""),
        "cached": any(item.get("cached") for item in dimensions),
        "cacheExpireAt": quote.get("cacheExpireAt") or klines[-1].get("cacheExpireAt", ""),
        "narrativePolicy": "AI 只能总结本报告 sections.evidence 中的结构化证据，不得补写行情、财务、资金流或新闻事实。",
        "disclaimer": DISCLAIMER,
    }
    return report


def analyze_portfolio(payload: dict[str, Any]) -> dict[str, Any]:
    assets = {asset["id"]: asset for asset in payload.get("assets", [])}
    quotes = payload.get("quotes", {})
    positions = payload.get("positions", [])
    rows = []
    for position in positions:
        asset = assets.get(position["assetId"])
        quote = quotes.get(position["assetId"])
        if not asset or not quote:
            continue
        market_value = float(quote["price"]) * float(position["quantity"])
        cost_value = float(position["cost"]) * float(position["quantity"])
        pnl = market_value - cost_value
        rows.append({"asset": asset, "quote": quote, "position": position, "marketValue": market_value, "pnl": pnl, "pnlPercent": (float(quote["price"]) - float(position["cost"])) / float(position["cost"]) * 100})
    total_value = sum(row["marketValue"] for row in rows)
    total_pnl = sum(row["pnl"] for row in rows)
    industry_map: dict[str, float] = {}
    for row in rows:
        industry = row["asset"].get("industry") or "未分类"
        industry_map[industry] = industry_map.get(industry, 0) + row["marketValue"]
    risk_rows = [row for row in rows if row["pnlPercent"] < -5 or (total_value and row["marketValue"] / total_value > 0.45)]
    fetched_at = rows[0]["quote"].get("fetchedAt", "-") if rows else "-"
    trading_day = rows[0]["quote"].get("tradingDay", "") if rows else ""
    cache_expire_at = rows[0]["quote"].get("cacheExpireAt", "") if rows else ""
    return {
        "totalValue": round_value(total_value, 2),
        "totalPnl": round_value(total_pnl, 2),
        "totalPnlPercent": round_value(total_pnl / (total_value - total_pnl) * 100, 2) if total_value != total_pnl else 0,
        "concentration": [{"industry": key, "weight": round_value(value / total_value * 100 if total_value else 0, 2)} for key, value in industry_map.items()],
        "risks": [f"{row['asset']['name']}：{'浮亏超过 5%' if row['pnlPercent'] < -5 else '单一持仓占比较高'}" for row in risk_rows],
        "contribution": [{"name": row["asset"]["name"], "pnl": round_value(row["pnl"], 2), "pnlPercent": round_value(row["pnlPercent"], 2)} for row in sorted(rows, key=lambda item: item["pnl"], reverse=True)],
        "nextFocus": ["检查浮亏个股是否跌破失效条件", "确认行业集中度是否过高", "收盘后重新生成组合风险报告"],
        "dataTimestamp": fetched_at,
        "source": "python_sidecar",
        "fetchedAt": fetched_at,
        "tradingDay": trading_day,
        "cached": False,
        "cacheExpireAt": cache_expire_at,
        "disclaimer": DISCLAIMER,
    }


def export_markdown(payload: dict[str, Any]) -> dict[str, Any]:
    stock_report = payload["stockReport"]
    portfolio_report = payload.get("portfolioReport") or {}
    backtest = payload.get("backtest") or {}
    def evidence_text(item: Any) -> str:
        if isinstance(item, dict):
            unit = item.get("unit") or ""
            source = item.get("source") or "未知来源"
            data_time = item.get("dataTime") or "未知时间"
            return f"{item.get('label', '-')}: {item.get('value', '-')}{unit} [{source} / {data_time}]"
        return str(item)

    stock_sections = "\n\n".join(
        f"## {section['name']} [{section.get('status', 'unknown')}]\n"
        f"{section['conclusion']}\n\n"
        f"证据：{'；'.join(evidence_text(item) for item in section.get('evidence', [])) or '无'}"
        for section in stock_report.get("sections", [])
    )
    score_text = stock_report.get("score")
    score_text = "数据覆盖不足，未生成" if score_text is None else score_text
    overall = stock_report.get("overallAnalysis") or {}
    overall_text = (
        f"## 四维综合结论\n{overall.get('conclusion', '未生成')}\n\n"
        f"**投资观察判断：** {overall.get('investmentJudgment', '未生成')}\n\n"
        if overall else ""
    )
    content = f"""# {stock_report['title']}

- 综合评分：{score_text}
- 趋势判断：{stock_report['trend']}
- 置信度：{stock_report['confidence']}
- 数据覆盖率：{stock_report.get("coverage", {}).get("percent", "-")}%
- 数据时间：{stock_report['dataTimestamp']}

{overall_text}
{stock_sections}

## 风险点
{chr(10).join(f"- {item}" for item in stock_report.get("risks", []))}

## 触发条件
{chr(10).join(f"- {item}" for item in stock_report.get("triggers", []))}

## 失效条件
{chr(10).join(f"- {item}" for item in stock_report.get("invalidConditions", []))}

## 持仓组合摘要
- 总市值：{portfolio_report.get("totalValue", "-")}
- 总盈亏：{portfolio_report.get("totalPnl", "-")}
- 盈亏率：{portfolio_report.get("totalPnlPercent", "-")}%

## 回测摘要
- 策略：{backtest.get("strategy", "-")}
- 总收益：{backtest.get("metrics", {}).get("totalReturn", "-")}%
- 最大回撤：{backtest.get("metrics", {}).get("maxDrawdown", "-")}%
- 胜率：{backtest.get("metrics", {}).get("winRate", "-")}%

> {DISCLAIMER}
"""
    asset_id = stock_report.get("assetId", "report")
    return {"reportId": f"export-{asset_id}", "format": "markdown", "filename": f"{asset_id}-analysis-report.md", "mimeType": "text/markdown;charset=utf-8", "content": content}


def main() -> int:
    parser = argparse.ArgumentParser(description="Stock analysis Python sidecar")
    parser.add_argument("command", choices=["indicators", "signals", "backtest", "stock_report", "portfolio_report", "export_markdown"])
    args = parser.parse_args()
    payload = json.loads(sys.stdin.read() or "{}")
    handlers = {
        "indicators": indicator_values,
        "signals": generate_signals,
        "backtest": run_backtest,
        "stock_report": analyze_stock,
        "portfolio_report": analyze_portfolio,
        "export_markdown": export_markdown,
    }
    try:
        data = handlers[args.command](payload)
        sys.stdout.write(json.dumps({"data": data}, ensure_ascii=False, separators=(",", ":")))
        return 0
    except Exception as exc:
        sys.stdout.write(json.dumps({"error": {"code": "sidecar_error", "message": "analysis sidecar failed", "detail": str(exc), "source": "python_sidecar", "retryable": False}}, ensure_ascii=False))
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
