import unittest

from analysis.sidecar import (
    build_overall_analysis,
    build_score_breakdown,
    dimension_score,
    report_coverage,
    technical_dimension,
    weighted_report_score,
)


def dimension(name: str, status: str, direction: str = "neutral") -> dict:
    contribution = 5 if direction == "positive" else -5 if direction == "negative" else 0
    return {
        "name": name,
        "status": status,
        "qualityStatus": "valid",
        "evidenceConfidence": 90,
        "evidence": [{
            "id": f"{name}-evidence",
            "direction": direction,
            "qualityStatus": "valid",
            "scoreContribution": contribution,
        }],
    }


class EvidenceCoverageTests(unittest.TestCase):
    def test_score_is_forbidden_below_sixty_percent(self) -> None:
        dimensions = [
            dimension("技术面", "available", "positive"),
            dimension("基本面", "available", "neutral"),
            dimension("资金面", "failed"),
            dimension("消息面", "unavailable"),
        ]
        coverage = report_coverage(dimensions)
        self.assertEqual(coverage["percent"], 50)
        self.assertFalse(coverage["scoreAllowed"])
        self.assertIsNone(weighted_report_score(dimensions, coverage))

    def test_confirmed_empty_counts_as_verified_coverage(self) -> None:
        dimensions = [
            dimension("技术面", "available", "positive"),
            dimension("基本面", "available", "neutral"),
            dimension("资金面", "failed"),
            dimension("消息面", "confirmed_empty"),
        ]
        coverage = report_coverage(dimensions)
        self.assertEqual(coverage["percent"], 75)
        self.assertTrue(coverage["scoreAllowed"])
        self.assertIsNotNone(weighted_report_score(dimensions, coverage))

    def test_breakdown_explains_weights_contributions_and_missing_values(self) -> None:
        dimensions = [
            dimension("技术面", "available", "positive"),
            dimension("基本面", "available", "neutral"),
            dimension("资金面", "available", "negative"),
            dimension("消息面", "unavailable"),
        ]
        coverage = report_coverage(dimensions)
        breakdown = build_score_breakdown(dimensions, coverage)
        self.assertEqual(breakdown["scoringVersion"], "stock-analysis-evidence-v1")
        self.assertTrue(all(item["weight"] == 0.25 for item in breakdown["dimensions"]))
        self.assertIsNotNone(breakdown["overallScore"])
        scored = [item for item in breakdown["dimensions"] if item["rawScore"] is not None]
        self.assertAlmostEqual(sum(item["normalizedWeight"] for item in scored), 1.0, places=3)
        self.assertEqual(round(sum(item["contribution"] for item in scored), 2), breakdown["overallScore"])
        for item in scored:
            self.assertEqual(
                item["rawScore"],
                50 + sum(entry["contribution"] for entry in item["evidenceContributions"]),
            )
        missing = next(item for item in breakdown["dimensions"] if item["name"] == "消息面")
        self.assertIsNone(missing["rawScore"])
        self.assertIsNone(missing["contribution"])
        self.assertTrue(missing["notScoredReason"])

    def test_overall_analysis_combines_four_dimensions_and_keeps_evidence_links(self) -> None:
        dimensions = [
            {**dimension("技术面", "available", "positive"), "conclusion": "价格结构偏强。"},
            {**dimension("基本面", "available", "neutral"), "conclusion": "基本面保持中性。"},
            {**dimension("资金面", "available", "negative"), "conclusion": "资金流偏弱。"},
            {**dimension("消息面", "confirmed_empty"), "conclusion": "确认暂无重大事件。"},
        ]
        coverage = report_coverage(dimensions)
        breakdown = build_score_breakdown(dimensions, coverage)
        result = build_overall_analysis(
            {"name": "测试股票"}, dimensions, breakdown, coverage,
            [{"reason": "放量突破压力位"}], 10.5,
        )
        self.assertEqual(len(result["dimensionViews"]), 4)
        self.assertIn("综合评分", result["conclusion"])
        self.assertIn("10.5", result["investmentJudgment"])
        evidence_ids = [item for point in result["supportingPoints"] for item in point["evidenceIds"]]
        self.assertIn("技术面-evidence", evidence_ids)

    def test_missing_money_trading_day_is_not_scored(self) -> None:
        money = {
            **dimension("资金面", "available", "positive"),
            "qualityStatus": "missing_time",
        }
        self.assertIsNone(dimension_score(money))
        coverage = report_coverage([
            dimension("技术面", "available", "positive"),
            dimension("基本面", "available", "neutral"),
            money,
            dimension("消息面", "unavailable"),
        ])
        self.assertEqual(coverage["percent"], 50)
        self.assertFalse(coverage["scoreAllowed"])

    def test_connected_money_flow_with_short_history_has_clear_reason(self) -> None:
        money = {
            **dimension("资金面", "available", "negative"),
            "qualityStatus": "insufficient_history",
        }
        dimensions = [
            dimension("技术面", "available", "positive"),
            dimension("基本面", "available", "neutral"),
            money,
            dimension("消息面", "available", "neutral"),
        ]
        breakdown = build_score_breakdown(dimensions, report_coverage(dimensions))
        detail = next(item for item in breakdown["dimensions"] if item["name"] == "资金面")
        self.assertIsNone(detail["rawScore"])
        self.assertEqual(detail["notScoredReason"], "已连接，历史证据不足；当前仅展示，不参与评分")

    def test_score_breakdown_is_exactly_reconstructable(self) -> None:
        def scored_dimension(name: str, score: float) -> dict:
            return {
                "name": name,
                "status": "available",
                "qualityStatus": "valid",
                "evidenceConfidence": 100,
                "evidence": [{
                    "id": name,
                    "direction": "neutral",
                    "qualityStatus": "valid",
                    "scoreContribution": score - 50,
                }],
            }

        dimensions = [
            scored_dimension("技术面", 35),
            scored_dimension("基本面", 56),
            {"name": "资金面", "status": "failed", "qualityStatus": "unavailable", "evidence": []},
            scored_dimension("消息面", 50),
        ]
        breakdown = build_score_breakdown(dimensions, report_coverage(dimensions))
        contributions = [item["contribution"] for item in breakdown["dimensions"] if item["contribution"] is not None]
        self.assertEqual(breakdown["overallScore"], 47.0)
        self.assertEqual(round(sum(contributions), 2), breakdown["overallScore"])

    def test_technical_dimension_uses_exactly_four_non_overlapping_groups(self) -> None:
        klines = []
        for index in range(65):
            close = 10 + index * 0.05
            klines.append({
                "date": f"2026-05-{index + 1:02d}",
                "tradingDay": "2026-07-24",
                "open": close - 0.02,
                "high": close + 0.1,
                "low": close - 0.1,
                "close": close,
                "volume": 1000 + index * 10,
                "source": "fixture",
                "fetchedAt": "2026-07-24T15:10:00+08:00",
                "cached": False,
            })
        payload = {
            "asset": {"id": "002338.SZ", "name": "奥普光电"},
            "quote": {"price": klines[-1]["close"], "source": "fixture", "tradingDay": "2026-07-24", "fetchedAt": "2026-07-24T15:10:00+08:00"},
            "klines": klines,
        }
        from analysis.sidecar import build_snapshot
        technical = technical_dimension(payload, build_snapshot(klines))
        self.assertEqual([item["evidenceGroup"] for item in technical["evidence"]], ["trend", "momentum", "volume_price", "risk_position"])
        self.assertEqual(len(technical["evidence"]), 4)
        self.assertAlmostEqual(dimension_score(technical), 50 + sum(item["scoreContribution"] for item in technical["evidence"]))


if __name__ == "__main__":
    unittest.main()
