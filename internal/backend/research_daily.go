package backend

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

func (a *App) GetDailyResearchPublish(market string) (DailyResearchPublish, error) {
	market = defaultString(strings.TrimSpace(market), "A股")
	snapshot, err := a.GetMarketSnapshot(market)
	if err != nil {
		return DailyResearchPublish{}, err
	}
	portfolio, err := a.GetPortfolio()
	if err != nil {
		return DailyResearchPublish{}, err
	}

	holdings := make([]HoldingResearchSummary, 0, len(portfolio.Positions))
	holdingIndustries := map[string][]string{}
	for _, row := range portfolio.Positions {
		action := "继续观察"
		switch row.RiskState {
		case "high":
			action = "风险复核"
		case "medium":
			action = "保护收益"
		case "opportunity":
			action = "等待确认"
		}
		industry := defaultString(row.Asset.Industry, "未分类")
		holdingIndustries[industry] = append(holdingIndustries[industry], row.Asset.ID)
		holdings = append(holdings, HoldingResearchSummary{
			Symbol: row.Asset.ID, Name: row.Asset.Name, Industry: industry, Action: action,
			Summary: fmt.Sprintf("现价 %.2f，持仓盈亏 %.2f%%；%s", row.Quote.Price, row.PnlPercent, row.RiskReason),
			KeyPoints: []string{
				fmt.Sprintf("单日涨跌 %.2f%%", row.Quote.ChangePercent),
				fmt.Sprintf("成本 %.2f", row.Position.Cost),
				fmt.Sprintf("持仓数量 %.2f", row.Position.Quantity),
			},
		})
	}

	sectors := append([]SectorRank(nil), snapshot.Sectors...)
	sort.SliceStable(sectors, func(i, j int) bool {
		if sectors[i].Inflow == sectors[j].Inflow {
			return sectors[i].ChangePercent > sectors[j].ChangePercent
		}
		return sectors[i].Inflow > sectors[j].Inflow
	})
	briefs := make([]IndustryBrief, 0, 12)
	appendBrief := func(sector SectorRank) {
		direction, signal := "震荡", "资金分歧"
		if sector.Inflow > 0 && sector.ChangePercent > 0 {
			direction, signal = "偏强", "资金流入"
		} else if sector.Inflow < 0 && sector.ChangePercent < 0 {
			direction, signal = "偏弱", "资金流出"
		}
		risk := "板块排名变化较快，需要结合持续性、成交量和公告复核。"
		briefs = append(briefs, IndustryBrief{
			Industry: sector.Name, Signal: signal, Direction: direction,
			Summary: fmt.Sprintf("板块涨跌 %.2f%%，主力净流入 %.2f 亿，强度 %d。", sector.ChangePercent, sector.Inflow, sector.Strength),
			Risk:    risk, ChangePercent: sector.ChangePercent, Inflow: sector.Inflow, InflowPercent: sector.InflowPercent,
			Strength: sector.Strength, LeaderName: sector.LeaderName, LeaderCode: sector.LeaderCode,
			RelatedHoldings: append([]string{}, holdingIndustries[sector.Name]...),
		})
	}
	for index := 0; index < len(sectors) && index < 8; index++ {
		appendBrief(sectors[index])
	}
	for index := len(sectors) - 1; index >= 0 && len(briefs) < 12; index-- {
		appendBrief(sectors[index])
	}

	candidates := a.researchCandidates(snapshot)
	now := time.Now()
	nextRun := time.Date(now.Year(), now.Month(), now.Day()+1, 16, 30, 0, 0, now.Location())
	summary := fmt.Sprintf("%s上涨 %d 家、下跌 %d 家，成交额 %.2f 亿，市场温度 %d。", market, snapshot.Breadth.Up, snapshot.Breadth.Down, snapshot.Breadth.Amount, snapshot.Breadth.Temperature)
	return DailyResearchPublish{
		AsOf: snapshot.FetchedAt, PublishTime: now.Format("15:04"), NextRun: nextRun.Format("2006-01-02 15:04"),
		Status: "published", APIEndpoint: "GET /api/research/daily", Source: snapshot.Source, TradingDay: snapshot.TradingDay,
		MarketSummary: summary, HoldingSummaries: holdings, IndustryBriefs: briefs, StockCandidates: candidates,
		Disclaimer: "候选股票来自真实行情、成交活跃度和规则评分，仅用于观察与复盘，不构成投资建议。",
	}, nil
}

