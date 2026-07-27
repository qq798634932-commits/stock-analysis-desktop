<template>
  <n-config-provider :theme-overrides="themeOverrides">
    <n-message-provider>
      <n-layout class="app-shell">
        <n-layout-header class="titlebar">
          <div class="window-dots" aria-hidden="true">
            <span class="dot red"></span>
            <span class="dot yellow"></span>
            <span class="dot green"></span>
          </div>
          <div class="brand">
            <strong>知行股析</strong>
            <span>A股 / 港股 / 美股 / 基金研究工作台</span>
          </div>
          <div class="top-search">
            <n-select
              v-model:value="selectedAssetId"
              filterable
              clearable
              :loading="workspaceAssetSearchBusy"
              :options="workspaceAssetOptions"
              size="medium"
              placeholder="搜索证券或基金名称 / 代码"
              @search="searchWorkspaceAssets"
              @update:value="syncGlobalAssetSelection"
            />
          </div>
          <n-space align="center" :size="8">
            <n-tag size="small" :type="apiModeTagType">{{ apiModeLabel }}</n-tag>
            <n-select v-model:value="viewStatus" class="status-select" :options="statusOptions" size="small" />
            <n-button size="small" secondary @click="downloadReport">导出报告</n-button>
          </n-space>
        </n-layout-header>

        <n-layout-content class="workspace">
          <section class="page-head">
            <div>
              <h1>{{ pageTitle }}</h1>
              <p>{{ pageSubtitle }}</p>
            </div>
            <n-space>
              <template v-if="activePage === 'watchlist'">
                <n-button secondary :loading="watchlistRefreshBusy" @click="refreshWatchlistQuotes">更新行情</n-button>
                <n-button secondary @click="openImportModal">导入 CSV</n-button>
                <n-button secondary @click="openPositionModal()">录入持仓</n-button>
                <n-button secondary @click="openTransactionModal()">录入交易</n-button>
                <n-button secondary @click="openTransferModal()">账户转仓</n-button>
                <n-button secondary @click="openCorporateActionModal()">公司行为</n-button>
                <n-button type="primary" @click="openAddWatchlist">添加自选</n-button>
              </template>
              <n-button v-if="activePage === 'market'" type="primary" :loading="marketRefreshBusy" @click="refreshMarketQuotes">更新行情</n-button>
              <n-button v-if="activePage === 'tasks'" type="primary" @click="runAllTasks">全部运行</n-button>
              <template v-if="activePage === 'ai' && aiPageView === 'overview'">
                <n-select v-model:value="analysisAssetId" size="small" class="analysis-select" :options="analysisAssetOptions" placeholder="选择自选或持仓" @update:value="syncAnalysisAssetSelection" />
              </template>
              <template v-if="activePage === 'ai' && aiPageView === 'analysis'">
                <n-button secondary @click="returnToAIOverview">返回 AI决策</n-button>
                <n-button type="primary" :disabled="!analysisAssetId" :loading="analysisBusy" @click="runRealtimeAnalysis">重新分析</n-button>
                <n-button secondary :disabled="!stockReport" @click="downloadReport">导出 Markdown</n-button>
              </template>
            </n-space>
          </section>

          <n-alert v-if="operationNotice" :type="operationNotice.type" class="page-alert" closable @close="operationNotice = null">
            {{ operationNotice.text }}
          </n-alert>

          <n-alert v-if="apiDiagnostics.degraded" type="warning" class="page-alert">
            <template #header>Local API 部分接口已回退</template>
            {{ backendFailureSummary }}
            <template #action>
              <n-button size="small" secondary @click="retryBackend">重新连接</n-button>
            </template>
          </n-alert>

          <n-space v-if="selectedDataMeta" class="data-provenance" :size="8">
            <n-tag size="small" :type="selectedDataMeta.isFallback ? 'warning' : 'success'">来源 {{ selectedDataMeta.source }}</n-tag>
            <n-tag size="small">数据时间 {{ selectedDataMeta.fetchedAt }}</n-tag>
            <n-tag size="small" :type="selectedDataMeta.cached ? 'warning' : 'default'">{{ selectedDataMeta.cached ? "缓存" : "实时/规则计算" }}</n-tag>
            <n-tag size="small">交易日 {{ selectedDataMeta.tradingDay }}</n-tag>
          </n-space>

          <n-alert v-if="viewStatus === 'stale' && !booting" type="warning" class="page-alert">
            当前显示缓存行情。真实后端接入后应返回 source、fetchedAt、cached 和 cacheExpireAt。
          </n-alert>

          <section v-if="!canShowContent" class="state-panel">
            <n-spin v-if="effectiveStatus === 'loading'" size="large" />
            <n-empty v-else-if="effectiveStatus === 'empty'" description="暂无可展示数据，添加自选或导入持仓后再查看。" />
            <n-alert v-else type="error" title="行情接口失败">
              已保留本地自选与持仓数据。后端接入后应返回 code/source/retryable，前端不崩溃。
            </n-alert>
          </section>

          <template v-if="canShowContent">
            <section v-if="activePage === 'watchlist'" class="page-grid watchlist-grid">
              <div class="main-stack">
                <n-grid :cols="4" :x-gap="12" :y-gap="12" responsive="screen">
                  <n-gi>
                    <n-card size="small">
                      <n-statistic label="组合市值" :value="formatMoney(portfolio?.totalValue)" />
                    </n-card>
                  </n-gi>
                  <n-gi>
                    <n-card size="small">
                      <n-statistic label="浮动盈亏" :value="formatSignedMoney(portfolio?.totalPnl)" />
                    </n-card>
                  </n-gi>
                  <n-gi>
                    <n-card size="small">
                      <n-statistic label="已实现 / 分红" :value="formatSignedMoney(totalCashReturn)" />
                    </n-card>
                  </n-gi>
                  <n-gi>
                    <n-card size="small">
                      <n-statistic label="风险提示" :value="riskAlerts.length"><template #suffix>条</template></n-statistic>
                    </n-card>
                  </n-gi>
                </n-grid>

                <n-card title="自选与持仓" size="small">
                  <template #header-extra>
                    <n-space>
                      <n-input v-model:value="search" size="small" placeholder="筛选名称 / 代码 / 拼音" clearable />
                      <n-select v-model:value="selectedGroup" size="small" class="small-select" :options="groupOptions" />
                    </n-space>
                  </template>
                  <div class="table-wrap watchlist-table-wrap">
                    <table class="watchlist-table">
                      <thead>
                        <tr>
                          <th>名称/代码</th>
                          <th>市场</th>
                          <th>分组</th>
                          <th>当前价</th>
                          <th>涨跌幅</th>
                          <th>成交额</th>
                          <th>成本/数量</th>
                          <th>盈亏</th>
                          <th>预警</th>
                          <th>操作</th>
                        </tr>
                      </thead>
                      <tbody>
                        <tr v-for="row in watchlistRows" :key="row.asset.id">
                          <td>
                            <strong>{{ row.asset.name }}</strong>
                            <div class="muted mono">{{ row.asset.code }} · {{ row.asset.industry }}</div>
                          </td>
                          <td><n-tag size="small">{{ row.asset.market }}</n-tag></td>
                          <td>{{ row.groupName }}</td>
                          <td class="mono">{{ assetPrice(row.asset, row.quote?.price) }}</td>
                          <td :class="changeClass(row.quote?.changePercent)" class="mono">{{ percent(row.quote?.changePercent) }}</td>
                          <td>{{ row.asset.market === "基金" ? "-" : `${money(row.quote?.amount, 1)}亿` }}</td>
                          <td>{{ row.position ? `${assetPrice(row.asset, row.position.cost)} / ${row.position.quantity}` : "-" }}</td>
                          <td :class="changeClass(row.pnl)" class="mono">{{ row.position ? `${formatSignedMoney(row.pnl)} (${percent(row.pnlPercent)})` : "-" }}</td>
                          <td><n-tag size="small" :type="alertSummary(row.asset.id, row.item.alarm) === '未设置' ? 'default' : 'warning'">{{ alertSummary(row.asset.id, row.item.alarm) }}</n-tag></td>
                          <td>
                            <div class="row-actions watchlist-actions">
                              <n-button size="tiny" @click="selectPage('ai', row.item.assetId)">分析</n-button>
                              <n-dropdown trigger="click" :options="watchlistActionOptions(row)" @select="(key: string | number) => handleWatchlistAction(String(key), row)">
                                <n-button size="tiny" secondary>管理 / 删除</n-button>
                              </n-dropdown>
                            </div>
                          </td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                </n-card>
              </div>

              <aside class="side-stack">
                <n-card title="实时风险提示" size="small">
                  <template #header-extra>
                    <n-tag size="small" :type="apiModeTagType">{{ apiModeLabel }}</n-tag>
                  </template>
                  <div class="risk-list">
                    <article v-for="alert in riskAlerts" :key="alert.id" class="risk-card" :class="`level-${alert.level}`">
                      <div class="split">
                        <div>
                          <strong>{{ alert.asset.name }}</strong>
                          <div class="muted mono">{{ alert.asset.id }} · {{ alert.updatedAt }}</div>
                        </div>
                        <n-tag :type="riskTagType(alert.level)" size="small">{{ alert.action }}</n-tag>
                      </div>
                      <div class="risk-price">
                        <span class="mono">{{ money(alert.price) }}</span>
                        <b :class="changeClass(alert.changePercent)" class="mono">{{ percent(alert.changePercent) }}</b>
                      </div>
                      <p>{{ alert.anomaly }}</p>
                      <div class="tag-row">
                        <n-tag v-for="item in alert.basis" :key="item" size="small" round>{{ item }}</n-tag>
                      </div>
                      <div class="rule-box">
                        <strong>触发：</strong>{{ alert.trigger }}<br />
                        <strong>失效：</strong>{{ alert.invalidation }}
                      </div>
                    </article>
                    <n-empty v-if="!riskAlerts.length" size="small" description="暂无实时风险提示" />
                  </div>
                </n-card>

                <n-card title="行业暴露" size="small">
                  <div v-for="item in portfolio?.industryExposure" :key="item.name" class="exposure-row">
                    <span>{{ item.name }}</span>
                    <n-progress type="line" :percentage="Number(item.weight.toFixed(1))" :show-indicator="false" color="#159a73" />
                    <b class="mono">{{ money(item.weight, 1) }}%</b>
                  </div>
                  <n-empty v-if="!portfolio?.industryExposure?.length" size="small" description="暂无行业暴露" />
                </n-card>
                <n-card title="账户暴露" size="small">
                  <div v-for="item in portfolio?.accountExposure" :key="item.name" class="exposure-row">
                    <span>{{ item.name }}</span>
                    <n-progress type="line" :percentage="Number(item.weight.toFixed(1))" :show-indicator="false" color="#2672b8" />
                    <b class="mono">{{ money(item.weight, 1) }}%</b>
                  </div>
                  <n-empty v-if="!portfolio?.accountExposure?.length" size="small" description="暂无持仓账户" />
                </n-card>
              </aside>
            </section>

            <section v-if="activePage === 'market'" class="main-stack">
              <n-tabs v-model:value="selectedMarket" type="segment">
                <n-tab-pane v-for="market in marketTabs" :key="market" :name="market" :tab="market" />
              </n-tabs>
              <n-alert v-if="marketSnapshotError" type="error" class="page-alert">
                <template #header>A股整体行情抓取失败</template>
                {{ marketSnapshotError }}
                <template #action><n-button size="small" secondary @click="loadMarket">重新抓取</n-button></template>
              </n-alert>
              <n-card title="搜索市场证券 / 基金" size="small">
                <template #header-extra>
                  <n-space :size="8">
                    <n-select v-model:value="marketSearchGroup" size="small" class="small-select" :options="addWatchlistGroupOptions" />
                    <n-button type="primary" :loading="marketSearchBusy" @click="searchMarketAssets">搜索</n-button>
                  </n-space>
                </template>
                <n-input v-model:value="marketSearchKeyword" clearable placeholder="输入证券或基金名称/代码，例如：宁德时代、300750、161725、AAPL" @keyup.enter="searchMarketAssets" />
                <div v-if="marketSearchResults.length" class="table-wrap market-search-table">
                  <table>
                    <thead><tr><th>名称/代码</th><th>市场</th><th>当前价</th><th>涨跌幅</th><th>数据来源</th><th>操作</th></tr></thead>
                    <tbody>
                      <tr v-for="asset in marketSearchResults" :key="asset.id">
                        <td><strong>{{ asset.name }}</strong><div class="muted mono">{{ asset.code }} · {{ asset.industry || "-" }}</div></td>
                        <td><n-tag size="small">{{ asset.market }}</n-tag></td>
                        <td class="mono">{{ assetPrice(asset, marketSearchQuotes[asset.id]?.price) }}</td>
                        <td :class="changeClass(marketSearchQuotes[asset.id]?.changePercent)" class="mono">{{ percent(marketSearchQuotes[asset.id]?.changePercent) }}</td>
                        <td><n-tag size="small" :type="marketSearchQuotes[asset.id]?.cached ? 'warning' : 'success'">{{ marketSearchQuotes[asset.id]?.source || "待抓取" }}</n-tag></td>
                        <td><n-space :size="6"><n-button size="tiny" secondary @click="selectPage('kline', asset.id)">K线</n-button><n-button size="tiny" type="primary" :disabled="existingWatchlistAssetIds.has(asset.id)" :loading="marketAddingAssetId === asset.id" @click="addMarketAssetToWatchlist(asset)">{{ existingWatchlistAssetIds.has(asset.id) ? "已在自选" : "加入自选" }}</n-button></n-space></td>
                      </tr>
                    </tbody>
                  </table>
                </div>
                <n-empty v-else size="small" :description="marketSearchKeyword ? '未找到匹配证券或基金，请尝试完整名称或代码。' : `在${selectedMarket}市场搜索后，可直接抓取行情/净值并加入自选。`" />
              </n-card>
              <n-grid :cols="4" :x-gap="12" :y-gap="12" responsive="screen">
                <n-gi v-for="item in marketSnapshotData?.indices" :key="item.name">
                  <n-card size="small">
                    <n-statistic :label="item.name" :value="money(item.value)" />
                    <div :class="changeClass(item.changePercent)">{{ percent(item.changePercent) }}</div>
                  </n-card>
                </n-gi>
              </n-grid>
              <section class="page-grid market-grid">
                <n-card title="市场温度" size="small">
                  <n-statistic label="温度" :value="marketSnapshotData?.breadth.temperature ?? 0" />
                  <n-progress :percentage="marketSnapshotData?.breadth.temperature ?? 0" color="#159a73" />
                  <p class="muted">上涨 {{ marketSnapshotData?.breadth.up }} 家，下跌 {{ marketSnapshotData?.breadth.down }} 家，成交额 {{ marketSnapshotData?.breadth.amount }} 亿。</p>
                </n-card>
                <n-card title="热点事件" size="small" class="market-events-card">
                  <template #header-extra><n-tag size="small">{{ marketSnapshotData?.hotEvents.length || 0 }} 条</n-tag></template>
                  <div class="market-event-list">
                    <div v-for="event in marketSnapshotData?.hotEvents" :key="event.id" class="list-item market-event-item">
                      <div class="split">
                        <strong>{{ event.name }} <small class="muted mono">{{ event.code }}</small></strong>
                        <n-tag size="small" :type="event.impact === '偏强' ? 'error' : event.impact === '偏弱' ? 'success' : 'default'">{{ event.impact }}</n-tag>
                      </div>
                      <p>{{ event.eventType }} · {{ event.time }} · {{ event.detail }}</p>
                      <n-space justify="space-between" align="center">
                        <small class="muted">可信度 {{ event.confidence }} · {{ event.source }}</small>
                        <n-button v-if="event.assetId" size="tiny" secondary @click="openAssetFromEvent(event.assetId)">查看 K 线</n-button>
                      </n-space>
                    </div>
                    <n-empty v-if="!marketSnapshotData?.hotEvents.length" size="small" description="当前数据源未返回热点事件" />
                  </div>
                </n-card>
                <n-card title="板块资金" size="small" class="wide-card sector-funds-card">
                  <template #header-extra>
                    <n-space :size="8" class="sector-tools">
                      <n-input v-model:value="sectorSearch" size="small" clearable placeholder="筛选板块或领涨股" />
                      <n-select v-model:value="sectorDirection" size="small" :options="sectorDirectionOptions" />
                      <n-select v-model:value="sectorSort" size="small" :options="sectorSortOptions" />
                      <n-tag size="small">{{ filteredSectors.length }} / {{ marketSnapshotData?.sectors.length || 0 }}</n-tag>
                    </n-space>
                  </template>
                  <div class="table-wrap sector-table-wrap">
                    <table>
                      <thead><tr><th>板块</th><th>涨跌幅</th><th>主力净流入</th><th>净流入占比</th><th>领涨股</th><th>领涨股涨幅</th><th>强度</th></tr></thead>
                      <tbody>
                        <tr v-for="sector in filteredSectors" :key="sector.code || sector.name">
                          <td><strong>{{ sector.name }}</strong><div class="muted mono">{{ sector.code || "-" }}</div></td>
                          <td :class="changeClass(sector.changePercent)" class="mono">{{ percent(sector.changePercent) }}</td>
                          <td :class="changeClass(sector.inflow)" class="mono">{{ money(sector.inflow) }} 亿</td>
                          <td :class="changeClass(sector.inflowPercent)" class="mono">{{ percent(sector.inflowPercent) }}</td>
                          <td>{{ sector.leaderName || "-" }} <small v-if="sector.leaderCode" class="muted mono">{{ sector.leaderCode }}</small></td>
                          <td :class="changeClass(sector.leaderChangePercent)" class="mono">{{ percent(sector.leaderChangePercent) }}</td>
                          <td><n-progress type="line" :show-indicator="false" :percentage="sector.strength" :height="7" /><small class="muted">{{ sector.strength }}</small></td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                </n-card>
              </section>
              <section class="page-grid market-grid">
                <n-card v-for="ranking in staticCatalog.rankings" :key="ranking.name" :title="ranking.name" size="small">
                  <div v-for="(row, index) in ranking.rows" :key="row.code" class="split line-item">
                    <span>{{ index + 1 }}. {{ row.name }} <small class="muted">{{ row.code }}</small></span>
                    <strong>{{ row.value }}</strong>
                  </div>
                </n-card>
                <n-card title="基金 / ETF" size="small">
                  <div v-for="fund in staticCatalog.funds" :key="fund.code" class="split line-item">
                    <span>{{ fund.name }} <small class="muted">{{ fund.code }}</small></span>
                    <strong :class="changeClass(fund.changePercent)">{{ percent(fund.changePercent) }}</strong>
                  </div>
                </n-card>
              </section>
            </section>

            <section v-if="activePage === 'kline'" class="page-grid kline-grid">
              <n-card size="small" :title="`${selectedAsset?.name || ''} · ${selectedPeriod}`">
                <template #header-extra>
                  <n-space>
                    <n-select
                      v-model:value="selectedAssetId"
                      filterable
                      clearable
                      :loading="workspaceAssetSearchBusy"
                      :options="workspaceAssetOptions"
                      class="kline-asset-select"
                      size="small"
                      placeholder="搜索名称或代码"
                      @search="searchWorkspaceAssets"
                    />
                    <n-tag size="small" :type="latestKline?.source.includes('live-daily') ? 'success' : 'default'">{{ latestKline?.source.includes('live-daily') ? '日线实时更新' : `最后K线 ${latestKline?.date || '-'}` }}</n-tag>
                    <n-select v-model:value="selectedPeriod" size="small" class="small-select" :options="periodOptions" />
                    <n-button size="small" secondary :loading="klineRefreshing" @click="refreshKlineLiveData">刷新</n-button>
                  </n-space>
                </template>
                <svg class="chart-svg" :viewBox="`0 0 ${klineChart.width} ${klineChart.height}`" role="img" aria-label="K线图">
                  <rect :width="klineChart.width" :height="klineChart.height" fill="#fff" />
                  <g v-for="line in klineChart.grid" :key="line.y">
                    <line :x1="48" :y1="line.y" :x2="klineChart.width - 18" :y2="line.y" stroke="#e5eaf1" />
                    <text :x="8" :y="line.y + 4" fill="#667085" font-size="11">{{ money(line.price) }}</text>
                  </g>
                  <g v-for="candle in klineChart.candles" :key="candle.key">
                    <line :x1="candle.x" :y1="candle.yHigh" :x2="candle.x" :y2="candle.yLow" :stroke="candle.color" />
                    <rect :x="candle.x - candle.width / 2" :y="candle.bodyY" :width="candle.width" :height="candle.bodyH" :fill="candle.color" opacity="0.88" />
                  </g>
                  <path :d="klineChart.maPath" fill="none" stroke="#3366cc" stroke-width="2" />
                </svg>
              </n-card>
              <aside class="side-stack">
                <n-card title="看趋势" size="small">
                  <div class="split"><span>MA5 / MA20</span><strong>{{ indicators?.latest.ma5 }} / {{ indicators?.latest.ma20 }}</strong></div>
                  <div class="split"><span>ADX</span><strong>{{ indicators?.latest.adx14 }}</strong></div>
                  <div class="split"><span>趋势判断</span><strong>{{ (indicators?.latest.ma5 ?? 0) > (indicators?.latest.ma20 ?? 0) ? "短期偏强" : "仍需观察" }}</strong></div>
                </n-card>
                <n-card title="看买卖点" size="small">
                  <div v-for="signal in signals" :key="signal.signal_type" class="list-item">
                    <div class="split"><strong>{{ signal.signal_type }}</strong><n-tag :type="signalTagType(signal.direction)" size="small">{{ signal.strength }}</n-tag></div>
                    <p>{{ signal.reason }}</p>
                    <small class="muted">触发 {{ signal.trigger_price }} · 失效 {{ signal.invalid_price }}</small>
                  </div>
                </n-card>
                <n-card title="看风险位" size="small">
                  <div class="split"><span>支撑 / 压力</span><strong>{{ indicators?.latest.support }} / {{ indicators?.latest.resistance }}</strong></div>
                  <div class="split"><span>ATR</span><strong>{{ indicators?.latest.atr14 }}</strong></div>
                  <div class="split"><span>最大回撤</span><strong>{{ indicators?.latest.maxDrawdown }}%</strong></div>
                </n-card>
              </aside>
            </section>

            <section v-if="activePage === 'ai' && aiPageView === 'overview'" class="page-grid ai-overview-grid">
              <n-card size="small" title="分析标的" class="ai-overview-main">
                <section v-if="analysisAsset" class="ai-asset-brief">
                  <div class="ai-asset-identity">
                    <n-tag size="small">{{ analysisAsset.market }}</n-tag>
                    <div>
                      <h2>{{ analysisAsset.name }}</h2>
                      <p class="muted mono">{{ analysisAsset.code }} · {{ analysisAsset.industry || "行业待补充" }}</p>
                    </div>
                  </div>
                  <n-button key="ai-stock-analysis-action" type="primary" size="large" :disabled="!analysisAssetId" :loading="analysisBusy" @click="openAIStockAnalysis">
                    AI分析该股票
                  </n-button>
                </section>

                <section v-if="analysisAsset" class="ai-overview-metrics">
                  <article>
                    <span>当前价</span>
                    <strong class="mono">{{ assetPrice(analysisAsset, analysisQuote?.price) }}</strong>
                    <small :class="changeClass(analysisQuote?.changePercent)">{{ percent(analysisQuote?.changePercent) }}</small>
                  </article>
                  <article>
                    <span>持仓成本 / 数量</span>
                    <strong class="mono">{{ analysisPositionRow ? `${assetPrice(analysisAsset, analysisPositionRow.position.cost)} / ${analysisPositionRow.position.quantity}` : "未持仓" }}</strong>
                    <small v-if="analysisPositionRow" :class="changeClass(analysisPositionRow.pnl)">{{ formatSignedMoney(analysisPositionRow.pnl) }} · {{ percent(analysisPositionRow.pnlPercent) }}</small>
                    <small v-else class="muted">可从自选继续观察</small>
                  </article>
                  <article>
                    <span>最近综合评分</span>
                    <strong class="mono">{{ currentAnalysisReport?.score ?? "--" }}</strong>
                    <small>{{ currentAnalysisReport ? `综合状态：${currentAnalysisReport.trend}` : "尚未分析" }}</small>
                  </article>
                  <article>
                    <span>证据覆盖</span>
                    <strong class="mono">{{ currentAnalysisReport ? `${currentAnalysisReport.coverage.percent}%` : "--" }}</strong>
                    <small>{{ currentAnalysisReport?.coverage.scoreAllowed ? "允许生成综合评分" : "等待完整证据" }}</small>
                  </article>
                </section>

                <section v-if="currentAnalysisReport?.overallAnalysis" class="ai-latest-conclusion">
                  <div class="split">
                    <div>
                      <h3>最近综合结论</h3>
                      <small class="muted">{{ currentAnalysisReport.dataTimestamp }}</small>
                    </div>
                    <n-tag :type="overallStanceTagType(currentAnalysisReport.overallAnalysis.stance)">{{ currentAnalysisReport.overallAnalysis.stance }}</n-tag>
                  </div>
                  <p>{{ currentAnalysisReport.overallAnalysis.conclusion }}</p>
                </section>
                <section v-else-if="currentAnalysisReport" class="ai-latest-conclusion">
                  <div class="split">
                    <div>
                      <h3>最近分析摘要</h3>
                      <small class="muted">{{ currentAnalysisReport.dataTimestamp }}</small>
                    </div>
                    <n-tag type="info">{{ currentAnalysisReport.trend }}</n-tag>
                  </div>
                  <p>{{ currentAnalysisReport.sections[0]?.conclusion || "报告已生成，可进入详情核对各维度依据。" }}</p>
                </section>
                <n-empty v-else description="尚未生成该股票的分析报告" class="ai-overview-empty" />
              </n-card>

              <aside class="side-stack">
                <n-card title="数据状态" size="small">
                  <div class="split"><span>行情来源</span><strong>{{ analysisQuote?.source || "未获取" }}</strong></div>
                  <div class="split"><span>行情时间</span><strong class="mono">{{ analysisQuote?.fetchedAt || "-" }}</strong></div>
                  <div class="split"><span>报告时间</span><strong class="mono">{{ currentAnalysisReport?.dataTimestamp || "-" }}</strong></div>
                  <div class="split"><span>持仓状态</span><strong>{{ analysisPositionRow ? analysisPositionRow.riskStatus : "未持仓" }}</strong></div>
                </n-card>
                <n-card title="实时热股观察" size="small">
                  <div v-for="item in hotRecommendations.slice(0, 4)" :key="item.id" class="list-item">
                    <div class="split">
                      <strong>{{ item.rank }}. {{ item.asset.name }}</strong>
                      <n-tag type="warning" size="small">{{ item.heatScore }}</n-tag>
                    </div>
                    <p>{{ item.reason }}</p>
                    <small class="muted">风险：{{ item.risk }}</small>
                  </div>
                  <n-empty v-if="!hotRecommendations.length" description="暂无真实热点数据" size="small" />
                </n-card>
                <n-card title="组合优先事项" size="small">
                  <p v-for="item in portfolio?.nextFocus" :key="item">· {{ item }}</p>
                  <n-empty v-if="!portfolio?.nextFocus?.length" description="暂无持仓事项" size="small" />
                </n-card>
              </aside>
            </section>

            <section v-if="activePage === 'ai' && aiPageView === 'analysis'" class="page-grid ai-grid">
              <section class="analysis-report-surface">
                <header class="analysis-report-title">
                  <h2>{{ analysisAsset?.name || "当前股票" }} · 四维证据分析</h2>
                  <span class="muted mono">{{ analysisAsset?.code || analysisAssetId }}</span>
                </header>
                <section class="report-head">
                  <div class="score-ring" :style="{ '--score': `${stockReport?.score ?? 0}%` }">
                    <div>
                      <strong>{{ stockReport?.score ?? "--" }}</strong>
                      <span>{{ stockReport?.score === null ? "覆盖不足" : "综合评分" }}</span>
                    </div>
                  </div>
                  <div>
                    <n-space>
                      <n-tag :type="stockReport?.score === null ? 'warning' : 'success'">综合状态：{{ stockReport?.trend }}</n-tag>
                      <n-tag v-if="stockReport" :type="stockReport.coverage.scoreAllowed ? 'success' : 'warning'">
                        数据覆盖 {{ stockReport.coverage.percent }}%
                      </n-tag>
                    </n-space>
                    <h2>{{ stockReport?.title }}</h2>
                    <p>截至 {{ stockReport?.dataTimestamp }}。AI 仅总结下方结构化证据，不补写行情、财务、资金流或新闻事实。</p>
                  </div>
                </section>
                <n-alert v-if="stockReport && !stockReport.coverage.scoreAllowed" type="warning" :bordered="false" class="report-coverage-alert">
                  缺少 {{ stockReport.coverage.missingDimensions.join("、") }}，覆盖率低于 60%，已禁止生成综合评分。
                </n-alert>
                <section v-if="stockReport?.overallAnalysis" class="overall-analysis">
                  <div class="split overall-analysis-head">
                    <div>
                      <h3>四维综合结论</h3>
                      <small class="muted">技术面、基本面、资金面、消息面联合判断</small>
                    </div>
                    <n-tag :type="overallStanceTagType(stockReport.overallAnalysis.stance)">{{ stockReport.overallAnalysis.stance }}</n-tag>
                  </div>
                  <p class="overall-conclusion">{{ stockReport.overallAnalysis.conclusion }}</p>
                  <div class="overall-dimension-grid">
                    <article v-for="item in stockReport.overallAnalysis.dimensionViews" :key="item.name">
                      <span>{{ item.name }}</span>
                      <strong>{{ item.score ?? "--" }}</strong>
                      <n-tag size="small" :type="dimensionSignalTagType(item.signal)">{{ item.signal }}</n-tag>
                    </article>
                  </div>
                  <div class="overall-points-grid">
                    <section>
                      <h4>主要支持因素</h4>
                      <p v-for="item in stockReport.overallAnalysis.supportingPoints" :key="`${item.dimension}-${item.text}`">
                        <n-tag size="small" type="success">{{ item.dimension }}</n-tag>{{ item.text }}
                      </p>
                      <p v-if="!stockReport.overallAnalysis.supportingPoints.length" class="muted">当前没有达到支持阈值的维度。</p>
                    </section>
                    <section>
                      <h4>主要风险因素</h4>
                      <p v-for="item in stockReport.overallAnalysis.riskPoints" :key="`${item.dimension}-${item.text}`">
                        <n-tag size="small" type="warning">{{ item.dimension }}</n-tag>{{ item.text }}
                      </p>
                      <p v-if="!stockReport.overallAnalysis.riskPoints.length" class="muted">当前没有达到风险阈值的维度。</p>
                    </section>
                  </div>
                  <n-alert :type="overallStanceAlertType(stockReport.overallAnalysis.stance)" :bordered="false" class="investment-judgment">
                    <template #header>投资观察判断</template>
                    {{ stockReport.overallAnalysis.investmentJudgment }}
                  </n-alert>
                  <small class="muted">{{ stockReport.overallAnalysis.methodology }}</small>
                </section>
                <section v-if="stockReport?.scoreBreakdown" class="score-breakdown">
                  <div class="split">
                    <h3>评分拆解</h3>
                    <small class="muted">
                      {{ stockReport.scoreBreakdown.scoringVersion }} · 证据置信度 {{ stockReport.evidenceConfidence ?? stockReport.confidence }}
                    </small>
                  </div>
                  <div class="table-wrap">
                    <table>
                      <thead><tr><th>维度</th><th>原始分</th><th>基础权重</th><th>有效权重</th><th>贡献</th><th>参与评分证据</th></tr></thead>
                      <tbody>
                        <tr v-for="dimension in stockReport.scoreBreakdown.dimensions" :key="dimension.name">
                          <td>{{ dimension.name }}</td>
                          <td>{{ dimension.rawScore ?? "不评分" }}</td>
                          <td>{{ (dimension.weight * 100).toFixed(0) }}%</td>
                          <td>{{ dimension.normalizedWeight === null ? "-" : `${(dimension.normalizedWeight * 100).toFixed(1)}%` }}</td>
                          <td>{{ dimension.contribution ?? "-" }}</td>
                          <td>
                            <span v-if="dimension.rawScore !== null">
                              正 {{ dimension.positiveEvidenceIds.length }} / 负 {{ dimension.negativeEvidenceIds.length }} / 中性 {{ dimension.neutralEvidenceIds.length }}
                            </span>
                            <span v-else class="muted">{{ dimension.notScoredReason }}</span>
                          </td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                  <small class="muted">{{ stockReport.scoreBreakdown.methodology }}</small>
                </section>
                <n-grid :cols="2" :x-gap="12" :y-gap="12" responsive="screen">
                  <n-gi v-for="section in stockReport?.sections" :key="section.name">
                    <n-card size="small" :title="section.name">
                      <template #header-extra>
                        <n-space :size="6">
                          <n-tag size="small" :type="dimensionSignalTagType(dimensionSignalFor(section.name))">
                            维度评分 {{ dimensionScoreFor(section.name) ?? "--" }}
                          </n-tag>
                          <n-tag size="small" :type="evidenceStatusTagType(section.status)">{{ evidenceStatusLabel(section) }}</n-tag>
                        </n-space>
                      </template>
                      <p>{{ section.conclusion }}</p>
                      <div class="evidence-list">
                        <article v-for="item in section.evidence" :key="item.id" class="evidence-row">
                          <div class="split">
                            <span>{{ item.label }}</span>
                            <strong :class="item.direction === 'positive' ? 'rise' : item.direction === 'negative' ? 'fall' : ''">{{ item.value }}{{ item.unit || "" }}</strong>
                          </div>
                          <small>
                            {{ item.source }}
                            · {{ item.reportPeriod ? `报告期 ${item.reportPeriod}` : item.tradingDay ? `交易日 ${item.tradingDay}` : item.dataTime || "时间未知" }}
                            <template v-if="item.fetchedAt"> · 抓取 {{ item.fetchedAt }}</template>
                            <a v-if="item.sourceUrl" :href="item.sourceUrl" target="_blank" rel="noreferrer">查看来源</a>
                          </small>
                          <small v-if="item.judgmentRule" class="muted">
                            {{ item.judgmentRule }}
                            <template v-if="item.scoreContribution !== null && item.scoreContribution !== undefined">
                              · 分数贡献 {{ item.scoreContribution >= 0 ? "+" : "" }}{{ item.scoreContribution }}
                            </template>
                          </small>
                        </article>
                      </div>
                      <n-alert v-if="section.error" type="warning" :bordered="false" class="dimension-error">
                        {{ dimensionErrorText(section.name, section.status) }}
                      </n-alert>
                    </n-card>
                  </n-gi>
                </n-grid>
              </section>
              <aside class="side-stack">
                <n-card title="触发条件" size="small">
                  <div v-for="item in stockReport?.triggers" :key="item" class="decision-list-item">
                    <span class="decision-index">{{ (stockReport?.triggers.indexOf(item) ?? 0) + 1 }}</span>
                    <p>{{ item }}</p>
                  </div>
                  <n-empty v-if="!stockReport?.triggers?.length" description="暂无有效触发条件" size="small" />
                </n-card>
                <n-card title="失效条件" size="small">
                  <div v-for="item in stockReport?.invalidConditions" :key="item" class="decision-list-item risk">
                    <span class="decision-index">{{ (stockReport?.invalidConditions.indexOf(item) ?? 0) + 1 }}</span>
                    <p>{{ item }}</p>
                  </div>
                  <n-empty v-if="!stockReport?.invalidConditions?.length" description="暂无明确失效条件" size="small" />
                </n-card>
                <n-card title="观察清单" size="small">
                  <label v-for="item in stockReport?.checklist" :key="item" class="checklist-row">
                    <n-checkbox />
                    <span>{{ item }}</span>
                  </label>
                  <n-empty v-if="!stockReport?.checklist?.length" description="暂无观察事项" size="small" />
                </n-card>
              </aside>
            </section>

            <section v-if="activePage === 'strategy'" class="page-grid strategy-grid">
              <aside class="side-stack">
                <n-card title="验证规则" size="small">
                  <n-space vertical>
                    <n-select v-model:value="selectedStrategy" :options="strategyOptions" />
                    <n-select v-model:value="selectedAssetId" filterable :options="assetOptions" />
                    <n-tag type="info">手续费 0.03% · 滑点 0.1%</n-tag>
                    <n-alert type="warning">历史不代表未来，策略只用于验证纪律。</n-alert>
                  </n-space>
                </n-card>
                <n-card title="用途" size="small">
                  <p>验证卖出纪律、比较持仓规则、过滤热门股票，避免只凭感觉加仓或清仓。</p>
                </n-card>
              </aside>
              <div class="main-stack">
                <n-grid :cols="4" :x-gap="12" :y-gap="12" responsive="screen">
                  <n-gi v-for="item in backtestMetrics" :key="item.label">
                    <n-card size="small">
                      <n-statistic :label="item.label" :value="item.value" />
                    </n-card>
                  </n-gi>
                </n-grid>
                <n-card title="收益曲线" size="small">
                  <svg class="chart-svg small" :viewBox="`0 0 ${equityChart.width} ${equityChart.height}`">
                    <rect :width="equityChart.width" :height="equityChart.height" fill="#fff" />
                    <path :d="equityChart.path" fill="none" stroke="#159a73" stroke-width="3" />
                  </svg>
                </n-card>
                <n-card title="交易明细" size="small">
                  <div class="table-wrap">
                    <table>
                      <thead><tr><th>日期</th><th>方向</th><th>价格</th><th>数量</th><th>收益</th><th>原因</th></tr></thead>
                      <tbody>
                        <tr v-for="trade in backtest?.trades.slice(-12)" :key="`${trade.date}-${trade.side}-${trade.price}`">
                          <td>{{ trade.date }}</td>
                          <td><n-tag size="small" :type="trade.side === 'buy' ? 'success' : 'warning'">{{ trade.side === "buy" ? "买入" : "卖出" }}</n-tag></td>
                          <td>{{ money(trade.price) }}</td>
                          <td>{{ trade.quantity }}</td>
                          <td :class="changeClass(trade.pnl || 0)">{{ trade.pnl === undefined ? "-" : formatSignedMoney(trade.pnl) }}</td>
                          <td>{{ trade.reason }}</td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                </n-card>
              </div>
            </section>

            <section v-if="activePage === 'research'" class="page-grid research-grid">
              <div class="main-stack">
                <n-card title="每日自动发布" size="small">
                  <div class="split"><span>状态</span><n-tag type="success">{{ dailyResearch?.status }}</n-tag></div>
                  <div class="split"><span>发布时间</span><strong>{{ dailyResearch?.publishTime }}</strong></div>
                  <div class="split"><span>下一次运行</span><strong>{{ dailyResearch?.nextRun }}</strong></div>
                  <div class="split"><span>API</span><code>{{ dailyResearch?.apiEndpoint }}</code></div>
                  <div class="research-summary">
                    <strong>今日市场结论</strong>
                    <p>{{ dailyResearch?.marketSummary || "等待真实市场数据" }}</p>
                    <small class="muted">交易日 {{ dailyResearch?.tradingDay || "-" }} · 来源 {{ dailyResearch?.source || "-" }}</small>
                  </div>
                </n-card>
                <n-card title="自持股每日摘要" size="small">
                  <div v-for="item in dailyResearch?.holdingSummaries" :key="item.symbol" class="list-item">
                    <div class="split"><strong>{{ item.name }}</strong><n-tag size="small">{{ item.action }}</n-tag></div>
                    <p>{{ item.summary }}</p>
                    <div class="tag-row"><n-tag v-for="point in item.keyPoints" :key="point" size="small">{{ point }}</n-tag></div>
                  </div>
                  <n-empty v-if="!dailyResearch?.holdingSummaries.length" size="small" description="当前没有持仓，行业日报与候选观察股仍可使用。" />
                </n-card>
                <n-card title="候选观察股票（非投资建议）" size="small">
                  <div v-for="item in dailyResearch?.stockCandidates" :key="item.asset.id" class="list-item research-candidate">
                    <div class="split">
                      <strong>{{ item.rank }}. {{ item.asset.name }} <small class="muted mono">{{ item.asset.code }}</small></strong>
                      <n-tag size="small" type="warning">{{ item.score }}</n-tag>
                    </div>
                    <p>{{ item.reason }}</p>
                    <small class="muted">{{ item.risk }}</small>
                    <n-space justify="space-between" align="center">
                      <div class="tag-row"><n-tag size="small">{{ item.action }}</n-tag><n-tag size="small">{{ item.industry || "未分类" }}</n-tag></div>
                      <n-space :size="6"><n-button size="tiny" secondary @click="openResearchCandidate(item.asset)">K线</n-button><n-button size="tiny" type="primary" :disabled="existingWatchlistAssetIds.has(item.asset.id)" @click="addMarketAssetToWatchlist(item.asset)">{{ existingWatchlistAssetIds.has(item.asset.id) ? "已在自选" : "加入自选" }}</n-button></n-space>
                    </n-space>
                  </div>
                  <n-empty v-if="!dailyResearch?.stockCandidates.length" size="small" description="当前真实行情不足，暂不生成候选观察股。" />
                  <n-alert v-if="dailyResearch?.disclaimer" type="warning" :bordered="false">{{ dailyResearch.disclaimer }}</n-alert>
                </n-card>
              </div>
              <aside class="side-stack">
                <n-card title="新闻 / 公告 / 研报摘录" size="small">
                  <div v-for="item in researchItems" :key="item.title" class="list-item">
                    <div class="split"><strong>{{ item.title }}</strong><n-tag size="small">{{ item.impact }}</n-tag></div>
                    <p>{{ item.type }} · {{ item.summary }}</p>
                  </div>
                </n-card>
                <n-card title="行业研究日报" size="small">
                  <div v-for="item in dailyResearch?.industryBriefs" :key="item.industry" class="list-item">
                    <div class="split"><strong>{{ item.industry }}</strong><n-space :size="5"><n-tag size="small" :type="item.direction === '偏强' ? 'error' : item.direction === '偏弱' ? 'success' : 'default'">{{ item.direction }}</n-tag><n-tag size="small" type="info">{{ item.signal }}</n-tag></n-space></div>
                    <p>{{ item.summary }}</p>
                    <div class="tag-row"><n-tag size="small">净流入 {{ money(item.inflow) }} 亿</n-tag><n-tag size="small">强度 {{ item.strength }}</n-tag><n-tag v-if="item.leaderName" size="small">领涨 {{ item.leaderName }}</n-tag></div>
                    <small class="muted">{{ item.risk }}</small>
                  </div>
                </n-card>
              </aside>
            </section>

            <section v-if="activePage === 'tasks'" class="page-grid tasks-grid">
              <n-card title="后台刷新状态" size="small">
                <template #header-extra>
                  <n-space>
                    <n-tag :type="refreshStatus?.running ? 'success' : 'default'" size="small">{{ refreshStatus?.running ? "运行中" : "已暂停" }}</n-tag>
                    <n-button size="small" type="primary" @click="runRefreshNow">立即刷新</n-button>
                  </n-space>
                </template>
                <div class="refresh-status">
                  <div>
                    <span>刷新范围</span>
                    <strong>{{ refreshScopeText }}</strong>
                  </div>
                  <div>
                    <span>刷新间隔</span>
                    <strong>{{ realtimeConfig?.intervalSeconds || "-" }} 秒</strong>
                  </div>
                  <div>
                    <span>成功 / 失败</span>
                    <strong>{{ refreshStatus?.refreshedAssets ?? "-" }} / {{ refreshStatus?.failedAssets ?? "-" }}</strong>
                  </div>
                  <div>
                    <span>数据源</span>
                    <strong>{{ refreshStatus?.source || "-" }}</strong>
                  </div>
                </div>
                <div class="run-summary">
                  <div class="split"><span>上次刷新</span><strong>{{ refreshStatus?.lastRunAt || "-" }}</strong></div>
                  <div class="split"><span>下次刷新</span><strong>{{ refreshStatus?.nextRunAt || "-" }}</strong></div>
                  <p>{{ refreshStatus?.message }}</p>
                </div>
              </n-card>

              <n-card title="自动任务" size="small">
                <div v-for="task in tasks" :key="task.id" class="task-row">
                  <div>
                    <strong>{{ task.name }}</strong>
                    <p>{{ task.type }} · {{ task.schedule }} · {{ task.channel }}</p>
                  </div>
                  <n-space>
                    <n-tag :type="taskTagType(task.status)" size="small">{{ taskStatusLabel(task.status) }}</n-tag>
                    <n-button size="small" @click="runTask(task.id)">运行</n-button>
                  </n-space>
                </div>
              </n-card>

              <n-card title="最近刷新日志" size="small" class="wide-card">
                <div class="log-list">
                  <article v-for="log in taskLogs" :key="log.id" class="log-row">
                    <div>
                      <strong>{{ log.taskName }}</strong>
                      <p>{{ log.startedAt }} · {{ log.source }} · {{ log.durationMs }}ms</p>
                    </div>
                    <div class="log-result">
                      <n-tag :type="log.status === 'success' ? 'success' : log.status === 'running' ? 'warning' : 'error'" size="small">{{ log.status }}</n-tag>
                      <span>{{ log.successCount }} 成功 / {{ log.failedCount }} 失败</span>
                    </div>
                    <p>{{ log.message }}</p>
                  </article>
                </div>
              </n-card>
            </section>

            <section v-if="activePage === 'settings'" class="page-grid settings-grid">
              <n-card title="实时抓取设置" size="small" class="wide-card">
                <template #header-extra>
                  <n-space>
                    <n-tag size="small" :type="realtimeConfig?.enabled ? 'success' : 'default'">{{ realtimeConfig?.enabled ? "启用" : "暂停" }}</n-tag>
                    <n-button size="small" type="primary" @click="saveRealtimeConfig">保存设置</n-button>
                  </n-space>
                </template>
                <div v-if="realtimeConfig" class="settings-form">
                  <label class="form-line">
                    <span>实时抓取</span>
                    <n-switch v-model:value="realtimeConfig.enabled" />
                  </label>
                  <label class="form-line">
                    <span>刷新范围</span>
                    <n-select v-model:value="realtimeConfig.scope" :options="refreshScopeOptions" size="small" />
                  </label>
                  <label class="form-line">
                    <span>刷新间隔</span>
                    <n-input-number v-model:value="realtimeConfig.intervalSeconds" size="small" :min="15" :max="600" :step="15">
                      <template #suffix>秒</template>
                    </n-input-number>
                  </label>
                  <label class="form-line">
                    <span>缓存 TTL</span>
                    <n-input-number v-model:value="realtimeConfig.cacheTtlSeconds" size="small" :min="15" :max="1800" :step="15">
                      <template #suffix>秒</template>
                    </n-input-number>
                  </label>
                  <label class="form-line">
                    <span>交易时段</span>
                    <n-input v-model:value="realtimeConfig.tradingHours" size="small" />
                  </label>
                  <label class="form-line">
                    <span>失败重试</span>
                    <n-input-number v-model:value="realtimeConfig.retryTimes" size="small" :min="0" :max="5" />
                  </label>
                  <label class="form-line source-line">
                    <span>数据源优先级</span>
                    <n-select v-model:value="realtimeConfig.dataSources" :options="refreshSourceOptions" multiple size="small" />
                  </label>
                  <label class="form-line">
                    <span>只在交易日</span>
                    <n-switch v-model:value="realtimeConfig.tradingDayOnly" />
                  </label>
                  <label class="form-line">
                    <span>触发风险提示</span>
                    <n-switch v-model:value="realtimeConfig.alertOnRisk" />
                  </label>
                </div>
                <div class="setting-note">
                  Local API 模式下配置保存到 SQLite，并由本地 scheduler 刷新 Quote、风险提示和热股推荐。发布版只返回实时源或本地真实缓存，不生成模拟行情。
                </div>
              </n-card>
              <n-card title="数据源配置" size="small">
                <template #header-extra>
                  <n-space :size="6">
                    <n-button size="small" secondary :loading="dataSourceBusy" @click="runConfiguredDataFetch">立即抓取</n-button>
                    <n-button size="small" secondary @click="openDataSourceModal">配置</n-button>
                  </n-space>
                </template>
                <n-alert type="info" :bordered="false" class="setting-inline-note">启用数据源后，将它加入上方“数据源优先级”；“立即抓取”会按该顺序刷新当前自选或持仓。</n-alert>
                <div v-for="source in dataSourceConfigs" :key="source.id" class="split line-item">
                  <div>
                    <strong>{{ source.name }}</strong>
                    <div class="muted">{{ source.markets.join(" / ") }} · {{ source.capabilities.join("、") }}</div>
                  </div>
                  <n-tag :type="source.enabled ? 'success' : 'default'" size="small">{{ source.enabled ? (source.requiresApiKey && !source.apiKeyConfigured ? "待填 Key" : "已启用") : "未启用" }}</n-tag>
                </div>
                <n-empty v-if="!dataSourceConfigs.length" size="small" description="正在读取本地数据源配置" />
              </n-card>
              <n-card title="金融 MCP 连接器" size="small">
                <template #header-extra><n-button size="small" secondary @click="openMCPModal">管理</n-button></template>
                <n-alert type="info" :bordered="false" class="setting-inline-note">只读连接腾讯自选股与通达信。仅申请 read / mcp.read，不开放自选、提醒或模拟交易写入。</n-alert>
                <div v-for="provider in mcpProviders" :key="provider.id" class="split line-item">
                  <div><strong>{{ provider.name }}</strong><div class="muted">{{ provider.scope }} · {{ provider.capabilities.join("、") }}</div></div>
                  <n-tag :type="provider.connected ? 'success' : 'default'" size="small">{{ provider.connected ? "已连接" : "未连接" }}</n-tag>
                </div>
                <n-empty v-if="!mcpProviders.length" size="small" description="正在读取金融 MCP 状态" />
              </n-card>
              <n-card title="AI 模型配置" size="small">
                <template #header-extra><n-button size="small" secondary @click="openAIProviderModal">配置</n-button></template>
                <n-alert type="info" :bordered="false" class="setting-inline-note">支持 OpenAI、DeepSeek、小米 MiMo、Ollama 和自定义兼容接口。填写 Base URL、模型名称与 Key 后保存并测试。</n-alert>
                <div class="list-item">
                  <div class="split"><strong>{{ aiProviderLabel }}</strong><n-tag :type="aiProviderConfig?.enabled ? 'success' : 'default'" size="small">{{ aiProviderConfig?.enabled ? "已启用" : "未启用" }}</n-tag></div>
                  <p>{{ aiProviderConfig?.baseUrl || "尚未配置 API 地址" }}</p>
                  <div class="split line-item"><span>{{ aiProviderConfig?.model || "未配置模型" }}</span><n-tag :type="aiProviderConfig?.apiKeyConfigured || aiProviderConfig?.provider === 'ollama' ? 'success' : 'default'" size="small">{{ aiProviderConfig?.provider === 'ollama' ? "无需 Key" : aiProviderConfig?.apiKeyConfigured ? "Key 已配置" : "未配置 Key" }}</n-tag></div>
                </div>
              </n-card>
              <n-card title="分红税率模板" size="small">
                <template #header-extra><n-button size="small" secondary @click="openDividendTaxRuleModal">管理</n-button></template>
                <div v-if="dividendTaxRules.length" class="list-item">
                  <div v-for="rule in dividendTaxRules.slice(0, 3)" :key="rule.id" class="split line-item"><span>{{ rule.name }} · {{ rule.market }}</span><strong>{{ percent(rule.rate * 100) }}</strong></div>
                </div>
                <n-empty v-else size="small" description="未设置，自动税额将为 0" />
              </n-card>
              <n-card title="本地配置" size="small">
                <div class="split"><span>SQLite</span><strong>用户目录 / yanpan.db</strong></div>
                <div class="split"><span>代理</span><strong>未启用</strong></div>
                <div class="split"><span>feature_flags</span><strong>本项目自有开关</strong></div>
                <n-space class="local-data-actions">
                  <n-button size="small" secondary :loading="actionBusy" @click="createDatabaseBackup">备份数据库</n-button>
                  <n-button size="small" type="error" secondary :loading="actionBusy" @click="clearDemoData">清理演示数据</n-button>
                </n-space>
              </n-card>
            </section>

            <section v-if="activePage === 'about'" class="page-grid settings-grid">
              <n-card title="版本信息" size="small">
                <p>知行股析 v0.1 Vue/Wails 前端原型。</p>
                <p>当前运行模式：{{ apiModeLabel }}。发布版调用本地 Go HTTP API，数据源失败时只显示最近一次真实缓存或明确错误。</p>
              </n-card>
              <n-card title="免责声明" size="small">
                <p>所有分析仅用于学习与复盘。任何评分、信号、回测和 AI 摘要都不构成投资建议，也不承诺未来收益。</p>
              </n-card>
              <n-card title="数据源说明" size="small">
                <p>页面顶部会标注实际数据来源、数据时间、交易日和缓存状态。东方财富用于批量报价；腾讯、通达信仅作为 A 股 K 线备用源；Tushare 仅在收盘后任务中使用。</p>
              </n-card>
            </section>
          </template>
        </n-layout-content>

        <n-layout-footer class="bottom-nav">
          <button v-for="page in pages" :key="page.key" class="nav-item" :class="{ active: activePage === page.key }" @click="selectPage(page.key)">
            <span>{{ page.icon }}</span>
            <b>{{ page.label }}</b>
          </button>
        </n-layout-footer>

        <button class="assistant-tab" type="button" @click="assistantOpen = true">AI 助手</button>
        <n-drawer v-model:show="assistantOpen" :width="460" placement="right">
          <n-drawer-content title="AI 助手">
            <div class="chat-list">
              <div v-for="(message, index) in assistantMessages" :key="index" class="chat-bubble" :class="{ user: message.role === 'user' }">
                {{ message.content }}
              </div>
            </div>
            <template #footer>
              <n-space class="assistant-input">
                <n-input v-model:value="assistantInput" placeholder="问我持仓、K线、风险或回测" @keyup.enter="sendAssistantMessage" />
                <n-button type="primary" @click="sendAssistantMessage">发送</n-button>
              </n-space>
            </template>
          </n-drawer-content>
        </n-drawer>

        <n-modal v-model:show="showAddWatchlistModal" preset="card" :title="watchlistModalTitle" class="work-modal" :style="{ width: '520px' }">
          <div class="modal-stack">
            <label class="form-line">
              <span>股票</span>
              <n-select
                v-model:value="addWatchlistAssetId"
                filterable
                remote
                clearable
                :options="addWatchlistAssetOptions"
                :loading="assetSearchBusy"
                placeholder="搜索股票名称 / 代码"
                @search="searchAssetsForSelection"
              />
            </label>
            <label class="form-line">
              <span>分组</span>
              <n-select v-model:value="addWatchlistGroupId" :options="addWatchlistGroupOptions" placeholder="选择自选分组" />
            </label>
            <n-alert type="info" :bordered="false">
              {{ watchlistModalMode === "group" ? "分组修改会立即保存到当前数据源。" : "添加后会写入当前数据源。" }}后端开启时保存到 SQLite；后端不可用时保存到本次 Mock 会话。
            </n-alert>
            <n-alert v-if="addWatchlistAssetId && existingWatchlistAssetIds.has(addWatchlistAssetId)" type="warning" :bordered="false">
              该股票已经在自选中，确认后会移动到新的分组。
            </n-alert>
          </div>
          <template #footer>
            <n-space justify="end">
              <n-button @click="showAddWatchlistModal = false">取消</n-button>
              <n-button type="primary" :loading="actionBusy" :disabled="!addWatchlistAssetId" @click="saveWatchlist">{{ watchlistModalMode === "group" ? "保存分组" : "确认添加" }}</n-button>
            </n-space>
          </template>
        </n-modal>

        <n-modal v-model:show="showRemoveWatchlistModal" preset="card" title="删除自选" class="work-modal" :style="{ width: '480px' }" :mask-closable="!removeWatchlistBusy">
          <div class="modal-stack">
            <n-alert type="warning" :bordered="false">
              确认从自选中删除 {{ removeWatchlistTarget?.asset.name || removeWatchlistTarget?.asset.id || "该股票" }}？
            </n-alert>
            <p class="muted">本操作只删除自选记录，不会删除持仓、交易记录或历史分析数据。</p>
          </div>
          <template #footer>
            <n-space justify="end">
              <n-button :disabled="removeWatchlistBusy" @click="showRemoveWatchlistModal = false">取消</n-button>
              <n-button type="error" :loading="removeWatchlistBusy" @click="confirmRemoveWatchlist">确认删除</n-button>
            </n-space>
          </template>
        </n-modal>

        <n-modal v-model:show="showPositionModal" preset="card" title="持仓管理" class="work-modal" :style="{ width: '580px' }">
          <div class="modal-stack">
            <n-alert v-if="formError" type="error" :bordered="false">{{ formError }}</n-alert>
            <label class="form-line">
              <span>股票</span>
              <n-select v-model:value="positionForm.assetId" filterable :options="addWatchlistAssetOptions" placeholder="选择证券或基金" />
            </label>
            <label class="form-line">
              <span>持仓数量</span>
              <n-input-number v-model:value="positionForm.quantity" :min="0.0001" :precision="4" />
            </label>
            <label class="form-line">
              <span>平均成本</span>
              <n-input-number v-model:value="positionForm.cost" :min="0.0001" :precision="4" />
            </label>
            <label class="form-line">
              <span>账户</span>
              <n-input v-model:value="positionForm.account" placeholder="例如：长线账户" />
            </label>
            <label class="form-line">
              <span>止损价</span>
              <n-input-number v-model:value="positionForm.stopLoss" :min="0" :precision="4" clearable />
            </label>
            <label class="form-line">
              <span>止盈价</span>
              <n-input-number v-model:value="positionForm.takeProfit" :min="0" :precision="4" clearable />
            </label>
            <n-alert type="info" :bordered="false">直接编辑持仓适合初始化或校正；日常买卖请使用“录入交易”，系统会自动调整数量和成本。</n-alert>
          </div>
          <template #footer>
            <n-space justify="space-between">
              <n-button v-if="positionForm.assetId && positionByAsset(positionForm.assetId)" type="error" secondary :loading="actionBusy" @click="removePosition">清空持仓</n-button>
              <span v-else></span>
              <n-space>
                <n-button @click="showPositionModal = false">取消</n-button>
                <n-button type="primary" :loading="actionBusy" @click="savePosition">保存持仓</n-button>
              </n-space>
            </n-space>
          </template>
        </n-modal>

        <n-modal v-model:show="showTransactionModal" preset="card" :title="transactionModalTitle" class="work-modal" :style="{ width: '720px' }">
          <div class="modal-stack">
            <n-alert v-if="formError" type="error" :bordered="false">{{ formError }}</n-alert>
            <label class="form-line">
              <span>股票</span>
              <n-select v-model:value="transactionForm.assetId" filterable :disabled="Boolean(editingTransactionId)" :options="addWatchlistAssetOptions" placeholder="选择证券或基金" @update:value="loadTransactions" />
            </label>
            <label class="form-line">
              <span>账户</span>
              <n-input v-model:value="transactionForm.account" :disabled="Boolean(editingTransactionId)" placeholder="例如：主账户" />
            </label>
            <label class="form-line">
              <span>方向</span>
              <n-radio-group v-model:value="transactionForm.side" name="transaction-side">
                <n-radio-button value="buy">买入</n-radio-button>
                <n-radio-button value="sell">卖出</n-radio-button>
              </n-radio-group>
            </label>
            <label class="form-line">
              <span>交易日期</span>
              <n-input v-model:value="transactionForm.date" placeholder="YYYY-MM-DD" />
            </label>
            <label class="form-line">
              <span>成交价格</span>
              <n-input-number v-model:value="transactionForm.price" :min="0.0001" :precision="4" />
            </label>
            <label class="form-line">
              <span>成交数量</span>
              <n-input-number v-model:value="transactionForm.quantity" :min="0.0001" :precision="4" />
            </label>
            <label class="form-line">
              <span>手续费</span>
              <n-input-number v-model:value="transactionForm.fee" :min="0" :precision="2" />
            </label>
            <n-alert v-if="transactionForm.side === 'sell'" type="warning" :bordered="false">
              {{ editingTransactionId ? "保存后会按交易日期重放该标的流水，并重新校验可用持仓。" : `当前可卖 ${positionByAsset(transactionForm.assetId)?.quantity ?? 0}。卖出后成本保持不变，全部卖出会清空持仓。` }}
            </n-alert>
            <div>
              <h3 class="modal-section-title">最近交易</h3>
              <div v-if="transactions.length" class="table-wrap compact-table">
                <table>
                  <thead><tr><th>日期</th><th>账户</th><th>方向</th><th>价格</th><th>数量</th><th>手续费</th><th>操作</th></tr></thead>
                  <tbody>
                    <tr v-for="item in transactions" :key="item.id">
                      <td>{{ item.date }}</td>
                      <td>{{ item.account || "默认账户" }}</td>
                      <td><n-tag size="small" :type="item.side === 'buy' ? 'error' : 'success'">{{ item.side === "buy" ? "买入" : "卖出" }}</n-tag></td>
                      <td class="mono">{{ money(item.price, 4) }}</td>
                      <td class="mono">{{ item.quantity }}</td>
                      <td class="mono">{{ money(item.fee) }}</td>
                      <td>
                        <n-space :size="4">
                          <n-button size="tiny" secondary @click="editTransaction(item)">编辑</n-button>
                          <n-button size="tiny" type="error" secondary :loading="actionBusy" @click="removeTransaction(item)">删除</n-button>
                        </n-space>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <n-empty v-else size="small" description="暂无交易记录" />
            </div>
          </div>
          <template #footer>
            <n-space justify="end">
              <n-button v-if="editingTransactionId" secondary @click="resetTransactionForm">取消编辑</n-button>
              <n-button @click="showTransactionModal = false">取消</n-button>
              <n-button type="primary" :loading="actionBusy" @click="saveTransaction">{{ editingTransactionId ? "保存修改" : "保存交易" }}</n-button>
            </n-space>
          </template>
        </n-modal>

        <n-modal v-model:show="showCorporateActionModal" preset="card" :title="corporateActionModalTitle" class="work-modal" :style="{ width: '760px', maxWidth: 'calc(100vw - 32px)' }">
          <div class="modal-stack">
            <n-alert v-if="corporateActionError" type="error" :bordered="false">{{ corporateActionError }}</n-alert>
            <label class="form-line">
              <span>股票</span>
              <n-select v-model:value="corporateActionForm.assetId" filterable :disabled="Boolean(editingCorporateActionId)" :options="addWatchlistAssetOptions" placeholder="选择股票" @update:value="loadCorporateActions" />
            </label>
            <label class="form-line">
              <span>行为类型</span>
              <n-radio-group v-model:value="corporateActionForm.type" name="corporate-action-type">
                <n-radio-button value="dividend">现金分红</n-radio-button>
                <n-radio-button value="split">拆股 / 合股</n-radio-button>
              </n-radio-group>
            </label>
            <label class="form-line">
              <span>除权 / 生效日期</span>
              <n-input v-model:value="corporateActionForm.date" placeholder="YYYY-MM-DD" />
            </label>
            <template v-if="corporateActionForm.type === 'dividend'">
              <label class="form-line">
                <span>每股现金分红</span>
                <n-input-number v-model:value="corporateActionForm.cashPerShare" :min="0.000001" :precision="6" />
              </label>
              <label class="form-line">
                <span>税额方式</span>
                <n-radio-group v-model:value="corporateActionForm.taxMode" name="tax-mode"><n-radio-button value="auto">自动模板</n-radio-button><n-radio-button value="manual">手工录入</n-radio-button></n-radio-group>
              </label>
              <label v-if="corporateActionForm.taxMode === 'manual'" class="form-line">
                <span>税费总额</span>
                <n-input-number v-model:value="corporateActionForm.taxAmount" :min="0" :precision="4" />
              </label>
              <n-alert v-else type="info" :bordered="false">自动模式会按生效日持股和设置页中匹配的市场税率计算税额；未匹配规则时按 0 处理。</n-alert>
            </template>
            <label v-else class="form-line">
              <span>拆股比例</span>
              <n-input-number v-model:value="corporateActionForm.splitRatio" :min="0.000001" :precision="6" />
            </label>
            <label class="form-line">
              <span>备注</span>
              <n-input v-model:value="corporateActionForm.note" placeholder="例如：10 转 5；每 10 股派 2.0" />
            </label>
            <n-alert type="info" :bordered="false">现金分红会按生效日持股计入分红收益；拆股会同步调整数量与平均成本。保存、编辑或删除后都会重放该标的账本。</n-alert>
            <div>
              <h3 class="modal-section-title">公司行为记录</h3>
              <div v-if="corporateActions.length" class="table-wrap compact-table">
                <table>
                  <thead><tr><th>日期</th><th>类型</th><th>参数</th><th>备注</th><th>操作</th></tr></thead>
                  <tbody>
                    <tr v-for="action in corporateActions" :key="action.id">
                      <td>{{ action.date }}</td>
                      <td><n-tag size="small" :type="action.type === 'dividend' ? 'success' : 'warning'">{{ action.type === "dividend" ? "现金分红" : "拆股 / 合股" }}</n-tag></td>
                      <td class="mono">{{ action.type === "dividend" ? `每股 ${money(action.cashPerShare, 6)}，税 ${money(action.taxAmount, 4)}` : `比例 ${money(action.splitRatio, 6)}` }}</td>
                      <td>{{ action.note || "-" }}</td>
                      <td><n-space :size="4"><n-button size="tiny" secondary @click="editCorporateAction(action)">编辑</n-button><n-button size="tiny" type="error" secondary :loading="actionBusy" @click="removeCorporateAction(action)">删除</n-button></n-space></td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <n-empty v-else size="small" description="暂无公司行为记录" />
            </div>
          </div>
          <template #footer>
            <n-space justify="end">
              <n-button v-if="editingCorporateActionId" secondary @click="resetCorporateActionForm">取消编辑</n-button>
              <n-button @click="showCorporateActionModal = false">关闭</n-button>
              <n-button type="primary" :loading="actionBusy" @click="saveCorporateAction">{{ editingCorporateActionId ? "保存修改" : "保存公司行为" }}</n-button>
            </n-space>
          </template>
        </n-modal>

        <n-modal v-model:show="showDividendTaxRuleModal" preset="card" title="分红税率模板" class="work-modal" :style="{ width: '700px', maxWidth: 'calc(100vw - 32px)' }">
          <div class="modal-stack">
            <label class="form-line"><span>模板名称</span><n-input v-model:value="dividendTaxRuleForm.name" placeholder="例如：A股持股不足 1 个月" /></label>
            <label class="form-line"><span>市场</span><n-select v-model:value="dividendTaxRuleForm.market" :options="dividendTaxMarketOptions" /></label>
            <label class="form-line"><span>税率</span><n-input-number v-model:value="dividendTaxRuleForm.rate" :min="0" :max="1" :step="0.01"><template #suffix>0-1</template></n-input-number></label>
            <label class="form-line"><span>生效起始</span><n-input v-model:value="dividendTaxRuleForm.effectiveFrom" placeholder="YYYY-MM-DD，可留空" /></label>
            <label class="form-line"><span>生效截止</span><n-input v-model:value="dividendTaxRuleForm.effectiveTo" placeholder="YYYY-MM-DD，可留空" /></label>
            <label class="form-line"><span>启用</span><n-switch v-model:value="dividendTaxRuleForm.enabled" /></label>
            <div v-if="dividendTaxRules.length" class="table-wrap compact-table"><table><thead><tr><th>名称</th><th>市场</th><th>税率</th><th>有效期</th><th>操作</th></tr></thead><tbody><tr v-for="rule in dividendTaxRules" :key="rule.id"><td>{{ rule.name }}</td><td>{{ rule.market }}</td><td>{{ percent(rule.rate * 100) }}</td><td>{{ rule.effectiveFrom || '-' }} ~ {{ rule.effectiveTo || '-' }}</td><td><n-button size="tiny" type="error" secondary @click="removeDividendTaxRule(rule.id)">删除</n-button></td></tr></tbody></table></div>
          </div>
          <template #footer><n-space justify="end"><n-button @click="showDividendTaxRuleModal = false">关闭</n-button><n-button type="primary" :loading="actionBusy" @click="saveDividendTaxRule">保存模板</n-button></n-space></template>
        </n-modal>

        <n-modal v-model:show="showAIProviderModal" preset="card" title="AI 模型 API 配置" class="work-modal" :style="{ width: '680px', maxWidth: 'calc(100vw - 32px)' }">
          <div class="modal-stack">
            <n-alert type="info" :bordered="false">填写要求：OpenAI、DeepSeek、小米 MiMo 和自定义兼容接口必须提供完整 Base URL、模型名称和 API Key；选择“小米 MiMo”会自动填入官方兼容地址和默认模型。Ollama 使用本机地址且无需 Key。所有 Key 仅保存在本机 macOS 钥匙串。</n-alert>
            <n-alert v-if="aiProviderError" type="error" :bordered="false">{{ aiProviderError }}</n-alert>
            <n-alert v-if="aiProviderTestMessage" :type="aiProviderTestOK ? 'success' : 'warning'" :bordered="false">{{ aiProviderTestMessage }}</n-alert>
            <label class="form-line"><span>提供商</span><n-select v-model:value="aiProviderForm.provider" :options="aiProviderOptions" @update:value="applyAIProviderDefaults" /></label>
            <label class="form-line"><span>Base URL</span><n-input v-model:value="aiProviderForm.baseUrl" placeholder="https://api.openai.com/v1" /></label>
            <label class="form-line"><span>模型</span><n-input v-model:value="aiProviderForm.model" placeholder="例如 gpt-4.1-mini、deepseek-chat 或 qwen2.5" /></label>
            <label class="form-line"><span>API Key</span><n-input v-model:value="aiProviderForm.apiKey" type="password" show-password-on="click" placeholder="留空则保持已有 Key" /></label>
            <label class="form-line"><span>启用模型</span><n-switch v-model:value="aiProviderForm.enabled" /></label>
            <label v-if="aiProviderConfig?.apiKeyConfigured" class="switch-line"><span>清除已保存 Key</span><n-switch v-model:value="aiProviderForm.clearApiKey" /></label>
          </div>
          <template #footer><n-space justify="end"><n-button @click="showAIProviderModal = false">关闭</n-button><n-button secondary :loading="aiProviderBusy" @click="testAIProvider">保存并测试</n-button><n-button type="primary" :loading="aiProviderBusy" @click="saveAIProviderConfig">保存配置</n-button></n-space></template>
        </n-modal>

        <n-modal v-model:show="showDataSourceModal" preset="card" title="数据源配置" class="work-modal" :style="{ width: '760px', maxWidth: 'calc(100vw - 32px)' }">
          <div class="modal-stack">
            <n-alert type="info" :bordered="false">配置规则：EastMoney 负责 A 股/ETF 批量报价、主 K线、基本面、资金流和新闻；AKShare / AKTools 可连接本机 8080 服务，仅作个股资金流备用；巨潮资讯提供法定公告；腾讯财经和通达信仅作 K线备用；Yahoo Finance 用于美股/港股；Tushare 只在收盘后同步。</n-alert>
            <n-alert v-if="dataSourceError" type="error" :bordered="false">{{ dataSourceError }}</n-alert>
            <n-card v-for="source in dataSourceForm" :key="source.id" size="small" :title="source.name">
              <template #header-extra><n-button size="tiny" secondary :loading="dataSourceBusy" @click="testDataSource(source.id)">保存并测试</n-button></template>
              <div class="modal-stack compact-stack">
                <p class="muted">{{ source.description }}</p>
                <div class="tag-row"><n-tag v-for="market in source.markets" :key="market" size="small">{{ market }}</n-tag><n-tag v-for="capability in source.capabilities" :key="capability" size="small">{{ capability }}</n-tag></div>
                <label class="form-line"><span>启用来源</span><n-switch v-model:value="source.enabled" /></label>
                <label class="form-line"><span>Base URL</span><n-input v-model:value="source.baseUrl" /></label>
                <label v-if="source.requiresApiKey" class="form-line"><span>API Key / Token</span><n-input v-model:value="source.apiKey" type="password" show-password-on="click" placeholder="留空则保持已有 Token" /></label>
                <label v-if="source.requiresApiKey && source.apiKeyConfigured" class="switch-line"><span>清除已保存 Token</span><n-switch v-model:value="source.clearApiKey" /></label>
                <n-alert v-if="dataSourceTestMessages[source.id]" :type="dataSourceTestOK[source.id] ? 'success' : 'warning'" :bordered="false">{{ dataSourceTestMessages[source.id] }}</n-alert>
              </div>
            </n-card>
          </div>
          <template #footer><n-space justify="end"><n-button @click="showDataSourceModal = false">关闭</n-button><n-button type="primary" :loading="dataSourceBusy" @click="saveDataSourceConfigs">保存数据源配置</n-button></n-space></template>
        </n-modal>
        <n-modal v-model:show="showMCPModal" preset="card" title="金融 MCP 只读连接" class="work-modal" :style="{ width: '760px', maxWidth: 'calc(100vw - 32px)' }">
          <n-space vertical size="large">
            <n-alert type="info" :bordered="false">授权通过系统浏览器完成。访问令牌、刷新令牌和客户端密钥只保存在本机 macOS 钥匙串；应用不会调用任何写自选、写提醒或模拟交易工具。</n-alert>
            <n-alert v-if="mcpError" type="error">{{ mcpError }}</n-alert>
            <n-card v-for="provider in mcpProviders" :key="provider.id" :title="provider.name" size="small">
              <template #header-extra><n-tag :type="provider.connected ? 'success' : 'default'" size="small">{{ provider.connected ? "已连接" : provider.lastStatus }}</n-tag></template>
              <p class="muted">{{ provider.mcpUrl }}</p>
              <div class="split line-item"><span>授权范围</span><strong>{{ provider.scope }}（只读）</strong></div>
              <div class="split line-item"><span>能力</span><span>{{ provider.capabilities.join("、") }}</span></div>
              <n-alert v-if="provider.lastError" type="warning" :bordered="false">{{ provider.lastError }}</n-alert>
              <n-space justify="end">
                <n-button v-if="!provider.connected" type="primary" :loading="mcpBusy" @click="connectMCP(provider.id)">连接并授权</n-button>
                <n-button v-if="provider.connected" secondary :loading="mcpBusy" @click="testMCP(provider.id)">测试只读连接</n-button>
                <n-button v-if="provider.connected" type="error" secondary :loading="mcpBusy" @click="disconnectMCP(provider.id)">断开</n-button>
              </n-space>
              <p v-if="mcpTestMessages[provider.id]" class="muted">{{ mcpTestMessages[provider.id] }}</p>
            </n-card>
          </n-space>
          <template #footer><n-space justify="end"><n-button :loading="mcpBusy" @click="refreshMCPProviders">刷新授权状态</n-button><n-button @click="showMCPModal = false">关闭</n-button></n-space></template>
        </n-modal>

        <n-modal v-model:show="showTransferModal" preset="card" title="账户转仓" class="work-modal" :style="{ width: '680px', maxWidth: 'calc(100vw - 32px)' }">
          <div class="modal-stack">
            <n-alert v-if="transferError" type="error" :bordered="false">{{ transferError }}</n-alert>
            <label class="form-line"><span>股票</span><n-select v-model:value="transferForm.assetId" filterable :options="addWatchlistAssetOptions" placeholder="选择股票" @update:value="loadTransfers" /></label>
            <label class="form-line"><span>转出账户</span><n-input v-model:value="transferForm.fromAccount" placeholder="例如：主账户" /></label>
            <label class="form-line"><span>转入账户</span><n-input v-model:value="transferForm.toAccount" placeholder="例如：融资账户" /></label>
            <label class="form-line"><span>转仓日期</span><n-input v-model:value="transferForm.date" placeholder="YYYY-MM-DD" /></label>
            <label class="form-line"><span>转仓数量</span><n-input-number v-model:value="transferForm.quantity" :min="0.0001" :precision="4" /></label>
            <label class="form-line"><span>转仓手续费</span><n-input-number v-model:value="transferForm.fee" :min="0" :precision="4" /></label>
            <label class="form-line"><span>备注</span><n-input v-model:value="transferForm.note" placeholder="可选" /></label>
            <n-alert type="info" :bordered="false">转仓不计入卖出收益。系统会锁定转出账户当时的账面成本，并将其带入转入账户。</n-alert>
            <div v-if="transfers.length" class="table-wrap compact-table"><table><thead><tr><th>日期</th><th>转出</th><th>转入</th><th>数量</th><th>成本</th><th>操作</th></tr></thead><tbody><tr v-for="transfer in transfers" :key="transfer.id"><td>{{ transfer.date }}</td><td>{{ transfer.fromAccount }}</td><td>{{ transfer.toAccount }}</td><td>{{ transfer.quantity }}</td><td class="mono">{{ money(transfer.cost, 4) }}</td><td><n-button size="tiny" type="error" secondary :loading="actionBusy" @click="removeTransfer(transfer.id)">删除</n-button></td></tr></tbody></table></div>
          </div>
          <template #footer><n-space justify="end"><n-button @click="showTransferModal = false">关闭</n-button><n-button type="primary" :loading="actionBusy" @click="saveTransfer">确认转仓</n-button></n-space></template>
        </n-modal>

        <n-modal v-model:show="showAlertModal" preset="card" title="预警设置" class="work-modal" :style="{ width: '660px' }">
          <div class="modal-stack">
            <n-alert v-if="formError" type="error" :bordered="false">{{ formError }}</n-alert>
            <label class="form-line">
              <span>股票</span>
              <n-select v-model:value="alertForm.assetId" filterable :options="addWatchlistAssetOptions" placeholder="选择股票" @update:value="loadAlertRules" />
            </label>
            <label class="form-line">
              <span>预警类型</span>
              <n-select v-model:value="alertForm.ruleType" :options="alertRuleTypeOptions" />
            </label>
            <label class="form-line">
              <span>阈值</span>
              <n-input-number v-model:value="alertForm.threshold" :min="0.0001" :precision="4" />
            </label>
            <n-alert type="info" :bordered="false">价格类阈值填写价格；涨跌幅和成交量异动填写百分比绝对值。</n-alert>
            <div>
              <h3 class="modal-section-title">已启用规则</h3>
              <div v-if="selectedAssetAlertRules.length" class="rule-list">
                <div v-for="rule in selectedAssetAlertRules" :key="rule.id" class="split rule-list-item">
                  <span>{{ alertRuleLabel(rule) }}</span>
                  <n-button size="tiny" type="error" secondary :loading="actionBusy" @click="removeAlertRule(rule.id)">删除</n-button>
                </div>
              </div>
              <n-empty v-else size="small" description="暂无预警规则" />
            </div>
          </div>
          <template #footer>
            <n-space justify="end">
              <n-button @click="showAlertModal = false">关闭</n-button>
              <n-button type="primary" :loading="actionBusy" @click="saveAlertRule">添加规则</n-button>
            </n-space>
          </template>
        </n-modal>

        <n-modal v-model:show="showImportModal" preset="card" title="导入持仓 / 交易 / 公司行为 CSV" class="work-modal" :style="{ width: '980px', maxWidth: 'calc(100vw - 32px)' }">
          <div class="modal-stack import-modal-content">
            <n-alert type="info" :bordered="false">CSV 文件仅在本地解析。导入前会显示字段映射与校验结果；存在错误时整批不会写入数据库。</n-alert>
            <n-radio-group v-model:value="importKind" name="import-kind" @update:value="handleImportKindChange">
              <n-radio-button value="positions">持仓初始化</n-radio-button>
              <n-radio-button value="transactions">交易流水</n-radio-button>
              <n-radio-button value="corporate_actions">公司行为</n-radio-button>
              <n-radio-button value="broker_statement">券商账单对账</n-radio-button>
            </n-radio-group>
            <div class="import-file-row">
              <input ref="importFileInput" class="hidden-file-input" type="file" accept=".csv,text/csv" @change="readImportFile" />
              <n-button secondary @click="importFileInput?.click()">选择 CSV 文件</n-button>
              <span class="muted">{{ importFileName || "未选择文件" }}</span>
              <span v-if="importRows.length" class="muted">{{ importRows.length }} 行数据</span>
            </div>
            <n-alert v-if="importError" type="error" :bordered="false">{{ importError }}</n-alert>
            <template v-if="importHeaders.length">
              <div>
                <h3 class="modal-section-title">字段映射</h3>
                <div class="import-mapping-grid">
                  <label v-for="field in importFields" :key="field.key" class="form-line">
                    <span>{{ field.label }}<b v-if="field.required" class="required-mark">*</b></span>
                    <n-select v-model:value="importMapping[field.key]" clearable :options="importHeaderOptions" placeholder="选择 CSV 列" @update:value="resetImportPreview" />
                  </label>
                </div>
              </div>
              <div class="import-options">
                <label class="switch-line"><span>导入前备份 SQLite</span><n-switch v-model:value="importCreateBackup" /></label>
                <label class="switch-line"><span>导入前清理演示数据</span><n-switch v-model:value="importClearDemoData" /></label>
              </div>
              <n-alert v-if="importClearDemoData" type="warning" :bordered="false">将清理预置演示股票、持仓、交易和自选；你此前手动录入或导入的数据不会被清理。</n-alert>
              <div class="split import-preview-head">
                <h3 class="modal-section-title">导入预览</h3>
                <n-button size="small" secondary :loading="importBusy" @click="previewImport">重新校验</n-button>
              </div>
              <div v-if="importPreview" class="import-summary">
                <span>总行数 <strong>{{ importPreview.total }}</strong></span>
                <span>可导入 <strong class="positive-text">{{ importPreview.valid }}</strong></span>
                <span>异常 <strong :class="importPreview.invalid ? 'negative-text' : ''">{{ importPreview.invalid }}</strong></span>
                <span>校验时间 {{ importPreview.updatedAt }}</span>
              </div>
              <div v-if="reconciliationReport" class="import-summary">
                <span>匹配 <strong class="positive-text">{{ reconciliationReport.matched }}</strong></span>
                <span>本地缺失 <strong :class="reconciliationReport.missingLocal ? 'negative-text' : ''">{{ reconciliationReport.missingLocal }}</strong></span>
                <span>账单缺失 <strong :class="reconciliationReport.missingBroker ? 'negative-text' : ''">{{ reconciliationReport.missingBroker }}</strong></span>
                <span>字段差异 <strong :class="reconciliationReport.differences ? 'negative-text' : ''">{{ reconciliationReport.differences }}</strong></span>
              </div>
              <div v-if="reconciliationReport?.records.length" class="import-error-list">
                <div v-for="(record, index) in reconciliationReport.records.filter((item) => item.status !== 'matched').slice(0, 12)" :key="`${record.status}-${record.broker?.row || record.local?.id}-${index}`">
                  {{ record.status === 'missing_local' ? `第 ${record.broker?.row} 行：本地缺少该交易` : record.status === 'missing_broker' ? `本地交易 ${record.local?.id}：券商账单缺少记录` : `第 ${record.broker?.row} 行：${record.differences?.join('、') || '交易字段'} 不一致` }}
                </div>
              </div>
              <div v-if="importPreview?.sample.length" class="table-wrap compact-table">
                <table>
                  <thead><tr><th>行</th><th>代码</th><th>名称</th><th>市场</th><th>{{ importKind === 'positions' ? '数量 / 成本' : (importKind === 'transactions' || importKind === 'broker_statement') ? '方向 / 日期 / 价格 / 数量' : '类型 / 日期 / 分红或拆并股比例' }}</th></tr></thead>
                  <tbody>
                    <tr v-for="row in importPreview.sample" :key="row.row">
                      <td>{{ row.row }}</td><td class="mono">{{ row.asset.code }}</td><td>{{ row.asset.name }}</td><td>{{ row.asset.market }}</td>
                      <td v-if="row.position" class="mono">{{ row.position.quantity }} / {{ money(row.position.cost, 4) }}</td>
                      <td v-else-if="row.transaction" class="mono">{{ row.transaction.side === 'buy' ? '买入' : '卖出' }} / {{ row.transaction.date }} / {{ money(row.transaction.price, 4) }} / {{ row.transaction.quantity }}</td>
                      <td v-else-if="row.corporateAction" class="mono">{{ row.corporateAction.type === 'dividend' ? '现金分红' : '拆并股' }} / {{ row.corporateAction.date }} / {{ row.corporateAction.type === 'dividend' ? `${money(row.corporateAction.cashPerShare, 4)} / 股` : `${row.corporateAction.splitRatio} 倍` }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <n-empty v-else-if="importPreview" size="small" description="没有通过校验的可预览行" />
              <div v-if="importPreview?.errors.length" class="import-error-list">
                <div v-for="(issue, index) in importPreview.errors.slice(0, 12)" :key="`${issue.row}-${issue.field}-${index}`">第 {{ issue.row || '-' }} 行 · {{ importFieldLabel(issue.field) }}：{{ issue.message }}<span v-if="issue.value">（{{ issue.value }}）</span></div>
                <div v-if="importPreview.errors.length > 12">其余 {{ importPreview.errors.length - 12 }} 个错误请先修正 CSV 后重新导入。</div>
              </div>
            </template>
          </div>
          <template #footer>
            <n-space justify="end">
              <n-button @click="showImportModal = false">取消</n-button>
              <n-button secondary :disabled="!importRows.length" :loading="importBusy" @click="previewImport">{{ importKind === 'broker_statement' ? '生成差异报告' : '校验预览' }}</n-button>
              <n-button v-if="importKind !== 'broker_statement'" type="primary" :disabled="!importPreview?.ready" :loading="importBusy" @click="commitImport">确认导入</n-button>
            </n-space>
          </template>
        </n-modal>
      </n-layout>
    </n-message-provider>
  </n-config-provider>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import { api, getApiDiagnostics, getApiRuntimeMode, resetApiDiagnostics } from "./services/api";
import { changeClass, exportMarkdownReport, money, percent } from "./services/analysisEngine";
import type {
  AnalysisReport,
  AIProviderConfig,
  AccountTransfer,
  AlertRule,
  Asset,
  BacktestRun,
  CorporateAction,
  DataSourceConfig,
  DividendTaxRule,
  DailyResearchPublish,
  DimensionAnalysis,
  EvidenceStatus,
  HoldingRiskAlert,
  HotRecommendation,
  ImportKind,
  ImportPreview,
  ImportRequest,
  IndicatorBundle,
  KLine,
  Market,
  MarketSnapshot,
  MCPProvider,
  Period,
  Position,
  PortfolioSummary,
  Quote,
  ReconciliationReport,
  RealtimeRefreshConfig,
  RefreshStatus,
  ResearchItem,
  Signal,
  Task,
  TaskLog,
  Transaction,
  ViewStatus,
  WatchlistGroup,
  WatchlistItem
} from "./services/types";

type PageKey = "watchlist" | "market" | "kline" | "ai" | "strategy" | "research" | "tasks" | "settings" | "about";
type AIPageView = "overview" | "analysis";
type WatchlistRow = {
  item: WatchlistItem;
  asset: Asset;
  quote?: Quote;
  position?: Position;
  groupName: string;
  pnl: number;
  pnlPercent: number;
};

const themeOverrides = {
  common: {
    primaryColor: "#159a73",
    primaryColorHover: "#0f805f",
    primaryColorPressed: "#0a674f",
    borderRadius: "8px"
  }
};
const releaseBuild = import.meta.env.VITE_DISABLE_MOCK === "1";

const pages: Array<{ key: PageKey; label: string; subtitle: string; icon: string }> = [
  { key: "watchlist", label: "股票自选", subtitle: "管理股票、ETF、基金的关注、持仓、成本、预警与风险提示。", icon: "☆" },
  { key: "market", label: "市场行情", subtitle: "查看指数、板块、热点、榜单与基金 ETF。", icon: "▤" },
  { key: "kline", label: "K线分析", subtitle: "用趋势、买卖点和风险位三层结构解释行情。", icon: "▥" },
  { key: "ai", label: "AI决策", subtitle: "分析自选与持仓，并给出实时热股观察清单。", icon: "◇" },
  { key: "strategy", label: "策略实验室", subtitle: "验证买卖纪律、回测结果和交易明细。", icon: "⚙" },
  { key: "research", label: "研究中心", subtitle: "自持股摘要、行业研究、公告新闻和报告绑定。", icon: "◫" },
  { key: "tasks", label: "任务中心", subtitle: "每日分析、风险扫描和研究发布的简化任务面板。", icon: "◷" },
  { key: "settings", label: "设置", subtitle: "数据源、模型、代理、本地数据库和 feature_flags。", icon: "⚙" },
  { key: "about", label: "关于", subtitle: "版本、免责声明和数据源说明。", icon: "●" }
];

const activePage = ref<PageKey>("watchlist");
const aiPageView = ref<AIPageView>("overview");
const selectedAssetId = ref("");
const selectedGroup = ref("all");
const selectedMarket = ref<Market>("A股");
const selectedPeriod = ref<Period>("日线");
const selectedStrategy = ref("ma-cross");
const analysisAssetId = ref("");
const viewStatus = ref<ViewStatus>("normal");
const search = ref("");
const marketSearchKeyword = ref("");
const marketSearchGroup = ref("focus");
const marketSearchResults = ref<Asset[]>([]);
const marketSearchQuotes = ref<Record<string, Quote>>({});
const marketSearchBusy = ref(false);
const marketAddingAssetId = ref("");
const workspaceAssetSearchBusy = ref(false);
const workspaceSearchResults = ref<Asset[]>([]);
const sectorSearch = ref("");
const sectorDirection = ref<"all" | "inflow" | "outflow">("all");
const sectorSort = ref<"inflow" | "change" | "strength">("inflow");
const booting = ref(true);
const assistantOpen = ref(false);
const assistantInput = ref("");
const showAddWatchlistModal = ref(false);
const showRemoveWatchlistModal = ref(false);
const removeWatchlistTarget = ref<WatchlistRow | null>(null);
const removeWatchlistBusy = ref(false);
const showPositionModal = ref(false);
const showTransactionModal = ref(false);
const showTransferModal = ref(false);
const showCorporateActionModal = ref(false);
const showDividendTaxRuleModal = ref(false);
const showAIProviderModal = ref(false);
const showDataSourceModal = ref(false);
const showAlertModal = ref(false);
const showImportModal = ref(false);
const importFileInput = ref<HTMLInputElement | null>(null);
const importKind = ref<ImportKind>("positions");
const importFileName = ref("");
const importHeaders = ref<string[]>([]);
const importRows = ref<string[][]>([]);
const importMapping = reactive<Record<string, string | null>>({});
const importPreview = ref<ImportPreview>();
const reconciliationReport = ref<ReconciliationReport>();
const importBusy = ref(false);
const importError = ref("");
const importCreateBackup = ref(true);
const importClearDemoData = ref(false);
const watchlistModalMode = ref<"add" | "group">("add");
const addWatchlistAssetId = ref<string | null>(null);
const addWatchlistGroupId = ref("focus");
const assetSearchBusy = ref(false);
const actionBusy = ref(false);
const formError = ref("");
const editingTransactionId = ref<string | null>(null);
const editingCorporateActionId = ref<string | null>(null);
const corporateActionError = ref("");
const transferError = ref("");
const operationNotice = ref<{ type: "success" | "error" | "warning" | "info"; text: string } | null>(null);
const assistantMessages = ref([
  { role: "assistant", content: "我会先读取本地持仓、真实行情缓存、指标和报告结构，再给出观察结论；没有可用数据时会明确说明，不会生成虚构行情。" }
]);
const apiMode = ref(getApiRuntimeMode());
const apiDiagnostics = ref(getApiDiagnostics());

const positionForm = reactive<Position>({ assetId: "300750.SZ", quantity: 0, cost: 0, account: "默认账户", stopLoss: 0, takeProfit: 0 });
const transactionForm = reactive<Omit<Transaction, "id">>({ assetId: "300750.SZ", account: "默认账户", side: "buy", date: localDateString(), price: 0, quantity: 0, fee: 0 });
const transferForm = reactive<Omit<AccountTransfer, "id" | "cost">>({ assetId: "300750.SZ", fromAccount: "默认账户", toAccount: "", date: localDateString(), quantity: 0, fee: 0, note: "" });
const corporateActionForm = reactive<Omit<CorporateAction, "id">>({ assetId: "300750.SZ", type: "dividend", date: localDateString(), cashPerShare: 0, taxAmount: 0, taxMode: "auto", splitRatio: 1, note: "" });
const alertForm = reactive<Omit<AlertRule, "id">>({ assetId: "300750.SZ", ruleType: "price_below", threshold: 0, enabled: true });

const assets = ref<Asset[]>([]);
const quotesByAsset = ref<Record<string, Quote>>({});
const watchlistGroups = ref<WatchlistGroup[]>([]);
const watchlistItems = ref<WatchlistItem[]>([]);
const transactions = ref<Transaction[]>([]);
const transfers = ref<AccountTransfer[]>([]);
const corporateActions = ref<CorporateAction[]>([]);
const dividendTaxRules = ref<DividendTaxRule[]>([]);
const aiProviderConfig = ref<AIProviderConfig>();
const aiProviderForm = reactive<AIProviderConfig>({ provider: "openai_compatible", baseUrl: "https://api.openai.com/v1", model: "", enabled: false, apiKey: "", clearApiKey: false, apiKeyConfigured: false });
const aiProviderBusy = ref(false);
const aiProviderError = ref("");
const aiProviderTestMessage = ref("");
const aiProviderTestOK = ref(false);
const dataSourceConfigs = ref<DataSourceConfig[]>([]);
const dataSourceForm = ref<DataSourceConfig[]>([]);
const dataSourceBusy = ref(false);
const dataSourceError = ref("");
const dataSourceTestMessages = reactive<Record<string, string>>({});
const dataSourceTestOK = reactive<Record<string, boolean>>({});
const mcpProviders = ref<MCPProvider[]>([]);
const showMCPModal = ref(false);
const mcpBusy = ref(false);
const mcpError = ref("");
const mcpTestMessages = reactive<Record<string, string>>({});
const dividendTaxRuleForm = reactive<Omit<DividendTaxRule, "id">>({ name: "", market: "A股", rate: 0, effectiveFrom: "", effectiveTo: "", enabled: true });
const alertRules = ref<AlertRule[]>([]);
const portfolio = ref<PortfolioSummary>();
const marketSnapshotData = ref<MarketSnapshot>();
const marketSnapshotError = ref("");
const watchlistRefreshBusy = ref(false);
const marketRefreshBusy = ref(false);
const klines = ref<KLine[]>([]);
const klineRefreshing = ref(false);
const analysisBusy = ref(false);
const indicators = ref<IndicatorBundle>();
const signals = ref<Signal[]>([]);
const stockReport = ref<AnalysisReport>();
const backtest = ref<BacktestRun>();
const researchItems = ref<ResearchItem[]>([]);
const tasks = ref<Task[]>([]);
const realtimeConfig = ref<RealtimeRefreshConfig>();
const refreshStatus = ref<RefreshStatus>();
const taskLogs = ref<TaskLog[]>([]);
const riskAlerts = ref<HoldingRiskAlert[]>([]);
const hotRecommendations = ref<HotRecommendation[]>([]);
const dailyResearch = ref<DailyResearchPublish>();
const staticCatalog = reactive({
  rankings: [] as Array<{ name: string; rows: Array<{ code: string; name: string; value: string }> }>,
  funds: [] as Array<{ code: string; name: string; nav: number; changePercent: number; index: string; holding: string }>,
  hotEvents: [] as Array<{ title: string; type: string; impact: string; confidence: number; time: string }>,
  strategyTemplates: [] as Array<{ id: string; name: string; description: string }>
});

const statusOptions = [
  { label: "正常", value: "normal" },
  { label: "加载", value: "loading" },
  { label: "失败", value: "error" },
  { label: "过期", value: "stale" },
  { label: "空状态", value: "empty" }
];
const marketTabs: Market[] = ["A股", "港股", "美股", "ETF", "基金"];
const periodOptions = ["分时", "1分", "5分", "15分", "30分", "60分", "日线", "周线", "月线"].map((value) => ({ label: value, value }));
const sectorDirectionOptions = [
  { label: "全部资金方向", value: "all" },
  { label: "主力净流入", value: "inflow" },
  { label: "主力净流出", value: "outflow" }
];
const sectorSortOptions = [
  { label: "按净流入排序", value: "inflow" },
  { label: "按涨跌幅排序", value: "change" },
  { label: "按强度排序", value: "strength" }
];
const refreshScopeOptions = [
  { label: "只刷新持仓", value: "positions" },
  { label: "刷新自选股", value: "watchlist" },
  { label: "自选 + 持仓 + 市场", value: "all" }
];
const refreshSourceOptions = computed(() => [
  ...dataSourceConfigs.value.filter((source) => source.capabilities.includes("实时行情") || source.capabilities.includes("延迟行情")).map((source) => ({ label: source.name, value: source.name, disabled: !source.enabled })),
  { label: "本地缓存", value: "本地缓存" }
]);
const dividendTaxMarketOptions = ["全部", "A股", "港股", "美股", "ETF", "基金"].map((value) => ({ label: value, value }));
const aiProviderOptions = [
  { label: "OpenAI 兼容接口", value: "openai_compatible" },
  { label: "DeepSeek 兼容接口", value: "deepseek_compatible" },
  { label: "小米 MiMo", value: "mimo_compatible" },
  { label: "自定义 OpenAI 兼容接口", value: "custom_compatible" },
  { label: "本地 Ollama", value: "ollama" }
];
const aiProviderLabel = computed(() => aiProviderOptions.find((option) => option.value === aiProviderConfig.value?.provider)?.label || "未配置模型");
const alertRuleTypeOptions = [
  { label: "价格突破", value: "price_above" },
  { label: "价格跌破", value: "price_below" },
  { label: "单日涨跌幅", value: "change_percent" },
  { label: "成交量异动", value: "volume_change" }
];
const importFieldDefinitions = {
  positions: [
    { key: "code", label: "股票代码", required: true }, { key: "name", label: "名称", required: false }, { key: "market", label: "市场", required: false }, { key: "exchange", label: "交易所", required: false },
    { key: "quantity", label: "持仓数量", required: true }, { key: "cost", label: "持仓成本", required: true }, { key: "account", label: "账户", required: false }, { key: "stopLoss", label: "止损价", required: false }, { key: "takeProfit", label: "止盈价", required: false }
  ],
  transactions: [
    { key: "code", label: "股票代码", required: true }, { key: "name", label: "名称", required: false }, { key: "market", label: "市场", required: false }, { key: "exchange", label: "交易所", required: false },
    { key: "side", label: "买卖方向", required: true }, { key: "date", label: "成交日期", required: true }, { key: "price", label: "成交价格", required: true }, { key: "quantity", label: "成交数量", required: true }, { key: "fee", label: "手续费", required: false }, { key: "account", label: "账户", required: false }
  ],
  corporate_actions: [
    { key: "code", label: "股票代码", required: true }, { key: "name", label: "名称", required: false }, { key: "market", label: "市场", required: false }, { key: "exchange", label: "交易所", required: false },
    { key: "type", label: "行为类型", required: true }, { key: "date", label: "生效日期", required: true }, { key: "cashPerShare", label: "每股现金分红", required: false }, { key: "taxAmount", label: "税费总额", required: false }, { key: "splitRatio", label: "拆并股比例", required: false }, { key: "note", label: "备注", required: false }
  ],
  broker_statement: [
    { key: "code", label: "股票代码", required: true }, { key: "name", label: "名称", required: false }, { key: "market", label: "市场", required: false }, { key: "exchange", label: "交易所", required: false },
    { key: "side", label: "买卖方向", required: true }, { key: "date", label: "成交日期", required: true }, { key: "price", label: "成交价格", required: true }, { key: "quantity", label: "成交数量", required: true }, { key: "fee", label: "手续费", required: false }, { key: "account", label: "账户", required: false }
  ]
} satisfies Record<ImportKind, Array<{ key: string; label: string; required: boolean }>>;

const currentPage = computed(() => pages.find((page) => page.key === activePage.value));
const pageTitle = computed(() => activePage.value === "ai" && aiPageView.value === "analysis" ? "AI股票分析" : currentPage.value?.label || "");
const pageSubtitle = computed(() => {
  if (activePage.value === "ai" && aiPageView.value === "analysis") {
    return `${analysisAsset.value?.name || "当前股票"}的四维证据、综合评分与投资观察判断。`;
  }
  return currentPage.value?.subtitle || "";
});
const effectiveStatus = computed<ViewStatus>(() => (booting.value || viewStatus.value === "loading" ? "loading" : viewStatus.value));
const canShowContent = computed(() => effectiveStatus.value === "normal" || effectiveStatus.value === "stale");
const assetOptions = computed(() => assets.value.map((asset) => ({ label: `${asset.name} / ${asset.code} / ${asset.market}`, value: asset.id })));
const workspaceAssetOptions = computed(() => {
  const byID = new Map(assets.value.map((asset) => [asset.id, asset]));
  workspaceSearchResults.value.forEach((asset) => byID.set(asset.id, asset));
  return [...byID.values()].map((asset) => ({ label: `${asset.name} / ${asset.code} / ${asset.market}`, value: asset.id }));
});
const groupOptions = computed(() => watchlistGroups.value.map((group) => ({ label: group.name, value: group.id })));
const addWatchlistGroupOptions = computed(() => watchlistGroups.value.filter((group) => group.id !== "all").map((group) => ({ label: group.name, value: group.id })));
const addWatchlistAssetOptions = computed(() => assets.value.map((asset) => ({ label: `${asset.name} / ${asset.code} / ${asset.market}`, value: asset.id })));
const analysisAssetOptions = computed(() => {
  const positionsByAsset = new Map((portfolio.value?.rows || [])
    .filter((row) => row.position.quantity > 0)
    .map((row) => [row.asset.id, row]));
  const watchlistAssetIds = new Set(watchlistItems.value.map((item) => item.assetId));
  const assetIds = [...new Set([
    ...watchlistAssetIds,
    ...positionsByAsset.keys(),
    selectedAssetId.value
  ])];
  return assetIds.filter(Boolean).map((assetId) => {
    const positionRow = positionsByAsset.get(assetId);
    const asset = assets.value.find((item) => item.id === assetId) || positionRow?.asset || placeholderAsset(assetId);
    const scope = positionRow
      ? `持仓 ${positionRow.position.quantity}`
      : watchlistAssetIds.has(assetId)
        ? "自选"
        : "当前查看";
    return {
      label: `${asset.name} / ${asset.code} / ${scope}`,
      value: assetId
    };
  });
});
const importFields = computed(() => importFieldDefinitions[importKind.value]);
const importHeaderOptions = computed(() => importHeaders.value.map((header) => ({ label: header, value: header })));
const strategyOptions = computed(() => staticCatalog.strategyTemplates.map((strategy) => ({ label: strategy.name, value: strategy.id })));
const selectedAsset = computed(() => assets.value.find((asset) => asset.id === selectedAssetId.value));
const analysisAsset = computed(() => {
  const assetId = analysisAssetId.value;
  return assets.value.find((asset) => asset.id === assetId)
    || portfolio.value?.rows.find((row) => row.asset.id === assetId)?.asset
    || (assetId ? placeholderAsset(assetId) : undefined);
});
const analysisQuote = computed(() => quotesByAsset.value[analysisAssetId.value]
  || portfolio.value?.rows.find((row) => row.asset.id === analysisAssetId.value)?.quote);
const analysisPositionRow = computed(() => portfolio.value?.rows.find((row) => row.asset.id === analysisAssetId.value));
const currentAnalysisReport = computed(() => stockReport.value?.assetId === analysisAssetId.value ? stockReport.value : undefined);
const existingWatchlistAssetIds = computed(() => new Set(watchlistItems.value.map((item) => item.assetId)));
const filteredSectors = computed(() => {
  const keyword = sectorSearch.value.trim().toLowerCase();
  return [...(marketSnapshotData.value?.sectors || [])]
    .filter((sector) => {
      if (sectorDirection.value === "inflow" && sector.inflow <= 0) return false;
      if (sectorDirection.value === "outflow" && sector.inflow >= 0) return false;
      if (!keyword) return true;
      return `${sector.name} ${sector.code || ""} ${sector.leaderName || ""} ${sector.leaderCode || ""}`.toLowerCase().includes(keyword);
    })
    .sort((left, right) => {
      if (sectorSort.value === "change") return right.changePercent - left.changePercent;
      if (sectorSort.value === "strength") return right.strength - left.strength;
      return right.inflow - left.inflow;
    });
});
const watchlistModalTitle = computed(() => watchlistModalMode.value === "group" ? "调整自选分组" : "添加自选");
const transactionModalTitle = computed(() => editingTransactionId.value ? "编辑交易" : "录入交易");
const corporateActionModalTitle = computed(() => editingCorporateActionId.value ? "编辑公司行为" : "录入公司行为");
const totalCashReturn = computed(() => (portfolio.value?.totalRealizedPnl || 0) + (portfolio.value?.totalDividendIncome || 0));
const selectedAssetAlertRules = computed(() => alertRules.value.filter((rule) => rule.assetId === alertForm.assetId && rule.enabled));
const backendFailureSummary = computed(() => {
  const methods = apiDiagnostics.value.failures.map((item) => item.method).join("、");
  return methods ? `${methods} 暂时不可用。其他成功接口仍来自 Local API；失败接口仅显示真实缓存或错误信息。` : "部分接口暂时不可用，请检查本地服务和数据源。";
});
const selectedDataMeta = computed(() => {
  if (activePage.value === "market" && marketSnapshotData.value) {
    const snapshot = marketSnapshotData.value;
    return {
      source: snapshot.source || "unknown",
      fetchedAt: snapshot.fetchedAt || "-",
      tradingDay: snapshot.tradingDay || "-",
      cached: Boolean(snapshot.cached),
      isFallback: /mock|fallback|stale/i.test(snapshot.source || "")
    };
  }
  const quote = quotesByAsset.value[selectedAssetId.value];
  const kline = klines.value[klines.value.length - 1];
  const data = activePage.value === "kline" && kline ? kline : quote;
  if (!data) return null;
  const source = data.source || "unknown";
  return {
    source,
    fetchedAt: data.fetchedAt || "-",
    tradingDay: data.tradingDay || "-",
    cached: Boolean(data.cached),
    isFallback: /mock|fallback/i.test(source)
  };
});
const topConcentration = computed(() => {
  const top = portfolio.value?.concentration?.slice().sort((a, b) => b.weight - a.weight)[0];
  return top ? `${top.industry} ${money(top.weight, 1)}%` : "-";
});
const apiModeLabel = computed(() => {
  if (apiMode.value === "wails") return "Wails API";
  if (apiMode.value === "local") return "Local API";
  return "Mock fallback";
});
const apiModeTagType = computed(() => {
  if (apiMode.value === "mock") return "warning";
  return "success";
});
const refreshScopeText = computed(() => {
  const value = realtimeConfig.value?.scope;
  return refreshScopeOptions.find((option) => option.value === value)?.label || "-";
});

const watchlistRows = computed<WatchlistRow[]>(() => {
  const keyword = search.value.trim().toLowerCase();
  return watchlistItems.value
    .filter((item) => selectedGroup.value === "all" || item.groupId === selectedGroup.value)
    .map((item) => {
      const asset = assets.value.find((candidate) => candidate.id === item.assetId) || placeholderAsset(item.assetId);
      const quote = quotesByAsset.value[item.assetId];
      const position = portfolio.value?.rows?.find((row) => row.asset.id === item.assetId)?.position;
      const groupName = watchlistGroups.value.find((group) => group.id === item.groupId)?.name || "未分组";
      const pnl = position && quote ? (quote.price - position.cost) * position.quantity : 0;
      const pnlPercent = position && quote ? ((quote.price - position.cost) / position.cost) * 100 : 0;
      return { item, asset, quote, position, groupName, pnl, pnlPercent };
    })
    .filter((row) => {
      if (!keyword) return true;
      return `${row.asset.name} ${row.asset.code} ${row.asset.pinyin}`.toLowerCase().includes(keyword);
    });
});

const backtestMetrics = computed(() => {
  if (!backtest.value) return [];
  return [
    { label: "总收益", value: `${money(backtest.value.metrics.totalReturn)}%` },
    { label: "最大回撤", value: `${money(backtest.value.metrics.maxDrawdown)}%` },
    { label: "胜率", value: `${money(backtest.value.metrics.winRate)}%` },
    { label: "盈亏比", value: money(backtest.value.metrics.profitFactor) }
  ];
});

const klineChart = computed(() => buildKlineChart(klines.value, indicators.value));
const latestKline = computed(() => klines.value[klines.value.length - 1]);
const equityChart = computed(() => buildEquityChart(backtest.value?.equityCurve || []));

let klineRefreshTimer: number | undefined;
onMounted(() => {
  void loadAll();
  window.addEventListener("mcp-oauth-complete", handleMCPOAuthComplete);
  klineRefreshTimer = window.setInterval(() => {
    if (activePage.value === "kline") void refreshKlineLiveData();
  }, 15_000);
});
onUnmounted(() => {
  window.clearInterval(klineRefreshTimer);
  window.removeEventListener("mcp-oauth-complete", handleMCPOAuthComplete);
});
watch(selectedMarket, loadMarket);
watch([selectedAssetId, selectedPeriod, selectedStrategy], refreshAssetPanel);
watch(analysisAssetOptions, (options) => {
  if (!options.some((option) => option.value === analysisAssetId.value)) {
    analysisAssetId.value = options[0]?.value || "";
  }
});

async function loadAll() {
  booting.value = true;
  try {
    const [assetList, watchlists, portfolioData] = await Promise.all([
      api.SearchAssets(""),
      api.GetWatchlists(),
      api.GetPortfolio()
    ]);
    const optionalFailures: string[] = [];
    const optional = async <T,>(label: string, request: () => Promise<T>, fallback: T): Promise<T> => {
      try {
        return await request();
      } catch (error) {
        optionalFailures.push(`${label}：${error instanceof Error ? error.message : String(error)}`);
        return fallback;
      }
    };
    const [taskList, refreshConfig, refreshState, logs, alerts, rules, hotList, daily, sourceConfigs, catalog, taxRules, providerConfig, financialMCP] = await Promise.all([
      optional("任务列表", () => api.GetTasks(), []),
      optional("刷新配置", () => api.GetRealtimeRefreshConfig(), realtimeConfig.value),
      optional("刷新状态", () => api.GetRefreshStatus(), refreshStatus.value),
      optional("任务日志", () => api.GetTaskLogs(), { rows: [], total: 0 }),
      optional("持仓风险", () => api.GetHoldingRiskAlerts(), []),
      optional("预警规则", () => api.GetAlertRules(""), []),
      optional("热股观察", () => api.GetHotRecommendations(), []),
      optional("每日研究", () => api.GetDailyResearchPublish("A股"), undefined),
      optional("数据源配置", () => api.GetDataSourceConfigs(), []),
      optional("静态目录", () => releaseBuild ? Promise.resolve({ rankings: [], funds: [], hotEvents: [], strategyTemplates: [] }) : api.GetStaticCatalog(), { rankings: [], funds: [], hotEvents: [], strategyTemplates: [] }),
      optional("分红税率", () => api.GetDividendTaxRules(), []),
      optional("AI 模型配置", () => api.GetAIProviderConfig(), aiProviderConfig.value),
      optional("金融 MCP", () => api.GetMCPProviders(), [])
    ]);
    watchlistGroups.value = watchlists.groups;
    watchlistItems.value = watchlists.items;
    portfolio.value = portfolioData;
    const resolvedAssets = await resolveTrackedAssets(assetList, watchlists.items, portfolioData);
    assets.value = resolvedAssets;
    if (!selectedAssetId.value || !resolvedAssets.some((asset) => asset.id === selectedAssetId.value)) {
      selectedAssetId.value = portfolioData.rows.find((row) => row.position.quantity > 0)?.asset.id || watchlists.items[0]?.assetId || resolvedAssets[0]?.id || "";
    }
    const analysisAssetIds = new Set([
      ...watchlists.items.map((item) => item.assetId),
      ...portfolioData.rows.filter((row) => row.position.quantity > 0).map((row) => row.asset.id)
    ]);
    if (!analysisAssetId.value || !analysisAssetIds.has(analysisAssetId.value)) {
      analysisAssetId.value = portfolioData.rows.find((row) => row.position.quantity > 0)?.asset.id || watchlists.items[0]?.assetId || "";
    }
    tasks.value = taskList;
    realtimeConfig.value = refreshConfig;
    refreshStatus.value = refreshState;
    taskLogs.value = logs.rows;
    riskAlerts.value = alerts;
    alertRules.value = rules;
    hotRecommendations.value = hotList;
    dailyResearch.value = daily;
    dataSourceConfigs.value = sourceConfigs;
    dividendTaxRules.value = taxRules;
    aiProviderConfig.value = providerConfig;
    mcpProviders.value = financialMCP;
    Object.assign(staticCatalog, catalog);
    const trackedAssetIds = [...new Set([
      ...watchlists.items.map((item) => item.assetId),
      ...portfolioData.rows.map((row) => row.asset.id)
    ])];
    const quoteBatch = await optional("自选与持仓行情", () => api.GetQuotes(trackedAssetIds), { quotes: {}, errors: {}, source: "unavailable", fetchedAt: new Date().toISOString() });
    quotesByAsset.value = quoteBatch.quotes;
    if (Object.keys(quoteBatch.errors || {}).length) setNotice("warning", "部分标的未返回实时行情，已保留真实缓存或显示数据源错误。");
    await loadMarket();
    if (selectedAssetId.value) {
      try {
        await refreshAssetPanel();
      } catch (error) {
        optionalFailures.push(`标的分析：${error instanceof Error ? error.message : String(error)}`);
      }
    }
    // A clean installation can legitimately have no securities yet. Keep the
    // workspace usable so search, settings and import remain reachable.
    viewStatus.value = "normal";
    if (optionalFailures.length) {
      setNotice("warning", `部分功能暂不可用，核心自选与持仓已正常载入：${optionalFailures.slice(0, 2).join("；")}`);
    }
  } catch (error) {
    setNotice("error", `初始化失败：${error instanceof Error ? error.message : String(error)}`);
    viewStatus.value = "error";
  } finally {
    syncApiMode();
    booting.value = false;
  }
}

async function loadMarket() {
  marketSnapshotError.value = "";
  try {
    marketSnapshotData.value = await api.GetMarketSnapshot(selectedMarket.value);
  } catch (error) {
    marketSnapshotData.value = undefined;
    marketSnapshotError.value = error instanceof Error ? error.message : String(error);
  }
}

async function refreshWatchlistQuotes() {
  if (watchlistRefreshBusy.value) return;
  const assetIds = [...new Set(watchlistItems.value.map((item) => item.assetId).filter(Boolean))];
  if (!assetIds.length) {
    setNotice("info", "当前没有自选证券，请先添加自选后再更新行情。");
    return;
  }
  watchlistRefreshBusy.value = true;
  try {
    const batch = await api.GetQuotes(assetIds);
    quotesByAsset.value = { ...quotesByAsset.value, ...batch.quotes };
    const [portfolioResult, alertsResult] = await Promise.allSettled([
      api.GetPortfolio(),
      api.GetHoldingRiskAlerts()
    ]);
    if (portfolioResult.status === "fulfilled") portfolio.value = portfolioResult.value;
    if (alertsResult.status === "fulfilled") riskAlerts.value = alertsResult.value;
    const failures = Object.keys(batch.errors || {}).length;
    const successCount = Object.keys(batch.quotes || {}).length;
    const source = batch.source || "unknown";
    const fetchedAt = batch.fetchedAt || new Date().toISOString();
    if (failures) {
      setNotice("warning", `行情更新完成：成功 ${successCount} 只，失败 ${failures} 只；来源 ${source}，时间 ${fetchedAt}。失败标的继续显示最近一次真实缓存或错误。`);
    } else {
      setNotice("success", `已更新 ${successCount} 只自选证券；来源 ${source}，时间 ${fetchedAt}。`);
    }
    syncApiMode();
  } catch (error) {
    setNotice("error", `自选行情更新失败：${error instanceof Error ? error.message : String(error)}`);
  } finally {
    watchlistRefreshBusy.value = false;
  }
}

async function refreshMarketQuotes() {
  if (marketRefreshBusy.value) return;
  marketRefreshBusy.value = true;
  marketSnapshotError.value = "";
  try {
    const snapshotPromise = api.RefreshMarketSnapshot(selectedMarket.value);
    const searchAssetIds = marketSearchResults.value.map((asset) => asset.id);
    const quotePromise = searchAssetIds.length ? api.GetQuotes(searchAssetIds) : Promise.resolve(null);
    const [snapshot, quoteBatch] = await Promise.all([snapshotPromise, quotePromise]);
    marketSnapshotData.value = snapshot;
    if (quoteBatch) marketSearchQuotes.value = { ...marketSearchQuotes.value, ...quoteBatch.quotes };
    const quoteFailures = quoteBatch ? Object.keys(quoteBatch.errors || {}).length : 0;
    const suffix = quoteFailures ? `；搜索结果中 ${quoteFailures} 只证券更新失败` : "";
    setNotice(snapshot.cached ? "warning" : "success", `${selectedMarket.value}行情已更新；来源 ${snapshot.source || "unknown"}，时间 ${snapshot.fetchedAt || "-"}${suffix}。`);
    syncApiMode();
  } catch (error) {
    marketSnapshotError.value = error instanceof Error ? error.message : String(error);
    setNotice("error", `市场行情更新失败：${marketSnapshotError.value}`);
  } finally {
    marketRefreshBusy.value = false;
  }
}

async function refreshAssetPanel() {
  const assetId = selectedAssetId.value;
  if (!assetId) return;
  let rows: KLine[];
  try {
    rows = await api.GetKLines(assetId, selectedPeriod.value);
  } catch (error) {
    klines.value = [];
    setNotice("error", `K线/净值曲线获取失败：${error instanceof Error ? error.message : String(error)}`);
    syncApiMode();
    return;
  }
  klines.value = rows;
  const [quoteResult, bundleResult, signalResult, reportResult, backtestResult, researchResult] = await Promise.allSettled([
    api.GetQuote(assetId),
    api.GetIndicators(assetId, selectedPeriod.value),
    api.GetSignals(assetId, selectedPeriod.value),
    api.AnalyzeStock(assetId),
    api.RunBacktest({ assetId, strategy: selectedStrategy.value }),
    api.GetResearchItems(assetId)
  ]);
  const failures: string[] = [];
  if (quoteResult.status === "fulfilled") quotesByAsset.value = { ...quotesByAsset.value, [assetId]: quoteResult.value };
  else failures.push("行情");
  if (bundleResult.status === "fulfilled") indicators.value = bundleResult.value;
  else {
    indicators.value = undefined;
    failures.push("指标");
  }
  if (signalResult.status === "fulfilled") signals.value = signalResult.value;
  else {
    signals.value = [];
    failures.push("信号");
  }
  if (reportResult.status === "fulfilled") stockReport.value = reportResult.value;
  else {
    stockReport.value = undefined;
    failures.push("分析报告");
  }
  if (backtestResult.status === "fulfilled") backtest.value = backtestResult.value;
  else {
    backtest.value = undefined;
    failures.push("回测");
  }
  researchItems.value = researchResult.status === "fulfilled" && Array.isArray(researchResult.value) ? researchResult.value : [];
  if (researchResult.status === "rejected") failures.push("研究资料");
  if (failures.length) setNotice("warning", `${failures.join("、")}暂不可用，已保留可用的真实 K线/净值数据。`);
  syncApiMode();
}

async function refreshKlineLiveData() {
  const assetId = selectedAssetId.value;
  if (!assetId || klineRefreshing.value) return;
  klineRefreshing.value = true;
  try {
    const [rows, quote, bundle] = await Promise.all([
      api.GetKLines(assetId, selectedPeriod.value),
      api.GetQuote(assetId),
      api.GetIndicators(assetId, selectedPeriod.value)
    ]);
    klines.value = rows;
    indicators.value = bundle;
    quotesByAsset.value = { ...quotesByAsset.value, [assetId]: quote };
    syncApiMode();
  } catch (error) {
    setNotice("warning", `K线刷新失败：${error instanceof Error ? error.message : String(error)}`);
  } finally {
    klineRefreshing.value = false;
  }
}

async function runRealtimeAnalysis(): Promise<boolean> {
  const assetId = analysisAssetId.value;
  if (!assetId || analysisBusy.value) return false;
  analysisBusy.value = true;
  selectedAssetId.value = assetId;
  try {
    // An explicit realtime analysis refreshes the low-cost evidence cache first.
    await api.GetStockEvidence(assetId, true);
    const report = await api.AnalyzeStock(assetId);
    const [quote, rows, bundle, signalRows, portfolioData, hotList] = await Promise.all([
      api.GetQuote(assetId),
      api.GetKLines(assetId, "日线"),
      api.GetIndicators(assetId, "日线"),
      api.GetSignals(assetId, "日线"),
      api.GetPortfolio(),
      api.GetHotRecommendations()
    ]);
    stockReport.value = report;
    quotesByAsset.value = { ...quotesByAsset.value, [assetId]: quote };
    klines.value = rows;
    indicators.value = bundle;
    signals.value = signalRows;
    portfolio.value = portfolioData;
    hotRecommendations.value = hotList;
    syncApiMode();
    setNotice("success", `${selectedAsset.value?.name || assetId} 已按最新行情和日线完成分析。`);
    return true;
  } catch (error) {
    setNotice("error", `实时分析失败：${error instanceof Error ? error.message : String(error)}`);
    return false;
  } finally {
    analysisBusy.value = false;
  }
}

async function openAIStockAnalysis() {
  const completed = await runRealtimeAnalysis();
  if (completed) aiPageView.value = "analysis";
}

function returnToAIOverview() {
  aiPageView.value = "overview";
}

function syncApiMode() {
  apiMode.value = getApiRuntimeMode();
  apiDiagnostics.value = getApiDiagnostics();
}

function selectPage(page: PageKey, assetId?: string) {
  if (assetId) selectedAssetId.value = assetId;
  if (page === "ai") {
    aiPageView.value = "overview";
    const requestedAssetId = assetId || selectedAssetId.value;
    if (analysisAssetOptions.value.some((option) => option.value === requestedAssetId)) {
      analysisAssetId.value = requestedAssetId;
    }
  }
  activePage.value = page;
}

function syncAnalysisAssetSelection(assetId: string) {
  if (assetId) {
    selectedAssetId.value = assetId;
    aiPageView.value = "overview";
  }
}

function syncGlobalAssetSelection(assetId: string) {
  if (activePage.value === "ai" && analysisAssetOptions.value.some((option) => option.value === assetId)) {
    analysisAssetId.value = assetId;
    aiPageView.value = "overview";
  }
}

function setNotice(type: "success" | "error" | "warning" | "info", text: string) {
  operationNotice.value = { type, text };
  window.setTimeout(() => {
    if (operationNotice.value?.text === text) operationNotice.value = null;
  }, 3600);
}

async function reloadWatchlists() {
  const watchlists = await api.GetWatchlists();
  watchlistGroups.value = watchlists.groups;
  watchlistItems.value = watchlists.items;
  assets.value = await resolveTrackedAssets(assets.value, watchlists.items, portfolio.value);
  syncApiMode();
}

async function resolveTrackedAssets(baseAssets: Asset[], items: WatchlistItem[], portfolioData?: PortfolioSummary) {
  const byID = new Map(baseAssets.map((asset) => [asset.id, asset]));
  portfolioData?.rows.forEach((row) => byID.set(row.asset.id, row.asset));
  const missingIds = [...new Set(items.map((item) => item.assetId).filter((assetId) => !byID.has(assetId)))];
  const results = await Promise.all(missingIds.map(async (assetId) => {
    try {
      const matches = await api.SearchAssets(assetId);
      return matches.find((asset) => asset.id === assetId);
    } catch {
      return undefined;
    }
  }));
  results.forEach((asset) => {
    if (asset) byID.set(asset.id, asset);
  });
  missingIds.forEach((assetId) => {
    if (!byID.has(assetId)) byID.set(assetId, placeholderAsset(assetId));
  });
  return [...byID.values()];
}

function placeholderAsset(assetId: string): Asset {
  const [code, suffix = ""] = assetId.split(".");
  const exchange = suffix.toUpperCase();
  const market: Market = exchange === "HK" ? "港股" : exchange === "US" ? "美股" : exchange === "FUND" ? "基金" : /^(1[56]|5[16]|58)/.test(code) ? "ETF" : "A股";
  return { id: assetId, code, name: assetId, market, exchange, industry: "待补全", pinyin: "" };
}

async function searchMarketAssets() {
  const keyword = marketSearchKeyword.value.trim();
  if (!keyword) {
    setNotice("warning", "请输入证券或基金名称/代码后再搜索。");
    return;
  }
  marketSearchBusy.value = true;
  try {
    const found = await api.SearchAssets(keyword, selectedMarket.value);
    marketSearchResults.value = found;
    const byID = new Map(assets.value.map((asset) => [asset.id, asset]));
    found.forEach((asset) => byID.set(asset.id, asset));
    assets.value = [...byID.values()];
    const quoteBatch = await api.GetQuotes(found.map((asset) => asset.id));
    marketSearchQuotes.value = quoteBatch.quotes;
    if (Object.keys(quoteBatch.errors || {}).length) setNotice("warning", "部分搜索结果暂无实时行情；请稍后刷新或检查数据源状态。");
    if (!found.length) setNotice("warning", `未在${selectedMarket.value}市场检索到“${keyword}”。`);
  } catch (error) {
    setNotice("error", `市场搜索失败：${error instanceof Error ? error.message : String(error)}`);
  } finally {
    marketSearchBusy.value = false;
    syncApiMode();
  }
}

async function addMarketAssetToWatchlist(asset: Asset) {
  marketAddingAssetId.value = asset.id;
  try {
    await api.SaveWatchlistItem(asset.id, marketSearchGroup.value || "focus");
    await reloadWatchlists();
    if (!quotesByAsset.value[asset.id] && marketSearchQuotes.value[asset.id]) {
      quotesByAsset.value = { ...quotesByAsset.value, [asset.id]: marketSearchQuotes.value[asset.id] };
    }
    selectedAssetId.value = asset.id;
    setNotice("success", `${asset.name} 已加入“${watchlistGroups.value.find((group) => group.id === marketSearchGroup.value)?.name || "关注"}”。`);
  } catch (error) {
    setNotice("error", `加入自选失败：${error instanceof Error ? error.message : String(error)}`);
  } finally {
    marketAddingAssetId.value = "";
  }
}

function openAddWatchlist() {
  watchlistModalMode.value = "add";
  addWatchlistAssetId.value = selectedAssetId.value || assets.value[0]?.id || null;
  addWatchlistGroupId.value = selectedGroup.value !== "all" ? selectedGroup.value : "focus";
  showAddWatchlistModal.value = true;
}

let assetSearchTimer: number | undefined;
let assetSearchRequest = 0;
let workspaceAssetSearchTimer: number | undefined;
let workspaceAssetSearchRequest = 0;

function mergeAssets(found: Asset[]) {
  const byID = new Map(assets.value.map((asset) => [asset.id, asset]));
  found.forEach((asset) => byID.set(asset.id, asset));
  assets.value = [...byID.values()];
}

function searchWorkspaceAssets(keyword: string) {
  window.clearTimeout(workspaceAssetSearchTimer);
  const value = keyword.trim();
  if (!value) return;
  workspaceAssetSearchTimer = window.setTimeout(async () => {
    const request = ++workspaceAssetSearchRequest;
    workspaceAssetSearchBusy.value = true;
    try {
      const found = await api.SearchAssets(value);
      if (request !== workspaceAssetSearchRequest) return;
      workspaceSearchResults.value = found;
      mergeAssets(found);
      if (!found.length) setNotice("warning", `未检索到“${value}”，请先在设置中运行证券主数据同步，或尝试完整代码。`);
    } catch (error) {
      if (request === workspaceAssetSearchRequest) setNotice("warning", `证券搜索失败：${error instanceof Error ? error.message : String(error)}`);
    } finally {
      if (request === workspaceAssetSearchRequest) workspaceAssetSearchBusy.value = false;
      syncApiMode();
    }
  }, 250);
}

function searchAssetsForSelection(keyword: string) {
  window.clearTimeout(assetSearchTimer);
  const value = keyword.trim();
  if (!value) return;
  assetSearchTimer = window.setTimeout(async () => {
    const request = ++assetSearchRequest;
    assetSearchBusy.value = true;
    try {
      const found = await api.SearchAssets(value);
      if (request !== assetSearchRequest) return;
      mergeAssets(found);
      if (!found.length) setNotice("warning", `未检索到“${value}”对应的证券，可尝试代码或完整名称。`);
    } catch (error) {
      if (request === assetSearchRequest) setNotice("warning", `市场检索暂不可用：${error instanceof Error ? error.message : String(error)}`);
    } finally {
      if (request === assetSearchRequest) assetSearchBusy.value = false;
      syncApiMode();
    }
  }, 250);
}

async function openAssetFromEvent(assetId: string) {
  let asset = assets.value.find((item) => item.id === assetId);
  if (!asset) {
    const found = await api.SearchAssets(assetId.split(".")[0]);
    mergeAssets(found);
    asset = assets.value.find((item) => item.id === assetId) || found[0];
  }
  if (!asset) {
    setNotice("warning", "该异动证券尚未进入本地证券主数据，请先同步后再查看。");
    return;
  }
  selectPage("kline", asset.id);
}

function openResearchCandidate(asset: Asset) {
  mergeAssets([asset]);
  selectPage("kline", asset.id);
}

function openGroupModal(assetId: string, groupId: string) {
  watchlistModalMode.value = "group";
  addWatchlistAssetId.value = assetId;
  addWatchlistGroupId.value = groupId || "focus";
  showAddWatchlistModal.value = true;
}

async function saveWatchlist() {
  if (!addWatchlistAssetId.value) return;
  const assetId = addWatchlistAssetId.value;
  const asset = assets.value.find((item) => item.id === assetId);
  actionBusy.value = true;
  try {
    await api.SaveWatchlistItem(assetId, addWatchlistGroupId.value || "focus");
    await reloadWatchlists();
    if (!quotesByAsset.value[assetId]) {
      quotesByAsset.value = { ...quotesByAsset.value, [assetId]: await api.GetQuote(assetId) };
    }
    selectedAssetId.value = assetId;
    showAddWatchlistModal.value = false;
    setNotice("success", watchlistModalMode.value === "group" ? `${asset?.name || assetId} 的分组已更新。` : `${asset?.name || assetId} 已加入自选。`);
  } catch (error) {
    setNotice("error", `添加自选失败：${error instanceof Error ? error.message : String(error)}`);
  } finally {
    actionBusy.value = false;
  }
}

function requestRemoveWatchlist(row: WatchlistRow) {
  removeWatchlistTarget.value = row;
  showRemoveWatchlistModal.value = true;
}

async function confirmRemoveWatchlist() {
  const target = removeWatchlistTarget.value;
  if (!target || removeWatchlistBusy.value) return;
  const assetId = target.item.assetId;
  const assetName = target.asset.name || assetId;
  removeWatchlistBusy.value = true;
  try {
    const removed = await api.RemoveWatchlistItem(assetId);
    await reloadWatchlists();
    showRemoveWatchlistModal.value = false;
    removeWatchlistTarget.value = null;
    setNotice(removed ? "success" : "warning", removed ? `${assetName} 已从自选删除。` : `${assetName} 已不在自选列表中，列表已刷新。`);
  } catch (error) {
    setNotice("error", `删除自选失败：${error instanceof Error ? error.message : String(error)}`);
  } finally {
    removeWatchlistBusy.value = false;
  }
}

function watchlistActionOptions(row: WatchlistRow) {
  return [
    { label: "K线分析", key: "kline" },
    { label: "研究中心", key: "research" },
    { label: "调整分组", key: "group" },
    { label: row.position ? "持仓管理" : "录入持仓", key: "position" },
    { label: "录入交易", key: "transaction" },
    { label: "预警设置", key: "alert" },
    { type: "divider", key: "divider" },
    { label: "从自选删除", key: "remove", props: { style: "color: #d03050" } }
  ];
}

async function handleWatchlistAction(action: string, row: WatchlistRow) {
  switch (action) {
    case "kline": selectPage("kline", row.asset.id); break;
    case "research": selectPage("research", row.asset.id); break;
    case "group": openGroupModal(row.asset.id, row.item.groupId); break;
    case "position": openPositionModal(row.asset.id); break;
    case "transaction": openTransactionModal(row.asset.id); break;
    case "alert": openAlertModal(row.asset.id); break;
    case "remove": requestRemoveWatchlist(row); break;
  }
}

function openImportModal() {
  showImportModal.value = true;
  importError.value = "";
  importPreview.value = undefined;
  reconciliationReport.value = undefined;
  importClearDemoData.value = false;
  importCreateBackup.value = true;
}

function resetImportPreview() {
  importPreview.value = undefined;
  reconciliationReport.value = undefined;
  importError.value = "";
}

function handleImportKindChange() {
  resetImportPreview();
  if (importHeaders.value.length) applyImportSuggestions();
}

async function readImportFile(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  importError.value = "";
  importPreview.value = undefined;
  try {
    const parsed = parseCSV(await file.text());
    if (!parsed.headers.length || !parsed.rows.length) throw new Error("CSV 至少需要一行表头和一行数据。");
    importFileName.value = file.name;
    importHeaders.value = parsed.headers;
    importRows.value = parsed.rows;
    applyImportSuggestions();
    await previewImport();
  } catch (error) {
    importHeaders.value = [];
    importRows.value = [];
    importError.value = `读取 CSV 失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    input.value = "";
  }
}

function applyImportSuggestions() {
  Object.keys(importMapping).forEach((key) => delete importMapping[key]);
  importFields.value.forEach((field) => {
    const header = importHeaders.value.find((candidate) => importFieldAliases[field.key]?.includes(normalizeImportHeader(candidate)));
    importMapping[field.key] = header || null;
  });
}

function buildImportRequest(): ImportRequest | null {
  const missing = importFields.value.filter((field) => field.required && !importMapping[field.key]);
  if (missing.length) {
    importError.value = `请完成必填字段映射：${missing.map((field) => field.label).join("、")}。`;
    return null;
  }
  const rows = importRows.value.map((values) => Object.fromEntries(importFields.value
    .filter((field) => importMapping[field.key])
    .map((field) => [field.key, values[importHeaders.value.indexOf(importMapping[field.key] || "")] || ""])));
  return { kind: importKind.value, sourceName: importFileName.value, rows, clearDemoData: importClearDemoData.value, createBackup: importCreateBackup.value };
}

async function previewImport() {
  const request = buildImportRequest();
  if (!request) return;
  importBusy.value = true;
  importError.value = "";
  try {
    if (request.kind === "broker_statement") {
      reconciliationReport.value = await api.PreviewBrokerReconciliation({ sourceName: request.sourceName, rows: request.rows });
    } else {
      importPreview.value = await api.PreviewImport(request);
    }
  } catch (error) {
    importError.value = `预览校验失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    importBusy.value = false;
  }
}

async function commitImport() {
  const request = buildImportRequest();
  if (!request || request.kind === "broker_statement" || !importPreview.value?.ready) return;
  if (request.clearDemoData && !window.confirm("确认清理演示数据后再导入？此操作会保留你的已有手动/导入数据，并会先创建备份。")) return;
  importBusy.value = true;
  importError.value = "";
  try {
    const result = await api.CommitImport(request);
    if (result.errors.length) {
      importPreview.value = { ...importPreview.value, valid: 0, invalid: result.errors.length, errors: result.errors, ready: false, updatedAt: new Date().toISOString() };
      importError.value = "导入未写入数据库，请处理下列错误后重新校验。";
      return;
    }
    assets.value = await api.SearchAssets("");
    await Promise.all([reloadWatchlists(), refreshPortfolioOperations()]);
    const importedAssetId = importPreview.value.sample[0]?.asset.id;
    if (importedAssetId) selectedAssetId.value = importedAssetId;
    syncApiMode();
    showImportModal.value = false;
    const backupText = result.backup?.path ? "已创建本地备份，" : "";
    const kindLabel = request.kind === "positions" ? "持仓" : request.kind === "transactions" ? "交易" : "公司行为";
    setNotice("success", `${backupText}已导入 ${result.imported} 行${kindLabel}，组合已重新计算。`);
  } catch (error) {
    importError.value = `导入失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    importBusy.value = false;
  }
}

async function createDatabaseBackup() {
  actionBusy.value = true;
  try {
    const backup = await api.CreateDatabaseBackup();
    setNotice("success", `数据库备份已创建：${backup.path}`);
  } catch (error) {
    setNotice("error", `创建备份失败：${error instanceof Error ? error.message : String(error)}`);
  } finally {
    actionBusy.value = false;
  }
}

async function clearDemoData() {
  if (!window.confirm("确认清理预置演示数据？会先创建 SQLite 备份；你已有的手动/导入数据不会被删除。")) return;
  actionBusy.value = true;
  try {
    const result = await api.ClearDemoData(true);
    assets.value = await api.SearchAssets("");
    selectedAssetId.value = assets.value[0]?.id || "";
    await Promise.all([reloadWatchlists(), refreshPortfolioOperations()]);
    setNotice("success", `已清理演示数据：${result.deletedPositions} 条持仓、${result.deletedTransactions} 条交易。`);
  } catch (error) {
    setNotice("error", `清理演示数据失败：${error instanceof Error ? error.message : String(error)}`);
  } finally {
    actionBusy.value = false;
  }
}

const importFieldAliases: Record<string, string[]> = {
  code: ["code", "代码", "证券代码", "股票代码", "证券代码股票代码", "symbol", "ticker"],
  name: ["name", "名称", "证券名称", "股票名称"],
  market: ["market", "市场", "市场类型"], exchange: ["exchange", "交易所"],
  quantity: ["quantity", "数量", "持仓数量", "成交数量", "股份", "股数"], cost: ["cost", "成本", "持仓成本", "平均成本", "成本价"],
  account: ["account", "账户", "资金账号"], stopLoss: ["stoploss", "止损", "止损价"], takeProfit: ["takeprofit", "止盈", "止盈价"],
  side: ["side", "方向", "买卖方向", "操作"], date: ["date", "日期", "成交日期", "交易日期", "生效日期", "除权日"], price: ["price", "价格", "成交价格", "成交价"], fee: ["fee", "手续费", "佣金"],
  type: ["type", "类型", "行为类型", "公司行为"], cashPerShare: ["cashpershare", "每股现金分红", "每股分红", "每股派息", "派息"], taxAmount: ["taxamount", "税费", "扣税", "红利税"], splitRatio: ["splitratio", "拆并股比例", "拆股比例", "送转比例", "比例"], note: ["note", "备注", "说明"]
};

function normalizeImportHeader(value: string) {
  return value.trim().toLowerCase().replace(/[\s_\-（）()]/g, "");
}

function importFieldLabel(field: string) {
  return Object.values(importFieldDefinitions).flat().find((item) => item.key === field)?.label || field;
}

function parseCSV(content: string) {
  const source = content.replace(/^\uFEFF/, "").replace(/\r\n?/g, "\n");
  const delimiter = source.split("\n")[0]?.split(";").length > source.split("\n")[0]?.split(",").length ? ";" : ",";
  const rows: string[][] = [];
  let cell = "";
  let row: string[] = [];
  let quoted = false;
  for (let index = 0; index < source.length; index += 1) {
    const character = source[index];
    if (character === '"') {
      if (quoted && source[index + 1] === '"') {
        cell += '"';
        index += 1;
      } else quoted = !quoted;
    } else if (character === delimiter && !quoted) {
      row.push(cell.trim());
      cell = "";
    } else if (character === "\n" && !quoted) {
      row.push(cell.trim());
      if (row.some((value) => value !== "")) rows.push(row);
      row = [];
      cell = "";
    } else cell += character;
  }
  row.push(cell.trim());
  if (row.some((value) => value !== "")) rows.push(row);
  const [headers = [], ...dataRows] = rows;
  return { headers: headers.map((header) => header.trim()), rows: dataRows.filter((row) => row.length > 0) };
}

function positionByAsset(assetId: string) {
  return portfolio.value?.rows.find((row) => row.asset.id === assetId)?.position;
}

function openPositionModal(assetId = selectedAssetId.value) {
  formError.value = "";
  const current = positionByAsset(assetId);
  Object.assign(positionForm, current || {
    assetId,
    quantity: 0,
    cost: quotesByAsset.value[assetId]?.price || 0,
    account: "默认账户",
    stopLoss: 0,
    takeProfit: 0
  });
  showPositionModal.value = true;
}

async function refreshPortfolioOperations() {
  const [portfolioData, alerts, rules] = await Promise.all([api.GetPortfolio(), api.GetHoldingRiskAlerts(), api.GetAlertRules("")]);
  portfolio.value = portfolioData;
  riskAlerts.value = alerts;
  alertRules.value = rules;
  syncApiMode();
}

async function savePosition() {
  if (!positionForm.assetId || positionForm.quantity <= 0 || positionForm.cost <= 0) {
    formError.value = "请填写有效的股票、持仓数量和平均成本。";
    return;
  }
  actionBusy.value = true;
  try {
    await api.SavePosition({ ...positionForm });
    if (!existingWatchlistAssetIds.value.has(positionForm.assetId)) {
      await api.SaveWatchlistItem(positionForm.assetId, "holding");
      await reloadWatchlists();
    }
    await refreshPortfolioOperations();
    formError.value = "";
    showPositionModal.value = false;
    setNotice("success", "持仓已保存，组合市值与风险提示已刷新。");
  } catch (error) {
    formError.value = `保存持仓失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    actionBusy.value = false;
  }
}

async function removePosition() {
  const asset = assets.value.find((item) => item.id === positionForm.assetId);
  if (!window.confirm(`确认清空 ${asset?.name || positionForm.assetId} 的持仓？交易记录和自选不会被删除。`)) return;
  actionBusy.value = true;
  try {
    await api.RemovePosition(positionForm.assetId);
    await refreshPortfolioOperations();
    showPositionModal.value = false;
    setNotice("success", `${asset?.name || positionForm.assetId} 的持仓已清空。`);
  } catch (error) {
    formError.value = `清空持仓失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    actionBusy.value = false;
  }
}

async function openTransactionModal(assetId = selectedAssetId.value) {
  formError.value = "";
  editingTransactionId.value = null;
  resetTransactionForm(assetId);
  showTransactionModal.value = true;
  await loadTransactions(assetId);
}

function resetTransactionForm(assetId = transactionForm.assetId || selectedAssetId.value) {
  formError.value = "";
  editingTransactionId.value = null;
  Object.assign(transactionForm, {
    assetId,
    account: positionByAsset(assetId)?.account === "多账户" ? "" : (positionByAsset(assetId)?.account || "默认账户"),
    side: "buy",
    date: localDateString(),
    price: quotesByAsset.value[assetId]?.price || 0,
    quantity: 0,
    fee: 0
  });
}

async function loadTransactions(assetId = transactionForm.assetId) {
  if (!assetId) return;
  transactionForm.assetId = assetId;
  transactions.value = await api.GetTransactions(assetId);
  syncApiMode();
}

async function saveTransaction() {
  if (!transactionForm.account?.trim() || !/^\d{4}-\d{2}-\d{2}$/.test(transactionForm.date) || transactionForm.price <= 0 || transactionForm.quantity <= 0 || transactionForm.fee < 0) {
    formError.value = "请填写账户、YYYY-MM-DD 日期、有效成交价格、数量和手续费。";
    return;
  }
  actionBusy.value = true;
  try {
    const transactionId = editingTransactionId.value;
    const isEditing = Boolean(transactionId);
    if (transactionId) {
      await api.UpdateTransaction({ ...transactionForm, id: transactionId });
    } else {
      await api.SaveTransaction({ ...transactionForm });
    }
    if (transactionForm.side === "buy" && !existingWatchlistAssetIds.value.has(transactionForm.assetId)) {
      await api.SaveWatchlistItem(transactionForm.assetId, "holding");
      await reloadWatchlists();
    }
    await Promise.all([loadTransactions(transactionForm.assetId), refreshPortfolioOperations()]);
    resetTransactionForm(transactionForm.assetId);
    formError.value = "";
    setNotice("success", isEditing ? "交易已修改，持仓数量和平均成本已重新计算。" : "交易已记录，持仓数量和平均成本已重新计算。");
  } catch (error) {
    formError.value = `保存交易失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    actionBusy.value = false;
  }
}

function editTransaction(transaction: Transaction) {
  formError.value = "";
  editingTransactionId.value = transaction.id;
  Object.assign(transactionForm, {
    assetId: transaction.assetId,
    account: transaction.account || "默认账户",
    side: transaction.side,
    date: transaction.date,
    price: transaction.price,
    quantity: transaction.quantity,
    fee: transaction.fee
  });
}

async function removeTransaction(transaction: Transaction) {
  if (!window.confirm(`确认删除 ${transaction.date} 的${transaction.side === "buy" ? "买入" : "卖出"}记录？系统会重新计算该标的持仓。`)) return;
  actionBusy.value = true;
  try {
    await api.RemoveTransaction(transaction.id);
    if (editingTransactionId.value === transaction.id) resetTransactionForm(transaction.assetId);
    await Promise.all([loadTransactions(transaction.assetId), refreshPortfolioOperations()]);
    setNotice("success", "交易已删除，持仓数量和平均成本已重新计算。");
  } catch (error) {
    formError.value = `删除交易失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    actionBusy.value = false;
  }
}

async function openTransferModal(assetId = selectedAssetId.value) {
  transferError.value = "";
  Object.assign(transferForm, { assetId, fromAccount: positionByAsset(assetId)?.account === "多账户" ? "" : (positionByAsset(assetId)?.account || "默认账户"), toAccount: "", date: localDateString(), quantity: 0, fee: 0, note: "" });
  showTransferModal.value = true;
  await loadTransfers(assetId);
}

async function loadTransfers(assetId = transferForm.assetId) {
  if (!assetId) return;
  transferForm.assetId = assetId;
  transfers.value = await api.GetAccountTransfers(assetId);
  syncApiMode();
}

async function saveTransfer() {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(transferForm.date) || !transferForm.fromAccount.trim() || !transferForm.toAccount.trim() || transferForm.fromAccount.trim() === transferForm.toAccount.trim() || transferForm.quantity <= 0 || transferForm.fee < 0) {
    transferError.value = "请填写不同的转出/转入账户、YYYY-MM-DD 日期和有效数量。";
    return;
  }
  actionBusy.value = true;
  try {
    await api.SaveAccountTransfer({ ...transferForm, cost: 0 });
    await Promise.all([loadTransfers(transferForm.assetId), refreshPortfolioOperations()]);
    transferForm.quantity = 0;
    transferForm.note = "";
    setNotice("success", "转仓已记录，两个账户的持仓和平均成本已重新计算。");
  } catch (error) {
    transferError.value = `转仓失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    actionBusy.value = false;
  }
}

async function removeTransfer(transferId: string) {
  if (!window.confirm("确认删除该转仓记录？系统会重新计算两个账户持仓。")) return;
  actionBusy.value = true;
  try {
    await api.RemoveAccountTransfer(transferId);
    await Promise.all([loadTransfers(), refreshPortfolioOperations()]);
    setNotice("success", "转仓记录已删除，账户持仓已重新计算。");
  } catch (error) {
    transferError.value = `删除转仓失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    actionBusy.value = false;
  }
}

async function openCorporateActionModal(assetId = selectedAssetId.value) {
  corporateActionError.value = "";
  resetCorporateActionForm(assetId);
  showCorporateActionModal.value = true;
  await loadCorporateActions(assetId);
}

function resetCorporateActionForm(assetId = corporateActionForm.assetId || selectedAssetId.value) {
  editingCorporateActionId.value = null;
  corporateActionError.value = "";
  Object.assign(corporateActionForm, {
    assetId,
    type: "dividend",
    date: localDateString(),
    cashPerShare: 0,
    taxAmount: 0,
    taxMode: "auto",
    splitRatio: 1,
    note: ""
  });
}

async function loadCorporateActions(assetId = corporateActionForm.assetId) {
  if (!assetId) return;
  corporateActionForm.assetId = assetId;
  corporateActions.value = await api.GetCorporateActions(assetId);
  syncApiMode();
}

async function saveCorporateAction() {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(corporateActionForm.date)) {
    corporateActionError.value = "请填写 YYYY-MM-DD 生效日期。";
    return;
  }
  if (corporateActionForm.type === "dividend" && (corporateActionForm.cashPerShare <= 0 || corporateActionForm.taxAmount < 0)) {
    corporateActionError.value = "请填写大于 0 的每股现金分红，以及不小于 0 的税费。";
    return;
  }
  if (corporateActionForm.type === "split" && corporateActionForm.splitRatio <= 0) {
    corporateActionError.value = "拆股比例必须大于 0；例如 10 转 5 可填写 1.5。";
    return;
  }
  actionBusy.value = true;
  try {
    const actionId = editingCorporateActionId.value;
    const editing = Boolean(actionId);
    if (actionId) await api.UpdateCorporateAction({ ...corporateActionForm, id: actionId });
    else await api.SaveCorporateAction({ ...corporateActionForm });
    await Promise.all([loadCorporateActions(corporateActionForm.assetId), refreshPortfolioOperations()]);
    resetCorporateActionForm(corporateActionForm.assetId);
    setNotice("success", editing ? "公司行为已修改，账本与组合已重新计算。" : "公司行为已保存，账本与组合已重新计算。");
  } catch (error) {
    corporateActionError.value = `保存公司行为失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    actionBusy.value = false;
  }
}

function editCorporateAction(action: CorporateAction) {
  editingCorporateActionId.value = action.id;
  corporateActionError.value = "";
  Object.assign(corporateActionForm, {
    assetId: action.assetId,
    type: action.type,
    date: action.date,
    cashPerShare: action.cashPerShare,
    taxAmount: action.taxAmount,
    taxMode: action.taxMode || "manual",
    splitRatio: action.splitRatio,
    note: action.note || ""
  });
}

async function openDividendTaxRuleModal() {
  dividendTaxRules.value = await api.GetDividendTaxRules();
  Object.assign(dividendTaxRuleForm, { name: "", market: "A股", rate: 0, effectiveFrom: "", effectiveTo: "", enabled: true });
  showDividendTaxRuleModal.value = true;
}

async function saveDividendTaxRule() {
  if (!dividendTaxRuleForm.name.trim() || dividendTaxRuleForm.rate < 0 || dividendTaxRuleForm.rate > 1) {
    setNotice("error", "请填写模板名称和 0 至 1 之间的税率。");
    return;
  }
  actionBusy.value = true;
  try {
    await api.SaveDividendTaxRule({ ...dividendTaxRuleForm });
    dividendTaxRules.value = await api.GetDividendTaxRules();
    Object.assign(dividendTaxRuleForm, { name: "", market: "A股", rate: 0, effectiveFrom: "", effectiveTo: "", enabled: true });
    setNotice("success", "分红税率模板已保存；新建自动分红时会按该规则计算。");
  } catch (error) {
    setNotice("error", `保存税率模板失败：${error instanceof Error ? error.message : String(error)}`);
  } finally {
    actionBusy.value = false;
  }
}

async function removeDividendTaxRule(ruleId: string) {
  if (!window.confirm("确认删除该税率模板？已入账的历史分红不会变化。")) return;
  actionBusy.value = true;
  try {
    await api.RemoveDividendTaxRule(ruleId);
    dividendTaxRules.value = await api.GetDividendTaxRules();
    setNotice("success", "分红税率模板已删除。");
  } catch (error) {
    setNotice("error", `删除税率模板失败：${error instanceof Error ? error.message : String(error)}`);
  } finally {
    actionBusy.value = false;
  }
}

async function openAIProviderModal() {
  aiProviderError.value = "";
  aiProviderTestMessage.value = "";
  aiProviderTestOK.value = false;
  try {
    const config = await api.GetAIProviderConfig();
    aiProviderConfig.value = config;
    Object.assign(aiProviderForm, { ...config, apiKey: "", clearApiKey: false });
  } catch (error) {
    aiProviderError.value = `无法读取已保存配置：${error instanceof Error ? error.message : String(error)}`;
  }
  showAIProviderModal.value = true;
}

function applyAIProviderDefaults(provider: AIProviderConfig["provider"]) {
  if (provider !== "mimo_compatible") return;
  aiProviderForm.baseUrl = "https://api.xiaomimimo.com/v1";
  aiProviderForm.model = "mimo-v2.5-pro";
}

async function saveAIProviderConfig() {
  aiProviderError.value = "";
  aiProviderTestMessage.value = "";
  aiProviderBusy.value = true;
  try {
    const saved = await api.SaveAIProviderConfig({ ...aiProviderForm });
    aiProviderConfig.value = saved;
    Object.assign(aiProviderForm, { ...saved, apiKey: "", clearApiKey: false });
    setNotice("success", "AI 模型配置已保存到本机；Key 已存入 macOS 钥匙串。");
  } catch (error) {
    aiProviderError.value = `保存配置失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    aiProviderBusy.value = false;
  }
}

async function testAIProvider() {
  aiProviderError.value = "";
  aiProviderTestMessage.value = "";
  aiProviderBusy.value = true;
  try {
    const saved = await api.SaveAIProviderConfig({ ...aiProviderForm });
    aiProviderConfig.value = saved;
    Object.assign(aiProviderForm, { ...saved, apiKey: "", clearApiKey: false });
    const result = await api.TestAIProvider();
    aiProviderTestOK.value = result.ok;
    aiProviderTestMessage.value = `${result.message} ${result.latencyMs ? `延迟 ${result.latencyMs} ms。` : ""}`.trim();
  } catch (error) {
    aiProviderTestOK.value = false;
    aiProviderError.value = `测试连接失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    aiProviderBusy.value = false;
  }
}

async function openDataSourceModal() {
  dataSourceError.value = "";
  Object.keys(dataSourceTestMessages).forEach((key) => delete dataSourceTestMessages[key]);
  Object.keys(dataSourceTestOK).forEach((key) => delete dataSourceTestOK[key]);
  try {
    const configs = await api.GetDataSourceConfigs();
    dataSourceConfigs.value = configs;
    dataSourceForm.value = structuredClone(configs).map((source) => ({ ...source, apiKey: "", clearApiKey: false }));
  } catch (error) {
    dataSourceError.value = `无法读取数据源配置：${error instanceof Error ? error.message : String(error)}`;
  }
  showDataSourceModal.value = true;
}

async function refreshMCPProviders() {
  mcpBusy.value = true;
  mcpError.value = "";
  try {
    mcpProviders.value = await api.GetMCPProviders();
  } catch (error) {
    mcpError.value = `读取 MCP 状态失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    mcpBusy.value = false;
  }
}

async function handleMCPOAuthComplete(event: Event) {
  const providerId = (event as CustomEvent<{ providerId?: MCPProvider["id"] }>).detail?.providerId;
  await refreshMCPProviders();
  const provider = mcpProviders.value.find((item) => item.id === providerId);
  if (provider?.connected) {
    mcpTestMessages[provider.id] = "只读授权已完成，连接状态已自动刷新。";
    operationNotice.value = { type: "success", text: `${provider.name} 已完成只读连接。` };
  } else {
    mcpError.value = "授权回调已返回，但尚未检测到访问令牌，请重新连接或查看本地诊断日志。";
  }
}

async function openMCPModal() {
  showMCPModal.value = true;
  await refreshMCPProviders();
}

function openAuthorizationURL(authorizationUrl: string) {
  const url = new URL(authorizationUrl);
  if (url.protocol !== "https:") throw new Error("授权地址不是安全的 HTTPS 链接");

  const nativeBrowser = window.webkit?.messageHandlers?.openExternal;
  if (nativeBrowser) {
    nativeBrowser.postMessage(url.toString());
    return;
  }

  const popup = window.open(url.toString(), "_blank");
  if (!popup) throw new Error("浏览器阻止了授权窗口，请允许弹出窗口后重试");
  popup.opener = null;
}

async function connectMCP(providerId: MCPProvider["id"]) {
  mcpBusy.value = true;
  mcpError.value = "";
  try {
    const result = await api.StartMCPOAuth(providerId);
    openAuthorizationURL(result.authorizationUrl);
    mcpTestMessages[providerId] = providerId === "tdx_mcp" && window.webkit?.messageHandlers?.openExternal
      ? `等待应用内授权，授权范围：${result.scope}。成功后会自动刷新连接状态。`
      : `等待浏览器授权，授权范围：${result.scope}。完成后点击“刷新授权状态”。`;
  } catch (error) {
    mcpError.value = `启动授权失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    mcpBusy.value = false;
  }
}

async function testMCP(providerId: MCPProvider["id"]) {
  mcpBusy.value = true;
  mcpError.value = "";
  try {
    const result = await api.TestMCP(providerId);
    mcpTestMessages[providerId] = `${result.message} 延迟 ${result.latencyMs}ms。`;
    await refreshMCPProviders();
  } catch (error) {
    mcpError.value = `MCP 测试失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    mcpBusy.value = false;
  }
}

async function disconnectMCP(providerId: MCPProvider["id"]) {
  if (!window.confirm("确认断开此金融 MCP？本地真实缓存不会删除。")) return;
  mcpBusy.value = true;
  try {
    await api.DisconnectMCP(providerId);
    delete mcpTestMessages[providerId];
    await refreshMCPProviders();
  } catch (error) {
    mcpError.value = `断开失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    mcpBusy.value = false;
  }
}

async function saveDataSourceConfigs() {
  dataSourceError.value = "";
  dataSourceBusy.value = true;
  try {
    const saved = await api.SaveDataSourceConfigs(dataSourceForm.value);
    dataSourceConfigs.value = saved;
    dataSourceForm.value = structuredClone(saved).map((source) => ({ ...source, apiKey: "", clearApiKey: false }));
    if (realtimeConfig.value) {
      const enabledNames = new Set(saved.filter((source) => source.enabled).map((source) => source.name));
      realtimeConfig.value.dataSources = realtimeConfig.value.dataSources.filter((name) => name === "本地缓存" || enabledNames.has(name));
      if (!realtimeConfig.value.dataSources.length && enabledNames.has("EastMoney")) realtimeConfig.value.dataSources = ["EastMoney", "本地缓存"];
      realtimeConfig.value = await api.SaveRealtimeRefreshConfig(realtimeConfig.value);
    }
    setNotice("success", "数据源配置已保存；行情刷新将按当前优先级执行。");
  } catch (error) {
    dataSourceError.value = `保存数据源配置失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    dataSourceBusy.value = false;
  }
}

async function testDataSource(id: DataSourceConfig["id"]) {
  dataSourceError.value = "";
  dataSourceBusy.value = true;
  try {
    await saveDataSourceConfigs();
    if (dataSourceError.value) return;
    const result = await api.TestDataSource(id);
    dataSourceTestOK[id] = result.ok;
    dataSourceTestMessages[id] = `${result.message}${result.latencyMs ? ` 延迟 ${result.latencyMs} ms。` : ""}`;
  } catch (error) {
    dataSourceTestOK[id] = false;
    dataSourceTestMessages[id] = `测试失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    dataSourceBusy.value = false;
  }
}

async function runConfiguredDataFetch() {
  dataSourceBusy.value = true;
  try {
    await api.RunRefreshNow(realtimeConfig.value?.scope || "positions");
    await refreshRuntimeState();
    setNotice("success", "已按当前数据源优先级执行抓取并刷新行情、风险提示。 ");
  } catch (error) {
    setNotice("error", `抓取失败：${error instanceof Error ? error.message : String(error)}`);
  } finally {
    dataSourceBusy.value = false;
  }
}

async function removeCorporateAction(action: CorporateAction) {
  const label = action.type === "dividend" ? "现金分红" : "拆股 / 合股";
  if (!window.confirm(`确认删除 ${action.date} 的${label}记录？系统会重新计算该标的账本。`)) return;
  actionBusy.value = true;
  try {
    await api.RemoveCorporateAction(action.id);
    if (editingCorporateActionId.value === action.id) resetCorporateActionForm(action.assetId);
    await Promise.all([loadCorporateActions(action.assetId), refreshPortfolioOperations()]);
    setNotice("success", "公司行为已删除，账本与组合已重新计算。");
  } catch (error) {
    corporateActionError.value = `删除公司行为失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    actionBusy.value = false;
  }
}

async function openAlertModal(assetId = selectedAssetId.value) {
  formError.value = "";
  Object.assign(alertForm, { assetId, ruleType: "price_below", threshold: quotesByAsset.value[assetId]?.price || 0, enabled: true });
  showAlertModal.value = true;
  await loadAlertRules(assetId);
}

async function loadAlertRules(assetId = alertForm.assetId) {
  if (!assetId) return;
  alertForm.assetId = assetId;
  alertRules.value = await api.GetAlertRules("");
  syncApiMode();
}

async function saveAlertRule() {
  if (!alertForm.assetId || alertForm.threshold <= 0) {
    formError.value = "请选择股票并填写大于 0 的预警阈值。";
    return;
  }
  actionBusy.value = true;
  try {
    await api.CreateAlertRule({ ...alertForm });
    if (!existingWatchlistAssetIds.value.has(alertForm.assetId)) {
      await api.SaveWatchlistItem(alertForm.assetId, "focus");
      await reloadWatchlists();
    }
    await loadAlertRules(alertForm.assetId);
    formError.value = "";
    setNotice("success", "预警规则已保存。");
  } catch (error) {
    formError.value = `保存预警失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    actionBusy.value = false;
  }
}

async function removeAlertRule(ruleId: string) {
  actionBusy.value = true;
  try {
    await api.RemoveAlertRule(ruleId);
    await loadAlertRules(alertForm.assetId);
    setNotice("success", "预警规则已删除。");
  } catch (error) {
    formError.value = `删除预警失败：${error instanceof Error ? error.message : String(error)}`;
  } finally {
    actionBusy.value = false;
  }
}

function alertRuleLabel(rule: AlertRule) {
  const label = alertRuleTypeOptions.find((item) => item.value === rule.ruleType)?.label || rule.ruleType;
  const suffix = rule.ruleType === "change_percent" || rule.ruleType === "volume_change" ? "%" : "";
  return `${label} ${money(rule.threshold, 4)}${suffix}`;
}

function alertSummary(assetId: string, fallback = "") {
  const rule = alertRules.value.find((item) => item.assetId === assetId && item.enabled);
  return rule ? alertRuleLabel(rule) : fallback || "未设置";
}

async function retryBackend() {
  resetApiDiagnostics();
  viewStatus.value = "normal";
  await loadAll();
  setNotice(apiDiagnostics.value.degraded ? "warning" : "success", apiDiagnostics.value.degraded ? "Local API 仍有部分接口回退，请检查后端日志。" : "Local API 已重新连接。");
}

async function runTask(taskId: string) {
  await api.RunTask(taskId);
  await refreshRuntimeState();
}

async function runAllTasks() {
  await Promise.all(tasks.value.map((task) => api.RunTask(task.id)));
  await refreshRuntimeState();
}

async function refreshRuntimeState() {
  const [taskList, refreshState, logs, alerts, hotList] = await Promise.all([
    api.GetTasks(),
    api.GetRefreshStatus(),
    api.GetTaskLogs(),
    api.GetHoldingRiskAlerts(),
    api.GetHotRecommendations()
  ]);
  tasks.value = taskList;
  refreshStatus.value = refreshState;
  taskLogs.value = logs.rows;
  riskAlerts.value = alerts;
  hotRecommendations.value = hotList;
  syncApiMode();
}

async function saveRealtimeConfig() {
  if (!realtimeConfig.value) return;
  realtimeConfig.value = await api.SaveRealtimeRefreshConfig(realtimeConfig.value);
  await refreshRuntimeState();
}

async function runRefreshNow() {
  await api.RunRefreshNow(realtimeConfig.value?.scope || "positions");
  await refreshRuntimeState();
}

function sendAssistantMessage() {
  const content = assistantInput.value.trim();
  if (!content) return;
  assistantMessages.value.push({ role: "user", content });
  assistantMessages.value.push({
    role: "assistant",
    content: `${selectedAsset.value?.name || "当前标的"} 当前评分 ${stockReport.value?.score ?? "-"}，趋势为${stockReport.value?.trend ?? "观察"}。关键观察：${stockReport.value?.triggers[0] || stockReport.value?.risks[0] || "暂无强信号"}`
  });
  assistantInput.value = "";
}

function downloadReport() {
  if (!stockReport.value || !backtest.value || !selectedAsset.value) return;
  const markdown = exportMarkdownReport(stockReport.value, backtest.value);
  const blob = new Blob([markdown], { type: "text/markdown;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = `${selectedAsset.value.code}-analysis-report.md`;
  link.click();
  URL.revokeObjectURL(url);
}

function localDateString() {
  const now = new Date();
  const offset = now.getTimezoneOffset() * 60_000;
  return new Date(now.getTime() - offset).toISOString().slice(0, 10);
}

function formatMoney(value: number | undefined) {
  if (value === undefined) return "-";
  if (Math.abs(value) >= 10000) return `${money(value / 10000)}万`;
  return money(value);
}

function assetPrice(asset: Asset | undefined, value: number | undefined) {
  return money(value, asset?.market === "基金" ? 4 : 2);
}

function formatSignedMoney(value: number | undefined) {
  if (value === undefined) return "-";
  const sign = value > 0 ? "+" : "";
  return `${sign}${formatMoney(value)}`;
}

function riskTagType(level: HoldingRiskAlert["level"]) {
  if (level === "high") return "error";
  if (level === "medium") return "warning";
  if (level === "opportunity") return "success";
  return "default";
}

function signalTagType(direction: Signal["direction"]) {
  if (direction === "risk" || direction === "risk_control") return "warning";
  if (direction === "watch_buy") return "success";
  if (direction === "watch_sell") return "error";
  return "default";
}

function taskTagType(status: Task["status"]) {
  if (status === "done") return "success";
  if (status === "running") return "warning";
  if (status === "failed") return "error";
  return "default";
}

function evidenceStatusLabel(section: DimensionAnalysis) {
  if (section.name === "资金面" && section.status === "available" && section.qualityStatus === "insufficient_history") {
    return "已连接，历史证据不足";
  }
  const status = section.status;
  return {
    available: "已获取",
    confirmed_empty: "确认无事件",
    unavailable: "未获取",
    failed: "获取失败",
    stale: "过期缓存"
  }[status];
}

function evidenceStatusTagType(status: EvidenceStatus) {
  if (status === "available" || status === "confirmed_empty") return "success";
  if (status === "stale") return "warning";
  if (status === "failed") return "error";
  return "default";
}

function dimensionScoreFor(name: string) {
  return stockReport.value?.scoreBreakdown?.dimensions.find((item) => item.name === name)?.rawScore ?? null;
}

function dimensionSignalFor(name: string) {
  return stockReport.value?.overallAnalysis?.dimensionViews.find((item) => item.name === name)?.signal || "数据不足";
}

function dimensionSignalTagType(signal: string): "success" | "info" | "warning" | "error" | "default" {
  if (signal === "偏强" || signal === "中性偏强") return "success";
  if (signal === "中性") return "info";
  if (signal === "中性偏弱") return "warning";
  if (signal === "偏弱") return "error";
  return "default";
}

function overallStanceTagType(stance: string): "success" | "info" | "warning" | "error" {
  if (stance === "偏积极观察") return "success";
  if (stance === "中性偏积极" || stance === "中性等待") return "info";
  if (stance === "谨慎观察") return "warning";
  return "error";
}

function overallStanceAlertType(stance: string): "success" | "info" | "warning" | "error" {
  return overallStanceTagType(stance);
}

function dimensionErrorText(name: string, status: EvidenceStatus) {
  if (status === "stale") return `${name}实时更新失败，当前仅展示带时间标记的过期真实缓存。`;
  return `${name}数据源连接失败，请稍后重试；未获取数据不等于确认无数据。`;
}

function taskStatusLabel(status: Task["status"]) {
  return { idle: "待运行", running: "运行中", failed: "失败", done: "完成" }[status];
}

function buildKlineChart(rows: KLine[], bundle?: IndicatorBundle) {
  const width = 960;
  const height = 340;
  const pad = { left: 48, right: 18, top: 16, bottom: 30 };
  const visible = rows.slice(-90);
  if (!visible.length) return { width, height, grid: [], candles: [], maPath: "" };
  const prices = visible.flatMap((row) => [row.high, row.low]);
  const max = Math.max(...prices);
  const min = Math.min(...prices);
  const scaleY = (price: number) => pad.top + ((max - price) / (max - min || 1)) * (height - pad.top - pad.bottom);
  const step = (width - pad.left - pad.right) / visible.length;
  const grid = [0, 1, 2, 3, 4].map((index) => {
    const y = pad.top + index * ((height - pad.top - pad.bottom) / 4);
    const price = max - index * ((max - min) / 4);
    return { y, price };
  });
  const candles = visible.map((row, index) => {
    const x = pad.left + index * step + step / 2;
    const yOpen = scaleY(row.open);
    const yClose = scaleY(row.close);
    const yHigh = scaleY(row.high);
    const yLow = scaleY(row.low);
    return {
      key: `${row.date}-${index}`,
      x,
      yHigh,
      yLow,
      bodyY: Math.min(yOpen, yClose),
      bodyH: Math.max(1, Math.abs(yClose - yOpen)),
      width: Math.max(2, step * 0.56),
      color: row.close >= row.open ? "#d93025" : "#079455"
    };
  });
  const ma20 = bundle?.series.ma20.slice(-90) || [];
  let started = false;
  const maPath = ma20
    .map((value, index) => {
      if (!value) return "";
      const x = pad.left + index * step + step / 2;
      const command = started ? "L" : "M";
      started = true;
      return `${command} ${x.toFixed(1)} ${scaleY(value).toFixed(1)}`;
    })
    .filter(Boolean)
    .join(" ");
  return { width, height, grid, candles, maPath };
}

function buildEquityChart(curve: Array<{ date: string; value: number }>) {
  const width = 960;
  const height = 260;
  const pad = 26;
  if (!curve.length) return { width, height, path: "" };
  const values = curve.map((point) => point.value);
  const max = Math.max(...values);
  const min = Math.min(...values);
  const x = (index: number) => pad + (index / Math.max(1, curve.length - 1)) * (width - pad * 2);
  const y = (value: number) => pad + ((max - value) / (max - min || 1)) * (height - pad * 2);
  const path = curve.map((point, index) => `${index === 0 ? "M" : "L"} ${x(index).toFixed(1)} ${y(point.value).toFixed(1)}`).join(" ");
  return { width, height, path };
}
</script>