func (a *App) researchCandidates(snapshot MarketSnapshot) []ResearchCandidate {
	candidates := make([]ResearchCandidate, 0, 8)
	seen := map[string]bool{}
	for _, event := range snapshot.HotEvents {
		if len(candidates) >= 8 {
			break
		}
		assetID := event.AssetID
		if event.Code != "" {
			assetID = importAssetID(event.Code, "A股", importAExchange(event.Code))
		}
		if assetID == "" || event.Change <= 0 || event.Impact != "偏强" || seen[assetID] {
			continue
		}
		asset, err := a.assetByID(assetID)
		if err != nil && event.Code != "" && event.Name != "" {
			asset = Asset{
				ID: assetID, Code: event.Code, Name: event.Name, Market: "A股",
				Exchange: importAExchange(event.Code), Industry: "盘中异动",
			}
			err = a.upsertDiscoveredAsset(asset)
		}
		if err != nil || isSpeculativeAssetName(asset.Name) {
			continue
		}
		seen[assetID] = true
		action := "加入观察"
		if event.Change >= 8 {
			action = "只看不追"
		} else if event.Change >= 3 {
			action = "等待回踩"
		}
		score := mathMin(95, 65+event.Change*2)
		candidates = append(candidates, ResearchCandidate{
			Rank: len(candidates) + 1, Asset: asset, Score: round2(score), Action: action,
			Reason:   fmt.Sprintf("%s；盘中事件变化 %.2f%%，来源为真实异动数据。", event.EventType, event.Change),
			Risk:     "盘中异动不代表趋势延续，需要复核收盘结构、成交量、公告和所属板块资金。",
			Industry: asset.Industry, ChangePercent: event.Change, Tags: []string{asset.Market, asset.Industry, event.EventType},
			Source: event.Source,
		})
	}
	for _, sector := range snapshot.Sectors {
		if len(candidates) >= 8 {
			break
		}
		code, name := strings.TrimSpace(sector.LeaderCode), strings.TrimSpace(sector.LeaderName)
		if code == "" || name == "" || sector.ChangePercent <= 0 || sector.Inflow <= 0 || isSpeculativeAssetName(name) {
			continue
		}
		exchange := importAExchange(code)
		assetID := importAssetID(code, "A股", exchange)
		if seen[assetID] {
			continue
		}
		asset := Asset{ID: assetID, Code: code, Name: name, Market: "A股", Exchange: exchange, Industry: sector.Name}
		if err := a.upsertDiscoveredAsset(asset); err != nil {
			continue
		}
		seen[assetID] = true
		score := mathMin(92, 60+sector.ChangePercent*2+float64(sector.Strength)/10)
		action := "加入观察"
		if sector.LeaderChangePercent >= 7 {
			action = "只看不追"
		} else if sector.LeaderChangePercent >= 3 {
			action = "等待回踩"
		}
		candidates = append(candidates, ResearchCandidate{
			Rank: len(candidates) + 1, Asset: asset, Score: round2(score), Action: action,
			Reason: fmt.Sprintf("%s板块涨跌 %.2f%%、主力净流入 %.2f 亿，%s为板块领涨标的。", sector.Name, sector.ChangePercent, sector.Inflow, name),
			Risk: "板块资金与领涨地位可能快速变化，需要复核个股公告、成交量和收盘结构。",
			Industry: sector.Name, ChangePercent: sector.LeaderChangePercent,
			Tags: []string{"A股", sector.Name, "板块领涨"}, Source: snapshot.Source,
		})
	}
	return candidates
}

func (a *App) upsertDiscoveredAsset(asset Asset) error {
	_, err := a.db.Exec(
		`INSERT INTO assets(id, code, name, market, exchange, industry, pinyin) VALUES(?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET name=excluded.name, market=excluded.market, exchange=excluded.exchange,
industry=CASE WHEN excluded.industry<>'' THEN excluded.industry ELSE assets.industry END`,
		asset.ID, asset.Code, asset.Name, asset.Market, asset.Exchange, asset.Industry, asset.Pinyin,
	)
	return err
}

func isSpeculativeAssetName(name string) bool {
	upper := strings.ToUpper(strings.TrimSpace(name))
	return strings.Contains(upper, "ST") || strings.Contains(name, "退") || strings.Contains(upper, "PT")
}

func mathMin(left, right float64) float64 {
	if left < right {
		return left
	}
	return right
}
