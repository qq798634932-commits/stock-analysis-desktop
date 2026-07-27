package backend

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	gotdx "github.com/bensema/gotdx"
	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
	_ "github.com/glebarez/go-sqlite"
)

const disclaimer = "仅供研究，不构成投资建议"
const aiProviderKeychainService = "stock-analysis-desktop.ai-provider"
const dataSourceSettingKey = "market_data_source_configs"
const marketCatalogStatusSettingKey = "market_catalog_sync_status"

type Config struct {
	DBPath          string
	MigrationsDir   string
	Python          string
	SidecarPath     string
	HTTPAddr        string
	FrontendDir     string
	DisableDemoSeed bool
}

type App struct {
	db             *sql.DB
	cfg            Config
	client         *http.Client
	refreshMu      sync.Mutex
	refreshStop    chan struct{}
	refreshRunning bool
	refreshNextRun string
}

type APIError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Detail    string `json:"detail,omitempty"`
	Source    string `json:"source,omitempty"`
	Retryable bool   `json:"retryable"`
}

type AIProviderConfig struct {
	Provider         string `json:"provider"`
	BaseURL          string `json:"baseUrl"`
	Model            string `json:"model"`
	Enabled          bool   `json:"enabled"`
	APIKey           string `json:"apiKey,omitempty"`
	ClearAPIKey      bool   `json:"clearApiKey,omitempty"`
	APIKeyConfigured bool   `json:"apiKeyConfigured"`
	UpdatedAt        string `json:"updatedAt,omitempty"`
}

type AIProviderTestResult struct {
	OK        bool   `json:"ok"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	LatencyMS int64  `json:"latencyMs"`
	Message   string `json:"message"`
}

// DataSourceConfig contains only non-sensitive source settings. API keys are
// stored independently in the macOS Keychain and are never returned to the UI.
type DataSourceConfig struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Enabled          bool     `json:"enabled"`
	BaseURL          string   `json:"baseUrl"`
	RequiresAPIKey   bool     `json:"requiresApiKey"`
	APIKey           string   `json:"apiKey,omitempty"`
	ClearAPIKey      bool     `json:"clearApiKey,omitempty"`
	APIKeyConfigured bool     `json:"apiKeyConfigured"`
	Markets          []string `json:"markets"`
	Capabilities     []string `json:"capabilities"`
	Description      string   `json:"description"`
	UpdatedAt        string   `json:"updatedAt,omitempty"`
}

type DataSourceTestResult struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	OK        bool   `json:"ok"`
	Status    string `json:"status"`
	LatencyMS int64  `json:"latencyMs"`
	Message   string `json:"message"`
	CheckedAt string `json:"checkedAt"`
}

type APIResult[T any] struct {
	Data  T         `json:"data"`
	Error *APIError `json:"error,omitempty"`
}

type Asset struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Market   string `json:"market"`
	Exchange string `json:"exchange"`
	Industry string `json:"industry,omitempty"`
	Pinyin   string `json:"pinyin,omitempty"`
}

type Quote struct {
	AssetID       string  `json:"assetId"`
	Price         float64 `json:"price"`
	Open          float64 `json:"open,omitempty"`
	PrevClose     float64 `json:"prevClose,omitempty"`
	Change        float64 `json:"change"`
	ChangePercent float64 `json:"changePercent"`
	High          float64 `json:"high"`
	Low           float64 `json:"low"`
	Amount        float64 `json:"amount"`
	Turnover      float64 `json:"turnover,omitempty"`
	PE            float64 `json:"pe,omitempty"`
	PB            float64 `json:"pb,omitempty"`
	Source        string  `json:"source"`
	FetchedAt     string  `json:"fetchedAt"`
	TradingDay    string  `json:"tradingDay"`
	Cached        bool    `json:"cached"`
	CacheExpireAt string  `json:"cacheExpireAt"`
}

type QuoteBatchResult struct {
	Quotes    map[string]Quote  `json:"quotes"`
	Errors    map[string]string `json:"errors,omitempty"`
	Source    string            `json:"source"`
	FetchedAt string            `json:"fetchedAt"`
}

type MarketCatalogSyncResult struct {
	Source     string `json:"source"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
	Total      int    `json:"total"`
	Upserted   int    `json:"upserted"`
	Rejected   int    `json:"rejected"`
	Cleaned    int    `json:"cleaned"`
	Message    string `json:"message"`
}

type KLine struct {
	AssetID       string  `json:"assetId"`
	Date          string  `json:"date"`
	Open          float64 `json:"open"`
	High          float64 `json:"high"`
	Low           float64 `json:"low"`
	Close         float64 `json:"close"`
	Volume        float64 `json:"volume"`
	Amount        float64 `json:"amount"`
	Source        string  `json:"source"`
	FetchedAt     string  `json:"fetchedAt"`
	TradingDay    string  `json:"tradingDay"`
	Cached        bool    `json:"cached"`
	CacheExpireAt string  `json:"cacheExpireAt"`
}

type WatchlistGroup struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Items []WatchlistItem `json:"items,omitempty"`
}

type WatchlistItem struct {
	AssetID string `json:"assetId"`
	GroupID string `json:"groupId"`
	Alarm   string `json:"alarm,omitempty"`
}

type Position struct {
	AssetID    string  `json:"assetId"`
	Quantity   float64 `json:"quantity"`
	Cost       float64 `json:"cost"`
	Account    string  `json:"account,omitempty"`
	StopLoss   float64 `json:"stopLoss,omitempty"`
	TakeProfit float64 `json:"takeProfit,omitempty"`
}

type Transaction struct {
	ID       string  `json:"id"`
	AssetID  string  `json:"assetId"`
	Side     string  `json:"side"`
	Date     string  `json:"date"`
	Price    float64 `json:"price"`
	Quantity float64 `json:"quantity"`
	Fee      float64 `json:"fee"`
	Account  string  `json:"account,omitempty"`
}

type AccountTransfer struct {
	ID          string  `json:"id"`
	AssetID     string  `json:"assetId"`
	FromAccount string  `json:"fromAccount"`
	ToAccount   string  `json:"toAccount"`
	Date        string  `json:"date"`
	Quantity    float64 `json:"quantity"`
	Cost        float64 `json:"cost"`
	Fee         float64 `json:"fee"`
	Note        string  `json:"note,omitempty"`
}

type CorporateAction struct {
	ID           string  `json:"id"`
	AssetID      string  `json:"assetId"`
	Type         string  `json:"type"`
	Date         string  `json:"date"`
	CashPerShare float64 `json:"cashPerShare"`
	TaxAmount    float64 `json:"taxAmount"`
	TaxPerShare  float64 `json:"taxPerShare,omitempty"`
	TaxMode      string  `json:"taxMode,omitempty"`
	TaxRuleID    string  `json:"taxRuleId,omitempty"`
	TaxRate      float64 `json:"taxRate,omitempty"`
	SplitRatio   float64 `json:"splitRatio"`
	Note         string  `json:"note,omitempty"`
}

type DividendTaxRule struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Market        string  `json:"market"`
	Rate          float64 `json:"rate"`
	EffectiveFrom string  `json:"effectiveFrom,omitempty"`
	EffectiveTo   string  `json:"effectiveTo,omitempty"`
	Enabled       bool    `json:"enabled"`
}

type PortfolioExposure struct {
	Name   string  `json:"name"`
	Value  float64 `json:"value"`
	Weight float64 `json:"weight"`
}

type ledgerState struct {
	Position             Position
	RealizedPnl          float64
	DividendIncome       float64
	CorporateActionCount int
}

type ledgerEvent struct {
	Date        string
	Order       int
	ID          string
	Action      *CorporateAction
	Transaction *Transaction
	Transfer    *AccountTransfer
}

type PortfolioSummary struct {
	Positions           []PositionRow       `json:"positions"`
	TotalValue          float64             `json:"totalValue"`
	TotalCost           float64             `json:"totalCost"`
	TotalPnl            float64             `json:"totalPnl"`
	TotalRealizedPnl    float64             `json:"totalRealizedPnl"`
	TotalDividendIncome float64             `json:"totalDividendIncome"`
	TotalReturn         float64             `json:"totalReturn"`
	IndustryExposure    []PortfolioExposure `json:"industryExposure"`
	AccountExposure     []PortfolioExposure `json:"accountExposure"`
	UpdatedAt           string              `json:"updatedAt"`
}

type PositionRow struct {
	Asset                Asset    `json:"asset"`
	Position             Position `json:"position"`
	Quote                Quote    `json:"quote"`
	MarketValue          float64  `json:"marketValue"`
	CostValue            float64  `json:"costValue"`
	Pnl                  float64  `json:"pnl"`
	PnlPercent           float64  `json:"pnlPercent"`
	RealizedPnl          float64  `json:"realizedPnl"`
	DividendIncome       float64  `json:"dividendIncome"`
	CorporateActionCount int      `json:"corporateActionCount"`
	RiskState            string   `json:"riskState"`
	RiskReason           string   `json:"riskReason"`
}

type IndexQuote struct {
	Name          string  `json:"name"`
	Value         float64 `json:"value"`
	ChangePercent float64 `json:"changePercent"`
}

type MarketBreadth struct {
	Up          int     `json:"up"`
	Down        int     `json:"down"`
	Flat        int     `json:"flat"`
	Amount      float64 `json:"amount"`
	Northbound  float64 `json:"northbound,omitempty"`
	Southbound  float64 `json:"southbound,omitempty"`
	Temperature int     `json:"temperature"`
}

type SectorRank struct {
	Code                string  `json:"code,omitempty"`
	Name                string  `json:"name"`
	ChangePercent       float64 `json:"changePercent"`
	Inflow              float64 `json:"inflow"`
	InflowPercent       float64 `json:"inflowPercent,omitempty"`
	LeaderName          string  `json:"leaderName,omitempty"`
	LeaderCode          string  `json:"leaderCode,omitempty"`
	LeaderChangePercent float64 `json:"leaderChangePercent,omitempty"`
	Strength            int     `json:"strength"`
}

type MarketEvent struct {
	ID         string  `json:"id"`
	AssetID    string  `json:"assetId,omitempty"`
	Code       string  `json:"code,omitempty"`
	Name       string  `json:"name"`
	EventType  string  `json:"eventType"`
	Detail     string  `json:"detail"`
	Impact     string  `json:"impact"`
	Confidence int     `json:"confidence"`
	Change     float64 `json:"changePercent,omitempty"`
	Time       string  `json:"time"`
	Source     string  `json:"source"`
}

type MarketSnapshot struct {
	Market        string        `json:"market"`
	Indices       []IndexQuote  `json:"indices"`
	Breadth       MarketBreadth `json:"breadth"`
	Sectors       []SectorRank  `json:"sectors"`
	HotEvents     []MarketEvent `json:"hotEvents"`
	HotStocks     []Asset       `json:"hotStocks"`
	Source        string        `json:"source"`
	FetchedAt     string        `json:"fetchedAt"`
	TradingDay    string        `json:"tradingDay"`
	Cached        bool          `json:"cached"`
	CacheExpireAt string        `json:"cacheExpireAt"`
}

type ResearchItem struct {
	ID                string `json:"id"`
	AssetID           string `json:"assetId,omitempty"`
	Type              string `json:"type"`
	EventType         string `json:"eventType,omitempty"`
	Title             string `json:"title"`
	Summary           string `json:"summary"`
	Impact            string `json:"impact"`
	URL               string `json:"url"`
	PublishedAt       string `json:"publishedAt,omitempty"`
	Source            string `json:"source"`
	Relevance         int    `json:"relevance,omitempty"`
	DedupKey          string `json:"dedupKey,omitempty"`
	SourceLevel       string `json:"sourceLevel,omitempty"`
	FactStatus        string `json:"factStatus,omitempty"`
	BodyRead          bool   `json:"bodyRead,omitempty"`
	MergedSourceCount int    `json:"mergedSourceCount,omitempty"`
}

type AnalysisSnapshot struct {
	ID              string          `json:"id"`
	AssetID         string          `json:"assetId"`
	TradingDay      string          `json:"tradingDay"`
	Score           *float64        `json:"score"`
	CoveragePercent float64         `json:"coveragePercent"`
	Trend           string          `json:"trend"`
	ScoringVersion  string          `json:"scoringVersion"`
	Source          string          `json:"source"`
	CreatedAt       string          `json:"createdAt"`
	Payload         json.RawMessage `json:"payload"`
}

type AlertRule struct {
	ID        string  `json:"id"`
	AssetID   string  `json:"assetId"`
	RuleType  string  `json:"ruleType"`
	Threshold float64 `json:"threshold"`
	Enabled   bool    `json:"enabled"`
}

type Task struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Schedule  string `json:"schedule"`
	Channel   string `json:"channel"`
	NextRunAt string `json:"nextRunAt,omitempty"`
}

type TaskRun struct {
	ID            string `json:"id"`
	TaskID        string `json:"taskId"`
	TaskName      string `json:"taskName,omitempty"`
	Scope         string `json:"scope,omitempty"`
	Status        string `json:"status"`
	StartedAt     string `json:"startedAt"`
	FinishedAt    string `json:"finishedAt,omitempty"`
	Message       string `json:"message"`
	DurationMS    int64  `json:"durationMs"`
	Source        string `json:"source,omitempty"`
	SuccessCount  int    `json:"successCount"`
	FailureCount  int    `json:"failureCount"`
	FailedCount   int    `json:"failedCount"`
	FailureReason string `json:"failureReason,omitempty"`
}

type TradingSession struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type RealtimeRefreshConfig struct {
	Enabled                  bool             `json:"enabled"`
	Scope                    string           `json:"scope"`
	IntervalSeconds          int              `json:"intervalSeconds"`
	TradingHours             string           `json:"tradingHours"`
	TradingSessions          []TradingSession `json:"tradingSessions,omitempty"`
	DataSources              []string         `json:"dataSources"`
	SourcePriority           []string         `json:"sourcePriority"`
	RetryTimes               int              `json:"retryTimes"`
	CacheTtlSeconds          int              `json:"cacheTtlSeconds"`
	TradingDayOnly           bool             `json:"tradingDayOnly"`
	RefreshOnTradingDaysOnly bool             `json:"refreshOnTradingDaysOnly"`
	AlertOnRisk              bool             `json:"alertOnRisk"`
	UpdatedAt                string           `json:"updatedAt"`
	Disclaimer               string           `json:"disclaimer"`
}

type RefreshStatus struct {
	Enabled          bool     `json:"enabled"`
	Running          bool     `json:"running"`
	Mode             string   `json:"mode"`
	Scope            string   `json:"scope"`
	LastRunAt        string   `json:"lastRunAt"`
	NextRunAt        string   `json:"nextRunAt"`
	RefreshedAssets  int      `json:"refreshedAssets"`
	FailedAssets     int      `json:"failedAssets"`
	Source           string   `json:"source"`
	Cached           bool     `json:"cached"`
	Message          string   `json:"message"`
	InTradingSession bool     `json:"inTradingSession"`
	SourcePriority   []string `json:"sourcePriority"`
	Disclaimer       string   `json:"disclaimer"`
}

type TaskLogQuery struct {
	Page     int
	PageSize int
	TaskID   string
	Status   string
}

type TaskLogPage struct {
	Rows     []TaskRun `json:"rows"`
	Total    int       `json:"total"`
	Page     int       `json:"page"`
	PageSize int       `json:"pageSize"`
}

type HoldingRiskAlert struct {
	ID            string   `json:"id"`
	Asset         Asset    `json:"asset"`
	Level         string   `json:"level"`
	Action        string   `json:"action"`
	Price         float64  `json:"price"`
	ChangePercent float64  `json:"changePercent"`
	Anomaly       string   `json:"anomaly"`
	Basis         []string `json:"basis"`
	Trigger       string   `json:"trigger"`
	Invalidation  string   `json:"invalidation"`
	UpdatedAt     string   `json:"updatedAt"`
}

type HotRecommendation struct {
	ID            string   `json:"id"`
	Rank          int      `json:"rank"`
	Asset         Asset    `json:"asset"`
	HeatScore     float64  `json:"heatScore"`
	ChangePercent float64  `json:"changePercent"`
	MoneyFlow     float64  `json:"moneyFlow"`
	Reason        string   `json:"reason"`
	Risk          string   `json:"risk"`
	Action        string   `json:"action"`
	Tags          []string `json:"tags"`
}

type HoldingResearchSummary struct {
	Symbol    string   `json:"symbol"`
	Name      string   `json:"name"`
	Industry  string   `json:"industry"`
	Action    string   `json:"action"`
	Summary   string   `json:"summary"`
	KeyPoints []string `json:"keyPoints"`
}

type IndustryBrief struct {
	Industry        string   `json:"industry"`
	Signal          string   `json:"signal"`
	Direction       string   `json:"direction"`
	Summary         string   `json:"summary"`
	Risk            string   `json:"risk"`
	ChangePercent   float64  `json:"changePercent"`
	Inflow          float64  `json:"inflow"`
	InflowPercent   float64  `json:"inflowPercent"`
	Strength        int      `json:"strength"`
	LeaderName      string   `json:"leaderName,omitempty"`
	LeaderCode      string   `json:"leaderCode,omitempty"`
	RelatedHoldings []string `json:"relatedHoldings"`
}

type ResearchCandidate struct {
	Rank          int      `json:"rank"`
	Asset         Asset    `json:"asset"`
	Score         float64  `json:"score"`
	Action        string   `json:"action"`
	Reason        string   `json:"reason"`
	Risk          string   `json:"risk"`
	Industry      string   `json:"industry"`
	ChangePercent float64  `json:"changePercent"`
	Tags          []string `json:"tags"`
	Source        string   `json:"source"`
}

type DailyResearchPublish struct {
	AsOf             string                   `json:"asOf"`
	PublishTime      string                   `json:"publishTime"`
	NextRun          string                   `json:"nextRun"`
	Status           string                   `json:"status"`
	APIEndpoint      string                   `json:"apiEndpoint"`
	Source           string                   `json:"source"`
	TradingDay       string                   `json:"tradingDay"`
	MarketSummary    string                   `json:"marketSummary"`
	HoldingSummaries []HoldingResearchSummary `json:"holdingSummaries"`
	IndustryBriefs   []IndustryBrief          `json:"industryBriefs"`
	StockCandidates  []ResearchCandidate      `json:"stockCandidates"`
	Disclaimer       string                   `json:"disclaimer"`
}

type ImportKind string

const (
	ImportKindPositions        ImportKind = "positions"
	ImportKindTransactions     ImportKind = "transactions"
	ImportKindCorporateActions ImportKind = "corporate_actions"
)

type ImportRequest struct {
	Kind          ImportKind          `json:"kind"`
	SourceName    string              `json:"sourceName,omitempty"`
	Rows          []map[string]string `json:"rows"`
	ClearDemoData bool                `json:"clearDemoData,omitempty"`
	CreateBackup  bool                `json:"createBackup,omitempty"`
}

type ImportIssue struct {
	Row     int    `json:"row"`
	Field   string `json:"field"`
	Message string `json:"message"`
	Value   string `json:"value,omitempty"`
}

type ImportPreview struct {
	Kind      ImportKind    `json:"kind"`
	Total     int           `json:"total"`
	Valid     int           `json:"valid"`
	Invalid   int           `json:"invalid"`
	Columns   []string      `json:"columns"`
	Sample    []ImportRow   `json:"sample"`
	Errors    []ImportIssue `json:"errors"`
	Ready     bool          `json:"ready"`
	UpdatedAt string        `json:"updatedAt"`
}

type ImportRow struct {
	Row             int              `json:"row"`
	Asset           Asset            `json:"asset"`
	Position        *Position        `json:"position,omitempty"`
	Transaction     *Transaction     `json:"transaction,omitempty"`
	CorporateAction *CorporateAction `json:"corporateAction,omitempty"`
}

type ImportResult struct {
	ImportID        string        `json:"importId,omitempty"`
	Kind            ImportKind    `json:"kind"`
	Total           int           `json:"total"`
	Imported        int           `json:"imported"`
	Skipped         int           `json:"skipped"`
	Errors          []ImportIssue `json:"errors"`
	Backup          *BackupResult `json:"backup,omitempty"`
	DemoDataCleared bool          `json:"demoDataCleared"`
}

type ReconciliationRequest struct {
	SourceName string              `json:"sourceName,omitempty"`
	Rows       []map[string]string `json:"rows"`
}

type BrokerStatementEntry struct {
	Row         int         `json:"row"`
	Asset       Asset       `json:"asset"`
	Transaction Transaction `json:"transaction"`
}

type ReconciliationRecord struct {
	Status      string                `json:"status"`
	Broker      *BrokerStatementEntry `json:"broker,omitempty"`
	Local       *Transaction          `json:"local,omitempty"`
	Differences []string              `json:"differences,omitempty"`
}

type ReconciliationReport struct {
	SourceName    string                 `json:"sourceName,omitempty"`
	Total         int                    `json:"total"`
	Valid         int                    `json:"valid"`
	Matched       int                    `json:"matched"`
	MissingLocal  int                    `json:"missingLocal"`
	MissingBroker int                    `json:"missingBroker"`
	Differences   int                    `json:"differences"`
	Errors        []ImportIssue          `json:"errors"`
	Records       []ReconciliationRecord `json:"records"`
	UpdatedAt     string                 `json:"updatedAt"`
}

type BackupResult struct {
	Path      string `json:"path"`
	CreatedAt string `json:"createdAt"`
	SizeBytes int64  `json:"sizeBytes"`
}

type PortfolioClearResult struct {
	DeletedPositions        int          `json:"deletedPositions"`
	DeletedAccountPositions int          `json:"deletedAccountPositions"`
	HistoryPreserved        bool         `json:"historyPreserved"`
	ClearedAt               string       `json:"clearedAt"`
	Backup                  BackupResult `json:"backup"`
}

type DemoDataClearRequest struct {
	CreateBackup bool `json:"createBackup"`
}

type DemoDataClearResult struct {
	DeletedAssets       int           `json:"deletedAssets"`
	DeletedPositions    int           `json:"deletedPositions"`
	DeletedTransactions int           `json:"deletedTransactions"`
	Backup              *BackupResult `json:"backup,omitempty"`
}

type sidecarEnvelope struct {
	Data  json.RawMessage `json:"data,omitempty"`
	Error *APIError       `json:"error,omitempty"`
}

type eastMoneyKLineResponse struct {
	Data *struct {
		KLines []string `json:"klines"`
	} `json:"data"`
}

type eastMoneyStockResponse struct {
	Data map[string]any `json:"data"`
}

func New(cfg Config) (*App, error) {
	if cfg.DBPath == "" {
		cfg.DBPath = ".local/app.db"
	}
	if cfg.MigrationsDir == "" {
		cfg.MigrationsDir = "migrations"
	}
	if cfg.Python == "" {
		cfg.Python = "python3"
	}
	if cfg.SidecarPath == "" {
		cfg.SidecarPath = "analysis/sidecar.py"
	}
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", cfg.DBPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	app := &App{db: db, cfg: cfg, client: &http.Client{Timeout: 5 * time.Second}}
	if err := app.initDB(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := app.restartRealtimeScheduler(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return app, nil
}

func (a *App) Close() error {
	a.stopRealtimeScheduler()
	if a.db == nil {
		return nil
	}
	return a.db.Close()
}

func (a *App) initDB() error {
	if _, err := a.db.Exec(`PRAGMA foreign_keys=ON; PRAGMA journal_mode=WAL; CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL);`); err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(a.cfg.MigrationsDir, "*.sql"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, file := range files {
		version := filepath.Base(file)
		var exists int
		if err := a.db.QueryRow(`SELECT COUNT(1) FROM schema_migrations WHERE version=?`, version).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		sqlBytes, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		tx, err := a.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(sqlBytes)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", version, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, version, nowString()); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return a.seed()
}

func (a *App) seed() error {
	if err := a.seedBaseData(); err != nil {
		return err
	}
	if a.cfg.DisableDemoSeed {
		return nil
	}
	cleared, err := a.demoDataCleared()
	if err != nil {
		return err
	}
	if cleared {
		return nil
	}
	assets := []Asset{
		{ID: "600519.SH", Code: "600519", Name: "贵州茅台", Market: "A股", Exchange: "SH", Industry: "白酒", Pinyin: "gzmj"},
		{ID: "300750.SZ", Code: "300750", Name: "宁德时代", Market: "A股", Exchange: "SZ", Industry: "电池", Pinyin: "ndsd"},
		{ID: "00700.HK", Code: "00700", Name: "腾讯控股", Market: "港股", Exchange: "HK", Industry: "互联网", Pinyin: "txkg"},
		{ID: "AAPL.US", Code: "AAPL", Name: "Apple", Market: "美股", Exchange: "NASDAQ", Industry: "消费电子", Pinyin: "apple"},
		{ID: "510300.SH", Code: "510300", Name: "沪深300ETF", Market: "ETF", Exchange: "SH", Industry: "宽基ETF", Pinyin: "hs300etf"},
		{ID: "000001.SZ", Code: "000001", Name: "平安银行", Market: "A股", Exchange: "SZ", Industry: "银行", Pinyin: "payh"},
	}
	for _, asset := range assets {
		if _, err := a.db.Exec(`INSERT OR IGNORE INTO assets(id, code, name, market, exchange, industry, pinyin) VALUES(?,?,?,?,?,?,?)`, asset.ID, asset.Code, asset.Name, asset.Market, asset.Exchange, asset.Industry, asset.Pinyin); err != nil {
			return err
		}
	}
	groups := []WatchlistGroup{{ID: "all", Name: "全部"}, {ID: "focus", Name: "关注"}, {ID: "holding", Name: "持仓"}, {ID: "short", Name: "短线观察"}, {ID: "long", Name: "长线观察"}}
	for i, group := range groups {
		if _, err := a.db.Exec(`INSERT OR IGNORE INTO watchlist_groups(id, name, sort_order) VALUES(?,?,?)`, group.ID, group.Name, i); err != nil {
			return err
		}
	}
	watchItems := []WatchlistItem{
		{AssetID: "600519.SH", GroupID: "long", Alarm: "跌破 1420 提醒"},
		{AssetID: "300750.SZ", GroupID: "holding", Alarm: "涨跌超过 4%"},
		{AssetID: "00700.HK", GroupID: "focus", Alarm: "突破 420 提醒"},
		{AssetID: "AAPL.US", GroupID: "focus", Alarm: "回踩 210 提醒"},
		{AssetID: "510300.SH", GroupID: "holding", Alarm: "偏离成本 3%"},
		{AssetID: "000001.SZ", GroupID: "short", Alarm: "放量异动"},
	}
	for _, item := range watchItems {
		if _, err := a.db.Exec(`INSERT OR IGNORE INTO watchlist_items(asset_id, group_id, alarm) VALUES(?,?,?)`, item.AssetID, item.GroupID, item.Alarm); err != nil {
			return err
		}
	}
	positions := []Position{
		{AssetID: "300750.SZ", Quantity: 300, Cost: 198.5, Account: "长线账户", StopLoss: 188, TakeProfit: 235},
		{AssetID: "510300.SH", Quantity: 12000, Cost: 4.06, Account: "指数账户", StopLoss: 3.88, TakeProfit: 4.55},
		{AssetID: "000001.SZ", Quantity: 2000, Cost: 12.96, Account: "观察账户", StopLoss: 12.2, TakeProfit: 14.2},
	}
	for _, position := range positions {
		if _, err := a.db.Exec(`INSERT OR IGNORE INTO positions(asset_id, quantity, cost, account, stop_loss, take_profit) VALUES(?,?,?,?,?,?)`, position.AssetID, position.Quantity, position.Cost, position.Account, position.StopLoss, position.TakeProfit); err != nil {
			return err
		}
		if _, err := a.db.Exec(`INSERT OR IGNORE INTO account_positions(asset_id, account, quantity, cost, stop_loss, take_profit) VALUES(?,?,?,?,?,?)`, position.AssetID, defaultString(position.Account, "默认账户"), position.Quantity, position.Cost, position.StopLoss, position.TakeProfit); err != nil {
			return err
		}
	}
	transactions := []Transaction{
		{ID: "T-001", AssetID: "300750.SZ", Side: "buy", Date: "2026-04-18", Price: 196.4, Quantity: 200, Fee: 5.2},
		{ID: "T-002", AssetID: "300750.SZ", Side: "buy", Date: "2026-05-21", Price: 202.7, Quantity: 100, Fee: 3.2},
		{ID: "T-003", AssetID: "510300.SH", Side: "buy", Date: "2026-03-15", Price: 3.98, Quantity: 8000, Fee: 2.5},
		{ID: "T-004", AssetID: "510300.SH", Side: "buy", Date: "2026-06-05", Price: 4.22, Quantity: 4000, Fee: 1.8},
		{ID: "T-005", AssetID: "000001.SZ", Side: "buy", Date: "2026-06-28", Price: 12.96, Quantity: 2000, Fee: 4.1},
	}
	for _, transaction := range transactions {
		if _, err := a.db.Exec(`INSERT OR IGNORE INTO transactions(id, asset_id, side, trade_date, price, quantity, fee) VALUES(?,?,?,?,?,?,?)`, transaction.ID, transaction.AssetID, transaction.Side, transaction.Date, transaction.Price, transaction.Quantity, transaction.Fee); err != nil {
			return err
		}
	}
	research := []ResearchItem{
		{ID: "R-300750-1", AssetID: "300750.SZ", Type: "公告", Title: "海外产能项目进度更新", Summary: "公告显示海外客户认证稳步推进，但汇率与产能爬坡仍需跟踪。", Impact: "中性偏利好", URL: "#", Source: "seed"},
		{ID: "R-300750-2", AssetID: "300750.SZ", Type: "新闻", Title: "动力电池装机量环比改善", Summary: "行业数据显示头部厂商份额保持稳定，价格压力较前期缓和。", Impact: "利好", URL: "#", Source: "seed"},
		{ID: "R-600519-1", AssetID: "600519.SH", Type: "财务", Title: "高端白酒动销节奏观察", Summary: "渠道库存仍是关键变量，批价稳定性决定估值修复弹性。", Impact: "中性", URL: "#", Source: "seed"},
		{ID: "R-00700-1", AssetID: "00700.HK", Type: "新闻", Title: "游戏与广告业务保持韧性", Summary: "市场关注新品上线节奏与广告库存变现效率。", Impact: "偏利好", URL: "#", Source: "seed"},
	}
	for _, item := range research {
		if _, err := a.db.Exec(`INSERT OR IGNORE INTO research_items(id, asset_id, type, title, summary, impact, url, source) VALUES(?,?,?,?,?,?,?,?)`, item.ID, item.AssetID, item.Type, item.Title, item.Summary, item.Impact, item.URL, item.Source); err != nil {
			return err
		}
	}
	tasks := []Task{
		{ID: "task-close", Name: "每日收盘分析", Type: "AI 日报", Status: "idle", Schedule: "交易日 15:30", Channel: "本地通知"},
		{ID: "task-risk", Name: "持仓风险扫描", Type: "风险", Status: "idle", Schedule: "交易日 14:45", Channel: "本地日志"},
		{ID: "task-analysis-evidence", Name: "跟踪标的证据同步", Type: "研究数据", Status: "idle", Schedule: "按需 / 手动", Channel: "本地 SQLite"},
		{ID: "task-alert", Name: "价格预警", Type: "预警", Status: "idle", Schedule: "实时", Channel: "本地日志"},
		{ID: "task-health", Name: "数据源健康检查", Type: "诊断", Status: "done", Schedule: "每天 09:00", Channel: "本地日志"},
	}
	for _, task := range tasks {
		if _, err := a.db.Exec(`INSERT OR IGNORE INTO tasks(id, name, type, status, schedule, channel, next_run_at) VALUES(?,?,?,?,?,?,?)`, task.ID, task.Name, task.Type, task.Status, task.Schedule, task.Channel, task.NextRunAt); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) seedBaseData() error {
	groups := []WatchlistGroup{{ID: "all", Name: "全部"}, {ID: "focus", Name: "关注"}, {ID: "holding", Name: "持仓"}, {ID: "short", Name: "短线观察"}, {ID: "long", Name: "长线观察"}}
	for i, group := range groups {
		if _, err := a.db.Exec(`INSERT OR IGNORE INTO watchlist_groups(id, name, sort_order) VALUES(?,?,?)`, group.ID, group.Name, i); err != nil {
			return err
		}
	}
	tasks := []Task{
		{ID: "task-close", Name: "每日收盘分析", Type: "AI 日报", Status: "idle", Schedule: "交易日 15:30", Channel: "本地通知"},
		{ID: "task-risk", Name: "持仓风险扫描", Type: "风险", Status: "idle", Schedule: "交易日 14:45", Channel: "本地日志"},
		{ID: "task-analysis-evidence", Name: "跟踪标的证据同步", Type: "研究数据", Status: "idle", Schedule: "按需 / 手动", Channel: "本地 SQLite"},
		{ID: "task-alert", Name: "价格预警", Type: "预警", Status: "idle", Schedule: "实时", Channel: "本地日志"},
		{ID: "task-health", Name: "数据源健康检查", Type: "诊断", Status: "idle", Schedule: "每天 09:00", Channel: "本地日志"},
	}
	for _, task := range tasks {
		if _, err := a.db.Exec(`INSERT OR IGNORE INTO tasks(id, name, type, status, schedule, channel, next_run_at) VALUES(?,?,?,?,?,?,?)`, task.ID, task.Name, task.Type, task.Status, task.Schedule, task.Channel, task.NextRunAt); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) Router() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", a.handleHealth)
	mux.HandleFunc("/api/assets/search", a.handleSearchAssets)
	mux.HandleFunc("/api/watchlists", a.handleWatchlists)
	mux.HandleFunc("/api/watchlists/items", a.handleWatchlistItem)
	mux.HandleFunc("/api/portfolio", a.handlePortfolio)
	mux.HandleFunc("/api/positions", a.handlePosition)
	mux.HandleFunc("/api/positions/clear", a.handleClearPositions)
	mux.HandleFunc("/api/positions/import", a.handleImportPositions)
	mux.HandleFunc("/api/imports/preview", a.handleImportPreview)
	mux.HandleFunc("/api/imports/commit", a.handleImportCommit)
	mux.HandleFunc("/api/reconciliation/preview", a.handleReconciliationPreview)
	mux.HandleFunc("/api/data/backups", a.handleCreateBackup)
	mux.HandleFunc("/api/data/demo/clear", a.handleClearDemoData)
	mux.HandleFunc("/api/transactions", a.handleTransactions)
	mux.HandleFunc("/api/corporate-actions", a.handleCorporateActions)
	mux.HandleFunc("/api/dividend-tax-rules", a.handleDividendTaxRules)
	mux.HandleFunc("/api/ai-provider/config", a.handleAIProviderConfig)
	mux.HandleFunc("/api/ai-provider/test", a.handleAIProviderTest)
	mux.HandleFunc("/api/data-sources", a.handleDataSources)
	mux.HandleFunc("/api/data-sources/test", a.handleDataSourceTest)
	mux.HandleFunc("/api/mcp/providers", a.handleMCPProviders)
	mux.HandleFunc("/api/mcp/oauth/start", a.handleMCPOAuthStart)
	mux.HandleFunc("/api/mcp/oauth/callback", a.handleMCPOAuthCallback)
	mux.HandleFunc("/api/mcp/test", a.handleMCPTest)
	mux.HandleFunc("/api/mcp/disconnect", a.handleMCPDisconnect)
	mux.HandleFunc("/api/mcp/query", a.handleMCPQuery)
	mux.HandleFunc("/api/mcp/facts", a.handleMCPFacts)
	mux.HandleFunc("/api/account-transfers", a.handleAccountTransfers)
	mux.HandleFunc("/api/market/snapshot", a.handleMarketSnapshot)
	mux.HandleFunc("/api/market/snapshot/refresh", a.handleRefreshMarketSnapshot)
	mux.HandleFunc("/api/quotes", a.handleQuote)
	mux.HandleFunc("/api/quotes/batch", a.handleBatchQuotes)
	mux.HandleFunc("/api/klines", a.handleKLines)
	mux.HandleFunc("/api/market/catalog/sync", a.handleMarketCatalogSync)
	mux.HandleFunc("/api/indicators", a.handleIndicators)
	mux.HandleFunc("/api/signals", a.handleSignals)
	mux.HandleFunc("/api/backtests", a.handleBacktest)
	mux.HandleFunc("/api/analysis/evidence", a.handleStockEvidence)
	mux.HandleFunc("/api/analysis/snapshots", a.handleAnalysisSnapshots)
	mux.HandleFunc("/api/reports/stock", a.handleAnalyzeStock)
	mux.HandleFunc("/api/reports/portfolio", a.handleAnalyzePortfolio)
	mux.HandleFunc("/api/research", a.handleResearch)
	mux.HandleFunc("/api/research/daily", a.handleDailyResearch)
	mux.HandleFunc("/api/alerts", a.handleAlertRule)
	mux.HandleFunc("/api/tasks", a.handleTasks)
	mux.HandleFunc("/api/tasks/run", a.handleRunTask)
	mux.HandleFunc("/api/reports/export", a.handleExportReport)
	mux.HandleFunc("/api/holding-risk-alerts", a.handleHoldingRiskAlerts)
	mux.HandleFunc("/api/hot-recommendations", a.handleHotRecommendations)
	mux.HandleFunc("/api/realtime-refresh/config", a.handleRealtimeRefreshConfig)
	mux.HandleFunc("/api/realtime-refresh/status", a.handleRefreshStatus)
	mux.HandleFunc("/api/realtime-refresh/run", a.handleRunRefreshNow)
	mux.HandleFunc("/api/task-logs", a.handleTaskLogs)
	if strings.TrimSpace(a.cfg.FrontendDir) != "" {
		mux.Handle("/", frontendHandler(a.cfg.FrontendDir))
	}
	return cors(mux)
}

func frontendHandler(directory string) http.Handler {
	files := http.FileServer(http.Dir(directory))
	index := filepath.Join(directory, "index.html")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested := filepath.Join(directory, filepath.Clean(r.URL.Path))
		if info, err := os.Stat(requested); err == nil && !info.IsDir() {
			files.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, index)
	})
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]any{"ok": true, "db": a.cfg.DBPath, "sidecar": a.cfg.SidecarPath, "disclaimer": disclaimer})
}

func (a *App) handleSearchAssets(w http.ResponseWriter, r *http.Request) {
	assets, err := a.SearchAssets(r.URL.Query().Get("keyword"), r.URL.Query().Get("market"))
	writeResult(w, assets, err)
}

func (a *App) handleWatchlists(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	groups, err := a.GetWatchlists()
	writeResult(w, groups, err)
}

func (a *App) handleWatchlistItem(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var item WatchlistItem
		if err := decodeJSON(r, &item); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid watchlist item", err.Error(), false)
			return
		}
		saved, err := a.SaveWatchlistItem(item.AssetID, item.GroupID)
		writeResult(w, saved, err)
	case http.MethodDelete:
		ok, err := a.RemoveWatchlistItem(r.URL.Query().Get("assetId"))
		writeResult(w, ok, err)
	default:
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
	}
}

func (a *App) handlePortfolio(w http.ResponseWriter, r *http.Request) {
	portfolio, err := a.GetPortfolio()
	writeResult(w, portfolio, err)
}

func (a *App) handlePosition(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var position Position
		if err := decodeJSON(r, &position); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid position", err.Error(), false)
			return
		}
		saved, err := a.SavePosition(position)
		writeResult(w, saved, err)
	case http.MethodDelete:
		removed, err := a.RemovePosition(r.URL.Query().Get("assetId"))
		writeResult(w, removed, err)
	default:
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
	}
}

func (a *App) handleClearPositions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	result, err := a.ClearPortfolioPositions()
	writeResult(w, result, err)
}

func (a *App) handleTransactions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.GetTransactions(r.URL.Query().Get("assetId"))
		writeResult(w, rows, err)
	case http.MethodPost:
		var transaction Transaction
		if err := decodeJSON(r, &transaction); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid transaction", err.Error(), false)
			return
		}
		saved, err := a.SaveTransaction(transaction)
		writeResult(w, saved, err)
	case http.MethodPut:
		var transaction Transaction
		if err := decodeJSON(r, &transaction); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid transaction", err.Error(), false)
			return
		}
		saved, err := a.UpdateTransaction(transaction)
		writeResult(w, saved, err)
	case http.MethodDelete:
		removed, err := a.RemoveTransaction(r.URL.Query().Get("id"))
		writeResult(w, removed, err)
	default:
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
	}
}

func (a *App) handleCorporateActions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		actions, err := a.GetCorporateActions(r.URL.Query().Get("assetId"))
		writeResult(w, actions, err)
	case http.MethodPost:
		var action CorporateAction
		if err := decodeJSON(r, &action); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid corporate action", err.Error(), false)
			return
		}
		saved, err := a.SaveCorporateAction(action)
		writeResult(w, saved, err)
	case http.MethodPut:
		var action CorporateAction
		if err := decodeJSON(r, &action); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid corporate action", err.Error(), false)
			return
		}
		saved, err := a.UpdateCorporateAction(action)
		writeResult(w, saved, err)
	case http.MethodDelete:
		removed, err := a.RemoveCorporateAction(r.URL.Query().Get("id"))
		writeResult(w, removed, err)
	default:
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
	}
}

func (a *App) handleDividendTaxRules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rules, err := a.GetDividendTaxRules()
		writeResult(w, rules, err)
	case http.MethodPost, http.MethodPut:
		var rule DividendTaxRule
		if err := decodeJSON(r, &rule); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid dividend tax rule", err.Error(), false)
			return
		}
		saved, err := a.SaveDividendTaxRule(rule)
		writeResult(w, saved, err)
	case http.MethodDelete:
		removed, err := a.RemoveDividendTaxRule(r.URL.Query().Get("id"))
		writeResult(w, removed, err)
	default:
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
	}
}

func (a *App) handleAIProviderConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		config, err := a.GetAIProviderConfig()
		writeResult(w, config, err)
	case http.MethodPost:
		var config AIProviderConfig
		if err := decodeJSON(r, &config); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid AI provider config", err.Error(), false)
			return
		}
		saved, err := a.SaveAIProviderConfig(config)
		writeResult(w, saved, err)
	default:
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
	}
}

func (a *App) handleAIProviderTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	result, err := a.TestAIProvider()
	writeResult(w, result, err)
}

func (a *App) handleDataSources(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		configs, err := a.GetDataSourceConfigs()
		writeResult(w, configs, err)
	case http.MethodPut:
		var configs []DataSourceConfig
		if err := decodeJSON(r, &configs); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid data source configs", err.Error(), false)
			return
		}
		saved, err := a.SaveDataSourceConfigs(configs)
		writeResult(w, saved, err)
	default:
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
	}
}

func (a *App) handleDataSourceTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	var payload struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid data source test request", err.Error(), false)
		return
	}
	result, err := a.TestDataSource(payload.ID)
	writeResult(w, result, err)
}

func (a *App) handleAccountTransfers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		transfers, err := a.GetAccountTransfers(r.URL.Query().Get("assetId"))
		writeResult(w, transfers, err)
	case http.MethodPost:
		var transfer AccountTransfer
		if err := decodeJSON(r, &transfer); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid account transfer", err.Error(), false)
			return
		}
		saved, err := a.SaveAccountTransfer(transfer)
		writeResult(w, saved, err)
	case http.MethodPut:
		var transfer AccountTransfer
		if err := decodeJSON(r, &transfer); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid account transfer", err.Error(), false)
			return
		}
		saved, err := a.UpdateAccountTransfer(transfer)
		writeResult(w, saved, err)
	case http.MethodDelete:
		removed, err := a.RemoveAccountTransfer(r.URL.Query().Get("id"))
		writeResult(w, removed, err)
	default:
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
	}
}

func (a *App) handleImportPositions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	var request ImportRequest
	if err := decodeJSON(r, &request); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid import request", err.Error(), false)
		return
	}
	if request.Kind == "" {
		request.Kind = ImportKindPositions
	}
	result, err := a.CommitImport(request)
	writeResult(w, result, err)
}

func (a *App) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	var request ImportRequest
	if err := decodeJSON(r, &request); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid import request", err.Error(), false)
		return
	}
	preview, err := a.PreviewImport(request)
	writeResult(w, preview, err)
}

func (a *App) handleImportCommit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	var request ImportRequest
	if err := decodeJSON(r, &request); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid import request", err.Error(), false)
		return
	}
	result, err := a.CommitImport(request)
	writeResult(w, result, err)
}

func (a *App) handleReconciliationPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	var request ReconciliationRequest
	if err := decodeJSON(r, &request); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid reconciliation request", err.Error(), false)
		return
	}
	report, err := a.PreviewBrokerReconciliation(request)
	writeResult(w, report, err)
}

func (a *App) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	backup, err := a.CreateDatabaseBackup()
	writeResult(w, backup, err)
}

func (a *App) handleClearDemoData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	request := DemoDataClearRequest{CreateBackup: true}
	if r.Body != nil {
		if err := decodeJSON(r, &request); err != nil && !errors.Is(err, io.EOF) {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid clear request", err.Error(), false)
			return
		}
	}
	result, err := a.ClearDemoData(request.CreateBackup)
	writeResult(w, result, err)
}

func (a *App) handleMarketSnapshot(w http.ResponseWriter, r *http.Request) {
	snapshot, err := a.GetMarketSnapshot(defaultString(r.URL.Query().Get("market"), "A股"))
	writeResult(w, snapshot, err)
}

func (a *App) handleRefreshMarketSnapshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	var payload struct {
		Market string `json:"market"`
	}
	if err := decodeJSON(r, &payload); err != nil && !errors.Is(err, io.EOF) {
		writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid market refresh request", err.Error(), false)
		return
	}
	snapshot, err := a.RefreshMarketSnapshot(defaultString(payload.Market, "A股"))
	writeResult(w, snapshot, err)
}

func (a *App) handleQuote(w http.ResponseWriter, r *http.Request) {
	asset, err := a.assetByID(r.URL.Query().Get("assetId"))
	if err != nil {
		writeResult(w, Quote{}, err)
		return
	}
	quote, err := a.GetQuote(asset)
	writeResult(w, quote, err)
}

func (a *App) handleBatchQuotes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	var payload struct {
		AssetIDs []string `json:"assetIds"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid quote batch request", err.Error(), false)
		return
	}
	result, err := a.GetQuotes(payload.AssetIDs)
	writeResult(w, result, err)
}

func (a *App) handleMarketCatalogSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
		return
	}
	result, err := a.SyncMarketCatalog(context.Background())
	writeResult(w, result, err)
}

func (a *App) handleKLines(w http.ResponseWriter, r *http.Request) {
	klines, err := a.GetKLines(r.URL.Query().Get("assetId"), defaultString(r.URL.Query().Get("period"), "日线"), r.URL.Query().Get("start"), r.URL.Query().Get("end"))
	writeResult(w, klines, err)
}

func (a *App) handleIndicators(w http.ResponseWriter, r *http.Request) {
	assetID := r.URL.Query().Get("assetId")
	period := defaultString(r.URL.Query().Get("period"), "日线")
	indicators := splitList(r.URL.Query().Get("indicators"))
	values, err := a.GetIndicators(assetID, period, indicators)
	writeResult(w, values, err)
}

func (a *App) handleSignals(w http.ResponseWriter, r *http.Request) {
	signals, err := a.GetSignals(r.URL.Query().Get("assetId"), defaultString(r.URL.Query().Get("period"), "日线"))
	writeResult(w, signals, err)
}

func (a *App) handleBacktest(w http.ResponseWriter, r *http.Request) {
	var cfg map[string]any
	if r.Method == http.MethodPost {
		_ = decodeJSON(r, &cfg)
	} else {
		cfg = map[string]any{"assetId": r.URL.Query().Get("assetId"), "strategy": defaultString(r.URL.Query().Get("strategy"), "ma-cross")}
	}
	result, err := a.RunBacktest(cfg)
	writeResult(w, result, err)
}

func (a *App) handleAnalyzeStock(w http.ResponseWriter, r *http.Request) {
	report, err := a.AnalyzeStock(r.URL.Query().Get("assetId"))
	writeResult(w, report, err)
}

func (a *App) handleStockEvidence(w http.ResponseWriter, r *http.Request) {
	evidence, err := a.GetStockEvidence(r.URL.Query().Get("assetId"), r.URL.Query().Get("refresh") == "1")
	writeResult(w, evidence, err)
}

func (a *App) handleAnalysisSnapshots(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	snapshots, err := a.GetAnalysisSnapshots(r.URL.Query().Get("assetId"), limit)
	writeResult(w, snapshots, err)
}

func (a *App) handleAnalyzePortfolio(w http.ResponseWriter, r *http.Request) {
	report, err := a.AnalyzePortfolio()
	writeResult(w, report, err)
}

func (a *App) handleResearch(w http.ResponseWriter, r *http.Request) {
	items, err := a.GetResearchItems(r.URL.Query().Get("assetId"))
	writeResult(w, items, err)
}

func (a *App) handleDailyResearch(w http.ResponseWriter, r *http.Request) {
	report, err := a.GetDailyResearchPublish(defaultString(r.URL.Query().Get("market"), "A股"))
	writeResult(w, report, err)
}

func (a *App) handleAlertRule(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rules, err := a.GetAlertRules(r.URL.Query().Get("assetId"))
		writeResult(w, rules, err)
	case http.MethodPost:
		var rule AlertRule
		if err := decodeJSON(r, &rule); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid alert rule", err.Error(), false)
			return
		}
		saved, err := a.CreateAlertRule(rule)
		writeResult(w, saved, err)
	case http.MethodDelete:
		removed, err := a.RemoveAlertRule(r.URL.Query().Get("id"))
		writeResult(w, removed, err)
	default:
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
	}
}

func (a *App) handleTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := a.GetTasks()
	writeResult(w, tasks, err)
}

func (a *App) handleRunTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.URL.Query().Get("taskId")
	if taskID == "" && r.Method == http.MethodPost {
		var payload struct {
			TaskID string `json:"taskId"`
		}
		_ = decodeJSON(r, &payload)
		taskID = payload.TaskID
	}
	run, err := a.RunTask(taskID)
	writeResult(w, run, err)
}

func (a *App) handleExportReport(w http.ResponseWriter, r *http.Request) {
	result, err := a.ExportReport(r.URL.Query().Get("assetId"), defaultString(r.URL.Query().Get("format"), "markdown"))
	writeResult(w, result, err)
}

func (a *App) handleHoldingRiskAlerts(w http.ResponseWriter, r *http.Request) {
	alerts, err := a.GetHoldingRiskAlerts()
	writeResult(w, alerts, err)
}

func (a *App) handleHotRecommendations(w http.ResponseWriter, r *http.Request) {
	recommendations, err := a.GetHotRecommendations(defaultString(r.URL.Query().Get("market"), "A股"))
	writeResult(w, recommendations, err)
}

func (a *App) handleRealtimeRefreshConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		config, err := a.GetRealtimeRefreshConfig()
		writeResult(w, config, err)
	case http.MethodPost:
		var config RealtimeRefreshConfig
		if err := decodeJSON(r, &config); err != nil {
			writeHTTPError(w, http.StatusBadRequest, "validation_error", "invalid realtime refresh config", err.Error(), false)
			return
		}
		saved, err := a.SaveRealtimeRefreshConfig(config)
		writeResult(w, saved, err)
	default:
		writeHTTPError(w, http.StatusMethodNotAllowed, "method_not_allowed", "unsupported method", "", false)
	}
}

func (a *App) handleRefreshStatus(w http.ResponseWriter, r *http.Request) {
	status, err := a.GetRefreshStatus()
	writeResult(w, status, err)
}

func (a *App) handleRunRefreshNow(w http.ResponseWriter, r *http.Request) {
	scope := r.URL.Query().Get("scope")
	if scope == "" && r.Method == http.MethodPost {
		var payload struct {
			Scope string `json:"scope"`
		}
		_ = decodeJSON(r, &payload)
		scope = payload.Scope
	}
	run, err := a.RunRefreshNow(scope)
	writeResult(w, run, err)
}

func (a *App) handleTaskLogs(w http.ResponseWriter, r *http.Request) {
	query := TaskLogQuery{
		Page:     intParam(r.URL.Query().Get("page"), 1),
		PageSize: intParam(r.URL.Query().Get("pageSize"), 20),
		TaskID:   r.URL.Query().Get("taskId"),
		Status:   r.URL.Query().Get("status"),
	}
	page, err := a.GetTaskLogs(query)
	writeResult(w, page, err)
}

func (a *App) SearchAssets(keyword string, market string) ([]Asset, error) {
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	assets, err := a.searchLocalAssets(keyword, market)
	if err != nil || keyword == "" || len(assets) >= 10 || ((market == "A股" || market == "ETF") && a.marketCatalogInitialized()) {
		return assets, err
	}
	remote, remoteErr := a.searchEastMoneyAssets(context.Background(), keyword)
	if remoteErr != nil {
		if mcpAssets, mcpErr := a.searchMCPAssets(context.Background(), keyword, market); mcpErr == nil {
			remote = mcpAssets
		} else {
			return assets, nil
		}
	}
	for _, asset := range remote {
		if market != "" && asset.Market != market {
			continue
		}
		if validationErr := validateCatalogAsset(asset); validationErr != nil {
			a.recordCatalogRejection("eastmoney_search", asset, validationErr.Error())
			continue
		}
		if _, err := a.db.Exec(`INSERT INTO assets(id, code, name, market, exchange, industry, pinyin) VALUES(?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name, market=excluded.market, exchange=excluded.exchange`, asset.ID, asset.Code, asset.Name, asset.Market, asset.Exchange, asset.Industry, asset.Pinyin); err != nil {
			return nil, err
		}
		assets = appendAssetIfMissing(assets, asset)
	}
	return assets, nil
}

func (a *App) searchLocalAssets(keyword string, market string) ([]Asset, error) {
	args := []any{}
	clauses := []string{"1=1"}
	if keyword != "" {
		clauses = append(clauses, "(lower(id) LIKE ? OR lower(code) LIKE ? OR lower(name) LIKE ? OR lower(coalesce(pinyin,'')) LIKE ?)")
		like := "%" + keyword + "%"
		args = append(args, like, like, like, like)
	}
	if market != "" {
		clauses = append(clauses, "market=?")
		args = append(args, market)
	}
	limit := 6000
	if keyword != "" {
		limit = 50
	}
	args = append(args, limit)
	rows, err := a.db.Query(`SELECT id, code, name, market, exchange, coalesce(industry,''), coalesce(pinyin,'') FROM assets WHERE `+strings.Join(clauses, " AND ")+` ORDER BY market, code LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	assets := []Asset{}
	for rows.Next() {
		var asset Asset
		if err := rows.Scan(&asset.ID, &asset.Code, &asset.Name, &asset.Market, &asset.Exchange, &asset.Industry, &asset.Pinyin); err != nil {
			return nil, err
		}
		assets = append(assets, asset)
	}
	return assets, rows.Err()
}

func (a *App) marketCatalogInitialized() bool {
	var raw string
	if err := a.db.QueryRow(`SELECT value_json FROM settings WHERE key=?`, marketCatalogStatusSettingKey).Scan(&raw); err != nil {
		return false
	}
	var status struct {
		CompletedAt string `json:"completedAt"`
	}
	return json.Unmarshal([]byte(raw), &status) == nil && status.CompletedAt != ""
}

// SyncMarketCatalog is intentionally a manual/scheduled task rather than a
// search-time request. Once populated, A-share and ETF search reads SQLite.
func (a *App) SyncMarketCatalog(ctx context.Context) (MarketCatalogSyncResult, error) {
	started := time.Now()
	config, err := a.dataSourceConfig("eastmoney")
	if err != nil {
		return MarketCatalogSyncResult{}, err
	}
	if !config.Enabled {
		return MarketCatalogSyncResult{}, errors.New("EastMoney data source is disabled")
	}
	result := MarketCatalogSyncResult{Source: "eastmoney", StartedAt: started.Format(time.RFC3339)}
	cleaned, cleanErr := a.cleanInvalidMarketAssets()
	if cleanErr != nil {
		return result, cleanErr
	}
	result.Cleaned = cleaned
	catalogBaseURL := strings.TrimRight(config.BaseURL, "/")
	delayBaseURL, hasDelayFallback := eastMoneyDelayBaseURL(config.BaseURL)
	processed := 0
	// EastMoney caps this endpoint at 100 rows even when a larger pz is sent.
	// Continue by the advertised total instead of assuming the requested page size.
	for page := 1; page <= 80; page++ {
		values := url.Values{}
		values.Set("pn", strconv.Itoa(page))
		values.Set("pz", "100")
		values.Set("po", "1")
		values.Set("np", "1")
		values.Set("fltt", "2")
		values.Set("invt", "2")
		values.Set("fid", "f3")
		values.Set("fs", "m:0+t:6,m:0+t:80,m:1+t:2,m:1+t:23,m:0+t:81+s:2048")
		values.Set("fields", "f12,f13,f14,f100")
		var payload struct {
			Data *struct {
				Total int              `json:"total"`
				Diff  []map[string]any `json:"diff"`
			} `json:"data"`
		}
		endpoint := catalogBaseURL + "/api/qt/clist/get?" + values.Encode()
		fetchErr := a.getEastMoneyJSON(ctx, endpoint, &payload)
		if fetchErr != nil && hasDelayFallback && catalogBaseURL != delayBaseURL {
			payload.Data = nil
			catalogBaseURL = delayBaseURL
			result.Source = "eastmoney_catalog_delay"
			endpoint = catalogBaseURL + "/api/qt/clist/get?" + values.Encode()
			fetchErr = a.getEastMoneyJSON(ctx, endpoint, &payload)
		}
		if fetchErr != nil {
			return result, fetchErr
		}
		if payload.Data == nil || len(payload.Data.Diff) == 0 {
			break
		}
		result.Total = payload.Data.Total
		rejected, err := a.upsertCatalogPage(payload.Data.Diff)
		if err != nil {
			return result, err
		}
		processed += len(payload.Data.Diff)
		result.Rejected += rejected
		result.Upserted += len(payload.Data.Diff) - rejected
		if processed >= payload.Data.Total {
			break
		}
	}
	if result.Upserted == 0 {
		return result, errors.New("EastMoney returned no securities for catalog sync")
	}
	result.FinishedAt = time.Now().Format(time.RFC3339)
	result.Message = fmt.Sprintf("已同步 %d 条 A 股/ETF 证券主数据，拒绝 %d 条异常记录，清理 %d 条历史异常记录；后续搜索优先读取本地 SQLite。", result.Upserted, result.Rejected, result.Cleaned)
	status, _ := json.Marshal(map[string]any{"completedAt": result.FinishedAt, "source": result.Source, "count": result.Upserted})
	if _, err := a.db.Exec(`INSERT INTO settings(key, value_json, updated_at) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at`, marketCatalogStatusSettingKey, string(status), result.FinishedAt); err != nil {
		return result, err
	}
	return result, nil
}

func (a *App) upsertCatalogPage(rows []map[string]any) (int, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return 0, err
	}
	stmt, err := tx.Prepare(`INSERT INTO assets(id, code, name, market, exchange, industry, pinyin) VALUES(?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name, market=excluded.market, exchange=excluded.exchange, industry=excluded.industry`)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	defer stmt.Close()
	rejected := 0
	for _, row := range rows {
		code := strings.TrimSpace(str(row["f12"]))
		name := strings.TrimSpace(str(row["f14"]))
		if code == "" || name == "" {
			rejected++
			recordCatalogRejectionTx(tx, "eastmoney_catalog", Asset{Code: code, Name: name}, "code and name are required")
			continue
		}
		exchange := importAExchange(code)
		if exchange == "SZ" && int(number(row["f13"])) == 1 {
			exchange = "SH"
		}
		market := "A股"
		if strings.HasPrefix(code, "5") || strings.HasPrefix(code, "15") || strings.HasPrefix(code, "16") {
			market = "ETF"
		}
		asset := Asset{ID: importAssetID(code, market, exchange), Code: code, Name: name, Market: market, Exchange: exchange, Industry: str(row["f100"])}
		if validationErr := validateCatalogAsset(asset); validationErr != nil {
			rejected++
			recordCatalogRejectionTx(tx, "eastmoney_catalog", asset, validationErr.Error())
			continue
		}
		if _, err := stmt.Exec(asset.ID, asset.Code, asset.Name, asset.Market, asset.Exchange, asset.Industry, ""); err != nil {
			_ = tx.Rollback()
			return rejected, err
		}
		if exchange == "BJ" {
			legacyID := importAssetID(code, market, "SZ")
			if _, err := tx.Exec(`DELETE FROM assets WHERE id=?
AND NOT EXISTS (SELECT 1 FROM watchlist_items WHERE asset_id=?)
AND NOT EXISTS (SELECT 1 FROM positions WHERE asset_id=?)
AND NOT EXISTS (SELECT 1 FROM transactions WHERE asset_id=?)
AND NOT EXISTS (SELECT 1 FROM corporate_actions WHERE asset_id=?)
AND NOT EXISTS (SELECT 1 FROM account_transfers WHERE asset_id=?)
AND NOT EXISTS (SELECT 1 FROM alert_rules WHERE asset_id=?)`, legacyID, legacyID, legacyID, legacyID, legacyID, legacyID, legacyID); err != nil {
				_ = tx.Rollback()
				return rejected, err
			}
		}
	}
	return rejected, tx.Commit()
}

func (a *App) searchEastMoneyAssets(ctx context.Context, keyword string) ([]Asset, error) {
	values := url.Values{}
	values.Set("input", keyword)
	values.Set("type", "14")
	values.Set("count", "20")
	values.Set("token", "D43BF722C8E33BDC3D75C5D0B2E0E0")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://searchapi.eastmoney.com/api/suggest/get?"+values.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("eastmoney asset search http %d", resp.StatusCode)
	}
	var payload struct {
		QuotationCodeTable struct {
			Data []struct {
				Code             string `json:"Code"`
				Name             string `json:"Name"`
				JYS              string `json:"JYS"`
				MktNum           string `json:"MktNum"`
				SecurityTypeName string `json:"SecurityTypeName"`
				QuoteID          string `json:"QuoteID"`
			} `json:"Data"`
		} `json:"QuotationCodeTable"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	assets := make([]Asset, 0, len(payload.QuotationCodeTable.Data))
	for _, item := range payload.QuotationCodeTable.Data {
		asset, ok := eastMoneySearchAsset(item.Code, item.Name, item.JYS, item.MktNum, item.SecurityTypeName, item.QuoteID)
		if ok {
			assets = appendAssetIfMissing(assets, asset)
		}
	}
	return assets, nil
}

func eastMoneySearchAsset(code, name, exchange, marketNumber, securityType, quoteID string) (Asset, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	name = strings.TrimSpace(name)
	exchange = strings.ToUpper(strings.TrimSpace(exchange))
	if code == "" || name == "" {
		return Asset{}, false
	}
	market := "A股"
	industry := "市场检索"
	if exchange == "OTCFUND" || marketNumber == "150" || strings.HasPrefix(quoteID, "150.") {
		market, exchange, industry = "基金", "FUND", "场外基金"
	} else if strings.Contains(exchange, "HK") || marketNumber == "116" || strings.HasPrefix(quoteID, "116.") {
		market, exchange = "港股", "HK"
	} else if strings.Contains(exchange, "NASDAQ") || strings.Contains(exchange, "NYSE") || marketNumber == "105" || strings.HasPrefix(quoteID, "105.") || !allDigits(code) {
		market = "美股"
		if exchange == "" {
			exchange = "US"
		}
	} else {
		if strings.Contains(strings.ToUpper(securityType), "ETF") || strings.Contains(securityType, "基金") {
			market = "ETF"
		}
		if exchange != "SH" && exchange != "SZ" {
			exchange = importAExchange(code)
		}
	}
	id := importAssetID(code, market, exchange)
	asset := Asset{ID: id, Code: code, Name: name, Market: market, Exchange: exchange, Industry: industry}
	if err := validateCatalogAsset(asset); err != nil {
		return Asset{}, false
	}
	return asset, true
}

func appendAssetIfMissing(assets []Asset, candidate Asset) []Asset {
	for _, asset := range assets {
		if asset.ID == candidate.ID {
			return assets
		}
	}
	return append(assets, candidate)
}

func (a *App) GetWatchlists() ([]WatchlistGroup, error) {
	groupRows, err := a.db.Query(`SELECT id, name FROM watchlist_groups ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	defer groupRows.Close()
	groups := []WatchlistGroup{}
	index := map[string]int{}
	for groupRows.Next() {
		var group WatchlistGroup
		if err := groupRows.Scan(&group.ID, &group.Name); err != nil {
			return nil, err
		}
		index[group.ID] = len(groups)
		groups = append(groups, group)
	}
	rows, err := a.db.Query(`SELECT asset_id, group_id, coalesce(alarm,'') FROM watchlist_items ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item WatchlistItem
		if err := rows.Scan(&item.AssetID, &item.GroupID, &item.Alarm); err != nil {
			return nil, err
		}
		if pos, ok := index[item.GroupID]; ok {
			groups[pos].Items = append(groups[pos].Items, item)
		}
		if pos, ok := index["all"]; ok && item.GroupID != "all" {
			groups[pos].Items = append(groups[pos].Items, item)
		}
	}
	return groups, rows.Err()
}

func (a *App) SaveWatchlistItem(assetID string, groupID string) (WatchlistItem, error) {
	if assetID == "" {
		return WatchlistItem{}, errors.New("assetId is required")
	}
	if groupID == "" {
		groupID = "focus"
	}
	item := WatchlistItem{AssetID: assetID, GroupID: groupID}
	_, err := a.db.Exec(`INSERT INTO watchlist_items(asset_id, group_id, alarm) VALUES(?,?,coalesce((SELECT alarm FROM watchlist_items WHERE asset_id=?),'')) ON CONFLICT(asset_id) DO UPDATE SET group_id=excluded.group_id`, assetID, groupID, assetID)
	return item, err
}

func (a *App) RemoveWatchlistItem(assetID string) (bool, error) {
	result, err := a.db.Exec(`DELETE FROM watchlist_items WHERE asset_id=?`, assetID)
	if err != nil {
		return false, err
	}
	changed, _ := result.RowsAffected()
	return changed > 0, nil
}

func (a *App) GetPortfolio() (PortfolioSummary, error) {
	positions, err := a.listPositions()
	if err != nil {
		return PortfolioSummary{}, err
	}
	assetIDs := make([]string, 0, len(positions))
	assetsByID := make(map[string]Asset, len(positions))
	for _, position := range positions {
		asset, assetErr := a.assetByID(position.AssetID)
		if assetErr != nil {
			return PortfolioSummary{}, assetErr
		}
		assetIDs = append(assetIDs, position.AssetID)
		assetsByID[position.AssetID] = asset
	}
	quotes, err := a.GetQuotes(assetIDs)
	if err != nil {
		return PortfolioSummary{}, err
	}
	ledgerStates, err := a.ledgerStates()
	if err != nil {
		return PortfolioSummary{}, err
	}
	summary := PortfolioSummary{
		Positions: []PositionRow{}, IndustryExposure: []PortfolioExposure{}, AccountExposure: []PortfolioExposure{},
		UpdatedAt: nowString(),
	}
	industryValues := map[string]float64{}
	accountValues := map[string]float64{}
	quotesByAsset := map[string]Quote{}
	for _, state := range ledgerStates {
		summary.TotalRealizedPnl += state.RealizedPnl
		summary.TotalDividendIncome += state.DividendIncome
	}
	for _, position := range positions {
		asset := assetsByID[position.AssetID]
		quote, ok := quotes.Quotes[position.AssetID]
		if !ok {
			detail := quotes.Errors[position.AssetID]
			if detail == "" {
				detail = "未返回真实报价"
			}
			return PortfolioSummary{}, fmt.Errorf("%s quote unavailable: %s", asset.Name, detail)
		}
		quotesByAsset[position.AssetID] = quote
		marketValue := quote.Price * position.Quantity
		costValue := position.Cost * position.Quantity
		pnl := marketValue - costValue
		pnlPct := 0.0
		if costValue != 0 {
			pnlPct = pnl / costValue * 100
		}
		riskState, riskReason := riskState(position, quote)
		ledger := ledgerStates[position.AssetID]
		summary.Positions = append(summary.Positions, PositionRow{
			Asset: asset, Position: position, Quote: quote,
			MarketValue: round2(marketValue), CostValue: round2(costValue), Pnl: round2(pnl), PnlPercent: round2(pnlPct),
			RealizedPnl: round2(ledger.RealizedPnl), DividendIncome: round2(ledger.DividendIncome), CorporateActionCount: ledger.CorporateActionCount,
			RiskState: riskState, RiskReason: riskReason,
		})
		summary.TotalValue += marketValue
		summary.TotalCost += costValue
		summary.TotalPnl += pnl
		industryValues[defaultString(asset.Industry, "未分类")] += marketValue
	}
	accountRows, err := a.db.Query(`SELECT asset_id, account, quantity FROM account_positions`)
	if err != nil {
		return PortfolioSummary{}, err
	}
	for accountRows.Next() {
		var assetID, account string
		var quantity float64
		if err := accountRows.Scan(&assetID, &account, &quantity); err != nil {
			_ = accountRows.Close()
			return PortfolioSummary{}, err
		}
		quote, ok := quotesByAsset[assetID]
		if !ok {
			continue
		}
		accountValues[defaultString(account, "默认账户")] += quote.Price * quantity
	}
	if err := accountRows.Close(); err != nil {
		return PortfolioSummary{}, err
	}
	summary.TotalValue = round2(summary.TotalValue)
	summary.TotalCost = round2(summary.TotalCost)
	summary.TotalPnl = round2(summary.TotalPnl)
	summary.TotalRealizedPnl = round2(summary.TotalRealizedPnl)
	summary.TotalDividendIncome = round2(summary.TotalDividendIncome)
	summary.TotalReturn = round2(summary.TotalPnl + summary.TotalRealizedPnl + summary.TotalDividendIncome)
	summary.IndustryExposure = portfolioExposures(industryValues, summary.TotalValue)
	summary.AccountExposure = portfolioExposures(accountValues, summary.TotalValue)
	return summary, nil
}

func portfolioExposures(values map[string]float64, total float64) []PortfolioExposure {
	exposures := make([]PortfolioExposure, 0, len(values))
	for name, value := range values {
		weight := 0.0
		if total > 0 {
			weight = value / total * 100
		}
		exposures = append(exposures, PortfolioExposure{Name: name, Value: round2(value), Weight: round2(weight)})
	}
	sort.Slice(exposures, func(i, j int) bool { return exposures[i].Value > exposures[j].Value })
	return exposures
}

func (a *App) PreviewImport(request ImportRequest) (ImportPreview, error) {
	rows, issues, err := a.normalizeImport(request)
	if err != nil {
		return ImportPreview{}, err
	}
	preview := ImportPreview{
		Kind: request.Kind, Total: len(request.Rows), Valid: len(rows), Invalid: importInvalidRowCount(issues),
		Columns: importColumns(request.Kind), Errors: issues, Ready: len(rows) > 0 && len(issues) == 0, UpdatedAt: nowString(),
	}
	for _, row := range rows {
		if len(preview.Sample) == 10 {
			break
		}
		preview.Sample = append(preview.Sample, row)
	}
	return preview, nil
}

// PreviewBrokerReconciliation compares a broker statement with the local
// transaction ledger. It is deliberately read-only: the user decides whether
// a missing or different record should later be imported or edited.
func (a *App) PreviewBrokerReconciliation(request ReconciliationRequest) (ReconciliationReport, error) {
	rows, issues, err := a.normalizeImport(ImportRequest{Kind: ImportKindTransactions, Rows: request.Rows})
	if err != nil {
		return ReconciliationReport{}, err
	}
	report := ReconciliationReport{SourceName: strings.TrimSpace(request.SourceName), Total: len(request.Rows), Valid: len(rows), Errors: issues, UpdatedAt: nowString()}
	if len(rows) == 0 {
		return report, nil
	}
	localTransactions, err := a.GetTransactions("")
	if err != nil {
		return ReconciliationReport{}, err
	}
	assetIDs := map[string]struct{}{}
	startDate, endDate := rows[0].Transaction.Date, rows[0].Transaction.Date
	for _, row := range rows {
		assetIDs[row.Transaction.AssetID] = struct{}{}
		if row.Transaction.Date < startDate {
			startDate = row.Transaction.Date
		}
		if row.Transaction.Date > endDate {
			endDate = row.Transaction.Date
		}
	}
	scopedLocal := make([]Transaction, 0, len(localTransactions))
	for _, local := range localTransactions {
		if _, included := assetIDs[local.AssetID]; included && local.Date >= startDate && local.Date <= endDate {
			scopedLocal = append(scopedLocal, local)
		}
	}
	localTransactions = scopedLocal
	usedLocal := make([]bool, len(localTransactions))
	for _, row := range rows {
		broker := BrokerStatementEntry{Row: row.Row, Asset: row.Asset, Transaction: *row.Transaction}
		exactIndex := -1
		candidateIndex := -1
		for index, local := range localTransactions {
			if usedLocal[index] || local.AssetID != broker.Transaction.AssetID || local.Side != broker.Transaction.Side || local.Date != broker.Transaction.Date || math.Abs(local.Quantity-broker.Transaction.Quantity) > 1e-9 {
				continue
			}
			if broker.Transaction.Account != "" && local.Account != broker.Transaction.Account {
				continue
			}
			if candidateIndex == -1 {
				candidateIndex = index
			}
			if math.Abs(local.Price-broker.Transaction.Price) <= 1e-9 && math.Abs(local.Fee-broker.Transaction.Fee) <= 1e-9 {
				exactIndex = index
				break
			}
		}
		if exactIndex >= 0 {
			usedLocal[exactIndex] = true
			local := localTransactions[exactIndex]
			report.Matched++
			report.Records = append(report.Records, ReconciliationRecord{Status: "matched", Broker: &broker, Local: &local})
			continue
		}
		if candidateIndex >= 0 {
			usedLocal[candidateIndex] = true
			local := localTransactions[candidateIndex]
			report.Differences++
			report.Records = append(report.Records, ReconciliationRecord{Status: "difference", Broker: &broker, Local: &local, Differences: reconciliationDifferences(broker.Transaction, local)})
			continue
		}
		report.MissingLocal++
		report.Records = append(report.Records, ReconciliationRecord{Status: "missing_local", Broker: &broker})
	}
	for index := range localTransactions {
		if usedLocal[index] {
			continue
		}
		local := localTransactions[index]
		report.MissingBroker++
		report.Records = append(report.Records, ReconciliationRecord{Status: "missing_broker", Local: &local})
	}
	return report, nil
}

func reconciliationDifferences(broker, local Transaction) []string {
	differences := []string{}
	if math.Abs(broker.Price-local.Price) > 1e-9 {
		differences = append(differences, "成交价格")
	}
	if math.Abs(broker.Fee-local.Fee) > 1e-9 {
		differences = append(differences, "手续费")
	}
	if broker.Account != "" && broker.Account != local.Account {
		differences = append(differences, "账户")
	}
	return differences
}

func (a *App) CommitImport(request ImportRequest) (ImportResult, error) {
	rows, issues, err := a.normalizeImport(request)
	if err != nil {
		return ImportResult{}, err
	}
	result := ImportResult{Kind: request.Kind, Total: len(request.Rows), Skipped: importInvalidRowCount(issues), Errors: issues}
	if len(issues) > 0 || len(rows) == 0 {
		if len(rows) == 0 && len(issues) == 0 {
			result.Errors = []ImportIssue{{Field: "rows", Message: "CSV 中没有可导入的数据行"}}
			result.Skipped = result.Total
		}
		return result, nil
	}

	if request.CreateBackup || request.ClearDemoData {
		backup, backupErr := a.CreateDatabaseBackup()
		if backupErr != nil {
			return ImportResult{}, fmt.Errorf("create backup before import: %w", backupErr)
		}
		result.Backup = &backup
	}

	tx, err := a.db.Begin()
	if err != nil {
		return ImportResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if request.ClearDemoData {
		if _, err := a.clearDemoDataTx(tx); err != nil {
			return ImportResult{}, err
		}
		result.DemoDataCleared = true
	}
	if err := ensureImportGroupsTx(tx); err != nil {
		return ImportResult{}, err
	}
	if request.Kind == ImportKindTransactions || request.Kind == ImportKindCorporateActions {
		sort.SliceStable(rows, func(i, j int) bool {
			leftDate, rightDate := "", ""
			if request.Kind == ImportKindTransactions {
				leftDate, rightDate = rows[i].Transaction.Date, rows[j].Transaction.Date
			} else {
				leftDate, rightDate = rows[i].CorporateAction.Date, rows[j].CorporateAction.Date
			}
			return leftDate < rightDate || (leftDate == rightDate && rows[i].Row < rows[j].Row)
		})
	}
	for _, row := range rows {
		if err := upsertImportedAssetTx(tx, row.Asset); err != nil {
			return ImportResult{}, err
		}
		if request.Kind == ImportKindPositions {
			if _, err := tx.Exec(`INSERT INTO positions(asset_id, quantity, cost, account, stop_loss, take_profit, updated_at) VALUES(?,?,?,?,?,?,?)
ON CONFLICT(asset_id) DO UPDATE SET quantity=excluded.quantity, cost=excluded.cost, account=excluded.account, stop_loss=excluded.stop_loss, take_profit=excluded.take_profit, updated_at=excluded.updated_at`,
				row.Position.AssetID, row.Position.Quantity, row.Position.Cost, row.Position.Account, nullZero(row.Position.StopLoss), nullZero(row.Position.TakeProfit), nowString()); err != nil {
				return ImportResult{}, err
			}
			if _, err := tx.Exec(`INSERT INTO account_positions(asset_id, account, quantity, cost, stop_loss, take_profit, updated_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT(asset_id, account) DO UPDATE SET quantity=excluded.quantity, cost=excluded.cost, stop_loss=excluded.stop_loss, take_profit=excluded.take_profit, updated_at=excluded.updated_at`, row.Position.AssetID, defaultString(row.Position.Account, "默认账户"), row.Position.Quantity, row.Position.Cost, nullZero(row.Position.StopLoss), nullZero(row.Position.TakeProfit), nowString()); err != nil {
				return ImportResult{}, err
			}
			var eventCount int
			if err := tx.QueryRow(`SELECT (SELECT COUNT(1) FROM transactions WHERE asset_id=? AND account=?) + (SELECT COUNT(1) FROM account_transfers WHERE asset_id=? AND (from_account=? OR to_account=?))`, row.Position.AssetID, defaultString(row.Position.Account, "默认账户"), row.Position.AssetID, defaultString(row.Position.Account, "默认账户"), defaultString(row.Position.Account, "默认账户")).Scan(&eventCount); err != nil {
				return ImportResult{}, err
			}
			if eventCount == 0 {
				if err := upsertAccountPositionBaseTx(tx, *row.Position); err != nil {
					return ImportResult{}, err
				}
			}
		} else if request.Kind == ImportKindTransactions {
			if err := saveTransactionTx(tx, *row.Transaction); err != nil {
				result.Errors = []ImportIssue{{Row: row.Row, Field: "transaction", Message: err.Error()}}
				result.Skipped = result.Total
				return result, nil
			}
		} else if request.Kind == ImportKindCorporateActions {
			if err := saveCorporateActionTx(tx, row.CorporateAction); err != nil {
				result.Errors = []ImportIssue{{Row: row.Row, Field: "corporateAction", Message: err.Error()}}
				result.Skipped = result.Total
				return result, nil
			}
		}
		if request.Kind != ImportKindCorporateActions {
			if _, err := tx.Exec(`INSERT INTO watchlist_items(asset_id, group_id, alarm) VALUES(?, 'holding', '') ON CONFLICT(asset_id) DO NOTHING`, row.Asset.ID); err != nil {
				return ImportResult{}, err
			}
		}
	}
	result.ImportID = fmt.Sprintf("IMP-%d", time.Now().UnixNano())
	result.Imported = len(rows)
	errorsJSON, _ := json.Marshal(result.Errors)
	if _, err := tx.Exec(`INSERT INTO import_runs(id, kind, status, source_name, total_rows, valid_rows, imported_rows, invalid_rows, error_json, backup_path, demo_data_cleared, created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		result.ImportID, request.Kind, "completed", strings.TrimSpace(request.SourceName), result.Total, len(rows), result.Imported, result.Skipped, string(errorsJSON), backupPath(result.Backup), boolInt(result.DemoDataCleared), nowString()); err != nil {
		return ImportResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return ImportResult{}, err
	}
	return result, nil
}

func (a *App) ClearDemoData(createBackup bool) (DemoDataClearResult, error) {
	result := DemoDataClearResult{}
	if createBackup {
		backup, err := a.CreateDatabaseBackup()
		if err != nil {
			return result, err
		}
		result.Backup = &backup
	}
	tx, err := a.db.Begin()
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback() }()
	counts, err := a.clearDemoDataTx(tx)
	if err != nil {
		return result, err
	}
	result.DeletedAssets = counts["assets"]
	result.DeletedPositions = counts["positions"]
	result.DeletedTransactions = counts["transactions"]
	if err := tx.Commit(); err != nil {
		return result, err
	}
	return result, nil
}

func (a *App) CreateDatabaseBackup() (BackupResult, error) {
	backupDir := filepath.Join(filepath.Dir(a.cfg.DBPath), "backups")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return BackupResult{}, err
	}
	if _, err := a.db.Exec(`PRAGMA wal_checkpoint(FULL)`); err != nil {
		return BackupResult{}, err
	}
	path := filepath.Join(backupDir, fmt.Sprintf("stock-analysis-%s.db", time.Now().Format("20060102-150405.000000000")))
	quotedPath := strings.ReplaceAll(path, "'", "''")
	if _, err := a.db.Exec(fmt.Sprintf("VACUUM INTO '%s'", quotedPath)); err != nil {
		return BackupResult{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return BackupResult{}, err
	}
	return BackupResult{Path: path, CreatedAt: nowString(), SizeBytes: info.Size()}, nil
}

func (a *App) normalizeImport(request ImportRequest) ([]ImportRow, []ImportIssue, error) {
	if request.Kind != ImportKindPositions && request.Kind != ImportKindTransactions && request.Kind != ImportKindCorporateActions {
		return nil, nil, errors.New("kind must be positions, transactions, or corporate_actions")
	}
	rows := make([]ImportRow, 0, len(request.Rows))
	issues := []ImportIssue{}
	seenPositions := map[string]int{}
	for index, values := range request.Rows {
		rowNumber := index + 2
		row, rowIssues := normalizeImportRow(request.Kind, rowNumber, values)
		if request.Kind == ImportKindPositions && len(rowIssues) == 0 {
			if previous, exists := seenPositions[row.Asset.ID]; exists {
				rowIssues = append(rowIssues, ImportIssue{Row: rowNumber, Field: "code", Message: fmt.Sprintf("与第 %d 行为同一标的，请合并后再导入", previous), Value: row.Asset.Code})
			} else {
				seenPositions[row.Asset.ID] = rowNumber
			}
		}
		if len(rowIssues) > 0 {
			issues = append(issues, rowIssues...)
			continue
		}
		rows = append(rows, row)
	}
	return rows, issues, nil
}

func normalizeImportRow(kind ImportKind, rowNumber int, values map[string]string) (ImportRow, []ImportIssue) {
	value := func(key string) string { return strings.TrimSpace(values[key]) }
	code := strings.ToUpper(strings.ReplaceAll(value("code"), " ", ""))
	market, exchange := normalizeImportMarket(value("market"), value("exchange"), code)
	issues := []ImportIssue{}
	if code == "" {
		issues = append(issues, ImportIssue{Row: rowNumber, Field: "code", Message: "股票代码不能为空"})
	}
	if market == "A股" && code != "" && allDigits(code) && len(code) < 6 {
		code = strings.Repeat("0", 6-len(code)) + code
	}
	asset := Asset{ID: importAssetID(code, market, exchange), Code: code, Name: value("name"), Market: market, Exchange: exchange, Industry: "用户导入"}
	if asset.Name == "" {
		asset.Name = code
	}
	row := ImportRow{Row: rowNumber, Asset: asset}
	parsePositive := func(field, label string) float64 {
		number, err := parseImportNumber(value(field))
		if err != nil || number <= 0 {
			issues = append(issues, ImportIssue{Row: rowNumber, Field: field, Message: label + "必须大于 0", Value: value(field)})
		}
		return number
	}
	parseOptional := func(field, label string) float64 {
		if value(field) == "" {
			return 0
		}
		number, err := parseImportNumber(value(field))
		if err != nil || number < 0 {
			issues = append(issues, ImportIssue{Row: rowNumber, Field: field, Message: label + "必须为不小于 0 的数字", Value: value(field)})
		}
		return number
	}
	if kind == ImportKindPositions {
		row.Position = &Position{AssetID: asset.ID, Quantity: parsePositive("quantity", "持仓数量"), Cost: parsePositive("cost", "持仓成本"), Account: defaultString(value("account"), "默认账户"), StopLoss: parseOptional("stopLoss", "止损价"), TakeProfit: parseOptional("takeProfit", "止盈价")}
		return row, issues
	}
	if kind == ImportKindCorporateActions {
		actionType := normalizeImportCorporateActionType(value("type"))
		if actionType == "" {
			issues = append(issues, ImportIssue{Row: rowNumber, Field: "type", Message: "公司行为类型必须是现金分红或拆并股", Value: value("type")})
		}
		date := strings.ReplaceAll(value("date"), "/", "-")
		if _, err := time.Parse("2006-01-02", date); err != nil {
			issues = append(issues, ImportIssue{Row: rowNumber, Field: "date", Message: "生效日期必须是 YYYY-MM-DD", Value: value("date")})
		}
		action := &CorporateAction{AssetID: asset.ID, Type: actionType, Date: date, Note: value("note")}
		if actionType == "dividend" {
			action.CashPerShare = parsePositive("cashPerShare", "每股现金分红")
			action.TaxAmount = parseOptional("taxAmount", "税费")
			action.SplitRatio = 1
		} else if actionType == "split" {
			action.SplitRatio = parsePositive("splitRatio", "拆并股比例")
		}
		row.CorporateAction = action
		return row, issues
	}
	side := normalizeImportSide(value("side"))
	if side == "" {
		issues = append(issues, ImportIssue{Row: rowNumber, Field: "side", Message: "买卖方向必须是买入或卖出", Value: value("side")})
	}
	date := strings.ReplaceAll(value("date"), "/", "-")
	if _, err := time.Parse("2006-01-02", date); err != nil {
		issues = append(issues, ImportIssue{Row: rowNumber, Field: "date", Message: "成交日期必须是 YYYY-MM-DD", Value: value("date")})
	}
	row.Transaction = &Transaction{AssetID: asset.ID, Side: side, Date: date, Price: parsePositive("price", "成交价格"), Quantity: parsePositive("quantity", "成交数量"), Fee: parseOptional("fee", "手续费")}
	return row, issues
}

func normalizeImportMarket(input, exchange, code string) (string, string) {
	market := strings.ToUpper(strings.TrimSpace(input))
	exchange = strings.ToUpper(strings.TrimSpace(exchange))
	switch market {
	case "HK", "港", "港股":
		return "港股", defaultString(exchange, "HK")
	case "US", "美", "美股", "NASDAQ", "NYSE":
		return "美股", defaultString(exchange, "NASDAQ")
	case "ETF":
		return "ETF", defaultString(exchange, importAExchange(code))
	case "FUND", "基金", "场外基金":
		return "基金", "FUND"
	default:
		return "A股", defaultString(exchange, importAExchange(code))
	}
}

func importAExchange(code string) string {
	if strings.HasPrefix(code, "4") || strings.HasPrefix(code, "8") || strings.HasPrefix(code, "92") {
		return "BJ"
	}
	if strings.HasPrefix(code, "6") || strings.HasPrefix(code, "9") {
		return "SH"
	}
	return "SZ"
}

func importAssetID(code, market, exchange string) string {
	if market == "美股" {
		return code + ".US"
	}
	if market == "基金" {
		return code + ".FUND"
	}
	return code + "." + exchange
}

func normalizeImportSide(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "buy", "b", "买", "买入":
		return "buy"
	case "sell", "s", "卖", "卖出":
		return "sell"
	default:
		return ""
	}
}

func normalizeImportCorporateActionType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "dividend", "cash_dividend", "分红", "现金分红", "派息":
		return "dividend"
	case "split", "stock_split", "拆股", "并股", "送转", "送股":
		return "split"
	default:
		return ""
	}
}

func parseImportNumber(value string) (float64, error) {
	cleaned := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(value), ",", ""), " ", "")
	return strconv.ParseFloat(cleaned, 64)
}

func allDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func importColumns(kind ImportKind) []string {
	if kind == ImportKindTransactions {
		return []string{"code", "name", "market", "exchange", "side", "date", "price", "quantity", "fee", "account"}
	}
	if kind == ImportKindCorporateActions {
		return []string{"code", "name", "market", "exchange", "type", "date", "cashPerShare", "taxAmount", "splitRatio", "note"}
	}
	return []string{"code", "name", "market", "exchange", "quantity", "cost", "account", "stopLoss", "takeProfit"}
}

func importInvalidRowCount(issues []ImportIssue) int {
	rows := map[int]struct{}{}
	for _, issue := range issues {
		if issue.Row > 0 {
			rows[issue.Row] = struct{}{}
		}
	}
	return len(rows)
}

func ensureImportGroupsTx(tx *sql.Tx) error {
	for index, group := range []WatchlistGroup{{ID: "all", Name: "全部"}, {ID: "holding", Name: "持仓"}} {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO watchlist_groups(id, name, sort_order) VALUES(?,?,?)`, group.ID, group.Name, index); err != nil {
			return err
		}
	}
	return nil
}

func upsertImportedAssetTx(tx *sql.Tx, asset Asset) error {
	_, err := tx.Exec(`INSERT INTO assets(id, code, name, market, exchange, industry, pinyin) VALUES(?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`,
		asset.ID, asset.Code, asset.Name, asset.Market, asset.Exchange, asset.Industry, asset.Pinyin)
	return err
}

func (a *App) clearDemoDataTx(tx *sql.Tx) (map[string]int, error) {
	demoIDs := []string{"600519.SH", "300750.SZ", "00700.HK", "AAPL.US", "510300.SH", "000001.SZ"}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(demoIDs)), ",")
	args := make([]any, len(demoIDs))
	for index, id := range demoIDs {
		args[index] = id
	}
	counts := map[string]int{}
	for key, query := range map[string]string{
		"transactions": "DELETE FROM transactions WHERE asset_id IN (" + placeholders + ")",
		"positions":    "DELETE FROM positions WHERE asset_id IN (" + placeholders + ")",
		"assets":       "DELETE FROM assets WHERE id IN (" + placeholders + ")",
	} {
		result, err := tx.Exec(query, args...)
		if err != nil {
			return nil, err
		}
		changed, _ := result.RowsAffected()
		counts[key] = int(changed)
	}
	if _, err := tx.Exec(`DELETE FROM analysis_reports WHERE asset_id IN (`+placeholders+`)`, args...); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO settings(key, value_json, updated_at) VALUES('demo_data_cleared', 'true', ?) ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at`, nowString()); err != nil {
		return nil, err
	}
	return counts, nil
}

func (a *App) demoDataCleared() (bool, error) {
	var raw string
	err := a.db.QueryRow(`SELECT value_json FROM settings WHERE key='demo_data_cleared'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(raw), "true"), nil
}

func backupPath(backup *BackupResult) any {
	if backup == nil {
		return nil
	}
	return backup.Path
}

func (a *App) SavePosition(position Position) (Position, error) {
	if position.AssetID == "" {
		return Position{}, errors.New("assetId is required")
	}
	if position.Quantity <= 0 || position.Cost <= 0 {
		return Position{}, errors.New("quantity and cost must be greater than zero")
	}
	position.Account = defaultString(strings.TrimSpace(position.Account), "默认账户")
	tx, err := a.db.Begin()
	if err != nil {
		return Position{}, err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`INSERT INTO account_positions(asset_id, account, quantity, cost, stop_loss, take_profit, updated_at) VALUES(?,?,?,?,?,?,?)
ON CONFLICT(asset_id, account) DO UPDATE SET quantity=excluded.quantity, cost=excluded.cost, stop_loss=excluded.stop_loss, take_profit=excluded.take_profit, updated_at=excluded.updated_at`,
		position.AssetID, position.Account, position.Quantity, position.Cost, nullZero(position.StopLoss), nullZero(position.TakeProfit), nowString())
	if err != nil {
		return Position{}, err
	}
	var eventCount int
	if err := tx.QueryRow(`SELECT (SELECT COUNT(1) FROM transactions WHERE asset_id=? AND account=?) + (SELECT COUNT(1) FROM account_transfers WHERE asset_id=? AND (from_account=? OR to_account=?))`, position.AssetID, position.Account, position.AssetID, position.Account, position.Account).Scan(&eventCount); err != nil {
		return Position{}, err
	}
	if eventCount == 0 {
		if err := upsertAccountPositionBaseTx(tx, position); err != nil {
			return Position{}, err
		}
	}
	if err := rebuildPositionFromLedgerTx(tx, position.AssetID); err != nil {
		return Position{}, err
	}
	if err := tx.Commit(); err != nil {
		return Position{}, err
	}
	return position, nil
}

func (a *App) RemovePosition(assetID string) (bool, error) {
	if assetID == "" {
		return false, errors.New("assetId is required")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	positionResult, err := tx.Exec(`DELETE FROM positions WHERE asset_id=?`, assetID)
	if err != nil {
		return false, err
	}
	accountResult, err := tx.Exec(`DELETE FROM account_positions WHERE asset_id=?`, assetID)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	positionChanged, _ := positionResult.RowsAffected()
	accountChanged, _ := accountResult.RowsAffected()
	return positionChanged+accountChanged > 0, nil
}

func (a *App) ClearPortfolioPositions() (PortfolioClearResult, error) {
	backup, err := a.CreateDatabaseBackup()
	if err != nil {
		return PortfolioClearResult{}, fmt.Errorf("create backup before clearing portfolio: %w", err)
	}
	tx, err := a.db.Begin()
	if err != nil {
		return PortfolioClearResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	positionResult, err := tx.Exec(`DELETE FROM positions`)
	if err != nil {
		return PortfolioClearResult{}, err
	}
	accountResult, err := tx.Exec(`DELETE FROM account_positions`)
	if err != nil {
		return PortfolioClearResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return PortfolioClearResult{}, err
	}
	deletedPositions, _ := positionResult.RowsAffected()
	deletedAccountPositions, _ := accountResult.RowsAffected()
	return PortfolioClearResult{
		DeletedPositions: int(deletedPositions), DeletedAccountPositions: int(deletedAccountPositions),
		HistoryPreserved: true, ClearedAt: nowString(), Backup: backup,
	}, nil
}

func (a *App) GetTransactions(assetID string) ([]Transaction, error) {
	query := `SELECT id, asset_id, side, trade_date, price, quantity, fee, coalesce(account,'默认账户') FROM transactions`
	args := []any{}
	if assetID != "" {
		query += ` WHERE asset_id=?`
		args = append(args, assetID)
	}
	query += ` ORDER BY trade_date DESC, id DESC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	transactions := []Transaction{}
	for rows.Next() {
		var transaction Transaction
		if err := rows.Scan(&transaction.ID, &transaction.AssetID, &transaction.Side, &transaction.Date, &transaction.Price, &transaction.Quantity, &transaction.Fee, &transaction.Account); err != nil {
			return nil, err
		}
		transactions = append(transactions, transaction)
	}
	return transactions, rows.Err()
}

func (a *App) SaveTransaction(transaction Transaction) (Transaction, error) {
	var err error
	transaction, err = normalizeTransaction(transaction)
	if err != nil {
		return Transaction{}, err
	}
	if _, err := a.assetByID(transaction.AssetID); err != nil {
		return Transaction{}, errors.New("asset does not exist")
	}
	if transaction.ID == "" {
		transaction.ID = fmt.Sprintf("T-%d", time.Now().UnixNano())
	}

	tx, err := a.db.Begin()
	if err != nil {
		return Transaction{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if transaction.Account == "" {
		transaction.Account, err = defaultAccountForAssetTx(tx, transaction.AssetID)
		if err != nil {
			return Transaction{}, err
		}
	}
	if err := saveTransactionTx(tx, transaction); err != nil {
		return Transaction{}, err
	}
	if err := tx.Commit(); err != nil {
		return Transaction{}, err
	}
	return transaction, nil
}

func (a *App) UpdateTransaction(transaction Transaction) (Transaction, error) {
	transaction.ID = strings.TrimSpace(transaction.ID)
	if transaction.ID == "" {
		return Transaction{}, errors.New("transaction id is required")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return Transaction{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var assetID, account string
	if err := tx.QueryRow(`SELECT asset_id, coalesce(account,'默认账户') FROM transactions WHERE id=?`, transaction.ID).Scan(&assetID, &account); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Transaction{}, errors.New("transaction does not exist")
		}
		return Transaction{}, err
	}
	if transaction.AssetID != "" && strings.TrimSpace(transaction.AssetID) != assetID {
		return Transaction{}, errors.New("transaction asset cannot be changed")
	}
	if transaction.Account != "" && strings.TrimSpace(transaction.Account) != account {
		return Transaction{}, errors.New("transaction account cannot be changed")
	}
	transaction.AssetID = assetID
	transaction.Account = account
	transaction, err = normalizeTransaction(transaction)
	if err != nil {
		return Transaction{}, err
	}
	if _, err := tx.Exec(`UPDATE transactions SET side=?, trade_date=?, price=?, quantity=?, fee=? WHERE id=?`, transaction.Side, transaction.Date, transaction.Price, transaction.Quantity, transaction.Fee, transaction.ID); err != nil {
		return Transaction{}, err
	}
	if err := rebuildPositionFromLedgerTx(tx, assetID); err != nil {
		return Transaction{}, err
	}
	if err := tx.Commit(); err != nil {
		return Transaction{}, err
	}
	return transaction, nil
}

func (a *App) RemoveTransaction(transactionID string) (bool, error) {
	transactionID = strings.TrimSpace(transactionID)
	if transactionID == "" {
		return false, errors.New("transaction id is required")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var assetID string
	if err := tx.QueryRow(`SELECT asset_id FROM transactions WHERE id=?`, transactionID).Scan(&assetID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if _, err := tx.Exec(`DELETE FROM transactions WHERE id=?`, transactionID); err != nil {
		return false, err
	}
	if err := rebuildPositionFromLedgerTx(tx, assetID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (a *App) GetCorporateActions(assetID string) ([]CorporateAction, error) {
	query := `SELECT id, asset_id, action_type, action_date, cash_per_share, tax_amount, tax_per_share, tax_mode, coalesce(tax_rule_id,''), tax_rate, split_ratio, coalesce(note,'') FROM corporate_actions`
	args := []any{}
	if assetID != "" {
		query += ` WHERE asset_id=?`
		args = append(args, assetID)
	}
	query += ` ORDER BY action_date DESC, id DESC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	actions := []CorporateAction{}
	for rows.Next() {
		var action CorporateAction
		if err := rows.Scan(&action.ID, &action.AssetID, &action.Type, &action.Date, &action.CashPerShare, &action.TaxAmount, &action.TaxPerShare, &action.TaxMode, &action.TaxRuleID, &action.TaxRate, &action.SplitRatio, &action.Note); err != nil {
			return nil, err
		}
		actions = append(actions, action)
	}
	return actions, rows.Err()
}

func (a *App) GetDividendTaxRules() ([]DividendTaxRule, error) {
	rows, err := a.db.Query(`SELECT id, name, market, rate, coalesce(effective_from,''), coalesce(effective_to,''), enabled FROM dividend_tax_rules ORDER BY enabled DESC, market, effective_from DESC, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := []DividendTaxRule{}
	for rows.Next() {
		var rule DividendTaxRule
		var enabled int
		if err := rows.Scan(&rule.ID, &rule.Name, &rule.Market, &rule.Rate, &rule.EffectiveFrom, &rule.EffectiveTo, &enabled); err != nil {
			return nil, err
		}
		rule.Enabled = enabled == 1
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

func (a *App) SaveDividendTaxRule(rule DividendTaxRule) (DividendTaxRule, error) {
	rule, err := normalizeDividendTaxRule(rule)
	if err != nil {
		return DividendTaxRule{}, err
	}
	if rule.ID == "" {
		rule.ID = fmt.Sprintf("DTR-%d", time.Now().UnixNano())
	}
	_, err = a.db.Exec(`INSERT INTO dividend_tax_rules(id, name, market, rate, effective_from, effective_to, enabled, updated_at) VALUES(?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET name=excluded.name, market=excluded.market, rate=excluded.rate, effective_from=excluded.effective_from, effective_to=excluded.effective_to, enabled=excluded.enabled, updated_at=excluded.updated_at`,
		rule.ID, rule.Name, rule.Market, rule.Rate, nullableString(rule.EffectiveFrom), nullableString(rule.EffectiveTo), boolInt(rule.Enabled), nowString())
	if err != nil {
		return DividendTaxRule{}, err
	}
	return rule, nil
}

func (a *App) RemoveDividendTaxRule(ruleID string) (bool, error) {
	ruleID = strings.TrimSpace(ruleID)
	if ruleID == "" {
		return false, errors.New("dividend tax rule id is required")
	}
	result, err := a.db.Exec(`DELETE FROM dividend_tax_rules WHERE id=?`, ruleID)
	if err != nil {
		return false, err
	}
	count, _ := result.RowsAffected()
	return count > 0, nil
}

func normalizeDividendTaxRule(rule DividendTaxRule) (DividendTaxRule, error) {
	rule.ID = strings.TrimSpace(rule.ID)
	rule.Name = strings.TrimSpace(rule.Name)
	rule.Market = strings.TrimSpace(rule.Market)
	if rule.Name == "" {
		return DividendTaxRule{}, errors.New("rule name is required")
	}
	if rule.Market == "" {
		rule.Market = "全部"
	}
	if rule.Market != "全部" && rule.Market != "A股" && rule.Market != "港股" && rule.Market != "美股" && rule.Market != "ETF" && rule.Market != "基金" {
		return DividendTaxRule{}, errors.New("market is invalid")
	}
	if rule.Rate < 0 || rule.Rate > 1 {
		return DividendTaxRule{}, errors.New("tax rate must be between 0 and 1")
	}
	for _, value := range []string{rule.EffectiveFrom, rule.EffectiveTo} {
		if value != "" {
			if _, err := time.Parse("2006-01-02", value); err != nil {
				return DividendTaxRule{}, errors.New("effective dates must use YYYY-MM-DD")
			}
		}
	}
	if rule.EffectiveFrom != "" && rule.EffectiveTo != "" && rule.EffectiveFrom > rule.EffectiveTo {
		return DividendTaxRule{}, errors.New("effective from cannot be after effective to")
	}
	return rule, nil
}

func (a *App) GetAIProviderConfig() (AIProviderConfig, error) {
	config := AIProviderConfig{Provider: "openai_compatible", BaseURL: "https://api.openai.com/v1"}
	var raw, updatedAt string
	err := a.db.QueryRow(`SELECT value_json, updated_at FROM settings WHERE key='ai_provider_config'`).Scan(&raw, &updatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return AIProviderConfig{}, err
	}
	if err == nil {
		if err := json.Unmarshal([]byte(raw), &config); err != nil {
			return AIProviderConfig{}, err
		}
		config.UpdatedAt = updatedAt
	}
	config.APIKey = ""
	config.APIKeyConfigured = keychainSecretConfigured(aiProviderKeychainService)
	return config, nil
}

func (a *App) SaveAIProviderConfig(config AIProviderConfig) (AIProviderConfig, error) {
	config, err := normalizeAIProviderConfig(config)
	if err != nil {
		return AIProviderConfig{}, err
	}
	if config.ClearAPIKey {
		if err := deleteKeychainSecret(aiProviderKeychainService); err != nil {
			return AIProviderConfig{}, err
		}
	}
	if strings.TrimSpace(config.APIKey) != "" {
		if err := saveKeychainSecret(aiProviderKeychainService, config.APIKey); err != nil {
			return AIProviderConfig{}, err
		}
	}
	config.APIKey = ""
	config.ClearAPIKey = false
	payload, err := json.Marshal(config)
	if err != nil {
		return AIProviderConfig{}, err
	}
	updatedAt := nowString()
	if _, err := a.db.Exec(`INSERT INTO settings(key, value_json, updated_at) VALUES('ai_provider_config', ?, ?) ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at`, string(payload), updatedAt); err != nil {
		return AIProviderConfig{}, err
	}
	config.APIKeyConfigured = keychainSecretConfigured(aiProviderKeychainService)
	config.UpdatedAt = updatedAt
	return config, nil
}

func (a *App) TestAIProvider() (AIProviderTestResult, error) {
	config, err := a.GetAIProviderConfig()
	if err != nil {
		return AIProviderTestResult{}, err
	}
	if !config.Enabled {
		return AIProviderTestResult{}, errors.New("AI provider is not enabled")
	}
	if config.Provider != "ollama" && !config.APIKeyConfigured {
		return AIProviderTestResult{}, errors.New("API key is not configured")
	}
	endpoint := strings.TrimRight(config.BaseURL, "/")
	method := http.MethodGet
	var requestBody io.Reader
	if config.Provider == "ollama" {
		endpoint += "/api/tags"
	} else if config.Provider == "mimo_compatible" {
		endpoint += "/chat/completions"
		method = http.MethodPost
		payload, marshalErr := json.Marshal(map[string]any{
			"model":      config.Model,
			"messages":   []map[string]string{{"role": "user", "content": "ping"}},
			"max_tokens": 1,
		})
		if marshalErr != nil {
			return AIProviderTestResult{}, marshalErr
		}
		requestBody = bytes.NewReader(payload)
	} else {
		endpoint += "/models"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, endpoint, requestBody)
	if err != nil {
		return AIProviderTestResult{}, err
	}
	if config.Provider != "ollama" {
		key, err := loadKeychainSecret(aiProviderKeychainService)
		if err != nil {
			return AIProviderTestResult{}, err
		}
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	started := time.Now()
	response, err := a.client.Do(req)
	if err != nil {
		return AIProviderTestResult{}, err
	}
	defer response.Body.Close()
	result := AIProviderTestResult{OK: response.StatusCode >= 200 && response.StatusCode < 300, Provider: config.Provider, Model: config.Model, LatencyMS: time.Since(started).Milliseconds()}
	if result.OK {
		result.Message = "连接成功，模型配置已可用。"
		return result, nil
	}
	result.Message = fmt.Sprintf("连接失败，HTTP %d", response.StatusCode)
	return result, errors.New(result.Message)
}

func defaultDataSourceConfigs() []DataSourceConfig {
	return []DataSourceConfig{
		{
			ID: "eastmoney", Name: "EastMoney", Enabled: true, BaseURL: "https://push2.eastmoney.com",
			Markets: []string{"A股", "ETF"}, Capabilities: []string{"实时行情", "批量报价", "历史 K 线", "基本面", "个股资金流", "个股新闻", "证券目录同步"},
			Description: "无需密钥。用于 A 股和 ETF 行情，并按需为当前分析股票获取基本面、个股资金流和新闻。",
		},
		{
			ID: "akshare", Name: "AKShare / AKTools", Enabled: false, BaseURL: "http://127.0.0.1:8080",
			Markets: []string{"A股"}, Capabilities: []string{"个股资金流备用"},
			Description: "无需密钥。连接用户本机 AKTools HTTP 服务，仅在东方财富个股资金流失败时备用；不会做全市场逐股抓取。",
		},
		{
			ID: "cninfo", Name: "巨潮资讯", Enabled: true, BaseURL: "https://www.cninfo.com.cn",
			Markets: []string{"A股"}, Capabilities: []string{"法定公告"},
			Description: "无需密钥。只为自选、持仓或当前查看股票按需查询法定信息披露公告。",
		},
		{
			ID: "tencent", Name: "腾讯财经", Enabled: true, BaseURL: "https://web.ifzq.gtimg.cn",
			Markets: []string{"A股", "ETF"}, Capabilities: []string{"历史 K 线备用"},
			Description: "无需密钥。仅在东方财富 K 线不可用时作为 A 股/ETF 备用来源。",
		},
		{
			ID: "tdx", Name: "通达信", Enabled: true, BaseURL: "https://hq.tdx.com.cn",
			Markets: []string{"A股", "ETF"}, Capabilities: []string{"历史 K 线备用"},
			Description: "无需密钥。通过通达信公开行情协议作为最后一层 A 股/ETF K 线备用源。",
		},
		{
			ID: "yfinance", Name: "Yahoo Finance", Enabled: false, BaseURL: "https://query1.finance.yahoo.com",
			Markets: []string{"美股", "港股"}, Capabilities: []string{"延迟行情", "日线报价"},
			Description: "无需密钥。启用后可为美股、港股拉取公开报价；供应商可能限流。",
		},
		{
			ID: "tushare", Name: "Tushare", Enabled: false, BaseURL: "http://api.tushare.pro", RequiresAPIKey: true,
			Markets: []string{"A股"}, Capabilities: []string{"收盘后日线", "财务", "复权因子", "交易日历"},
			Description: "需要 Tushare Token。只允许收盘后同步日线、财务、复权因子与交易日历，不参与盘中报价或实时刷新。",
		},
	}
}

func dataSourceKeychainService(id string) string {
	return "stock-analysis-desktop.data-source." + id
}

func (a *App) GetDataSourceConfigs() ([]DataSourceConfig, error) {
	defaults := defaultDataSourceConfigs()
	stored := map[string]DataSourceConfig{}
	var raw string
	var updatedAt string
	err := a.db.QueryRow(`SELECT value_json, updated_at FROM settings WHERE key=?`, dataSourceSettingKey).Scan(&raw, &updatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		var entries []DataSourceConfig
		if err := json.Unmarshal([]byte(raw), &entries); err != nil {
			return nil, err
		}
		for _, entry := range entries {
			stored[strings.ToLower(strings.TrimSpace(entry.ID))] = entry
		}
	}
	configs := make([]DataSourceConfig, 0, len(defaults))
	for _, fallback := range defaults {
		config := fallback
		if saved, ok := stored[config.ID]; ok {
			config.Enabled = saved.Enabled
			if strings.TrimSpace(saved.BaseURL) != "" {
				config.BaseURL = strings.TrimRight(strings.TrimSpace(saved.BaseURL), "/")
			}
		}
		config.APIKey = ""
		config.ClearAPIKey = false
		config.APIKeyConfigured = config.RequiresAPIKey && keychainSecretConfigured(dataSourceKeychainService(config.ID))
		config.UpdatedAt = updatedAt
		configs = append(configs, config)
	}
	return configs, nil
}

func (a *App) SaveDataSourceConfigs(input []DataSourceConfig) ([]DataSourceConfig, error) {
	defaults := defaultDataSourceConfigs()
	byID := map[string]DataSourceConfig{}
	for _, config := range input {
		id := strings.ToLower(strings.TrimSpace(config.ID))
		if id != "" {
			byID[id] = config
		}
	}
	saved := make([]DataSourceConfig, 0, len(defaults))
	for _, fallback := range defaults {
		config := fallback
		if candidate, ok := byID[config.ID]; ok {
			config.Enabled = candidate.Enabled
			if strings.TrimSpace(candidate.BaseURL) != "" {
				config.BaseURL = strings.TrimRight(strings.TrimSpace(candidate.BaseURL), "/")
			}
			if candidate.ClearAPIKey && config.RequiresAPIKey {
				if err := deleteKeychainSecret(dataSourceKeychainService(config.ID)); err != nil {
					return nil, err
				}
			}
			if strings.TrimSpace(candidate.APIKey) != "" && config.RequiresAPIKey {
				if err := saveKeychainSecret(dataSourceKeychainService(config.ID), candidate.APIKey); err != nil {
					return nil, err
				}
			}
		}
		parsed, err := url.Parse(config.BaseURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return nil, fmt.Errorf("%s base URL must be a valid http(s) URL", config.Name)
		}
		config.APIKey = ""
		config.ClearAPIKey = false
		config.APIKeyConfigured = config.RequiresAPIKey && keychainSecretConfigured(dataSourceKeychainService(config.ID))
		saved = append(saved, config)
	}
	payload, err := json.Marshal(saved)
	if err != nil {
		return nil, err
	}
	updatedAt := nowString()
	if _, err := a.db.Exec(`INSERT INTO settings(key, value_json, updated_at) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at`, dataSourceSettingKey, string(payload), updatedAt); err != nil {
		return nil, err
	}
	for index := range saved {
		saved[index].UpdatedAt = updatedAt
	}
	return saved, nil
}

func (a *App) dataSourceConfig(id string) (DataSourceConfig, error) {
	configs, err := a.GetDataSourceConfigs()
	if err != nil {
		return DataSourceConfig{}, err
	}
	for _, config := range configs {
		if config.ID == id {
			return config, nil
		}
	}
	return DataSourceConfig{}, fmt.Errorf("unknown data source: %s", id)
}

func (a *App) TestDataSource(id string) (DataSourceTestResult, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	config, err := a.dataSourceConfig(id)
	if err != nil {
		return DataSourceTestResult{}, err
	}
	result := DataSourceTestResult{ID: config.ID, Name: config.Name, CheckedAt: nowString()}
	if !config.Enabled {
		result.Status = "disabled"
		result.Message = "数据源当前未启用；保存并打开开关后再测试。"
		return result, nil
	}
	if config.RequiresAPIKey && !config.APIKeyConfigured {
		result.Status = "missing_key"
		result.Message = "缺少 API Key / Token；请先填写并保存。"
		return result, nil
	}
	started := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	switch config.ID {
	case "eastmoney":
		_, err = a.fetchEastMoneyQuote(ctx, Asset{ID: "health-eastmoney", Code: "000001", Name: "平安银行", Market: "A股", Exchange: "SZ"})
	case "akshare":
		_, err = a.fetchAKShareMoneyFlowEvidence(ctx, Asset{ID: "health-akshare", Code: "000001", Name: "平安银行", Market: "A股", Exchange: "SZ"})
	case "cninfo":
		_, err = a.cninfoOrgID(ctx, "000001")
	case "yfinance":
		_, err = a.fetchYahooQuote(ctx, Asset{ID: "health-yfinance", Code: "AAPL", Name: "Apple", Market: "美股", Exchange: "US"})
	case "tencent":
		_, err = a.fetchTencentKLines(ctx, Asset{ID: "health-tencent", Code: "000001", Name: "平安银行", Market: "A股", Exchange: "SZ"}, "日线", "", "")
	case "tdx":
		_, err = a.fetchTDXKLines(ctx, Asset{ID: "health-tdx", Code: "000001", Name: "平安银行", Market: "A股", Exchange: "SZ"}, "日线", "", "")
	case "tushare":
		if !isChinaAfterClose(time.Now()) {
			result.Status = "scheduled_only"
			result.Message = "Tushare 仅在 A 股收盘后运行日线、财务、复权因子和交易日历同步。"
			return result, nil
		}
		_, err = a.fetchTushareQuote(ctx, Asset{ID: "health-tushare", Code: "000001", Name: "平安银行", Market: "A股", Exchange: "SZ"})
	default:
		err = fmt.Errorf("%s adapter is not available", config.ID)
	}
	result.LatencyMS = time.Since(started).Milliseconds()
	if err != nil {
		result.Status = "error"
		result.Message = err.Error()
		return result, nil
	}
	result.OK = true
	result.Status = "ok"
	result.Message = "连接成功，已完成一次真实数据抓取验证。"
	return result, nil
}

func normalizeAIProviderConfig(config AIProviderConfig) (AIProviderConfig, error) {
	config.Provider = strings.ToLower(strings.TrimSpace(config.Provider))
	config.BaseURL = strings.TrimRight(strings.TrimSpace(config.BaseURL), "/")
	config.Model = strings.TrimSpace(config.Model)
	if config.Provider != "openai_compatible" && config.Provider != "deepseek_compatible" && config.Provider != "mimo_compatible" && config.Provider != "custom_compatible" && config.Provider != "ollama" {
		return AIProviderConfig{}, errors.New("provider must be openai_compatible, deepseek_compatible, mimo_compatible, custom_compatible, or ollama")
	}
	parsed, err := url.Parse(config.BaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return AIProviderConfig{}, errors.New("base URL must be a valid http(s) URL")
	}
	if config.Model == "" {
		return AIProviderConfig{}, errors.New("model is required")
	}
	return config, nil
}

func saveKeychainSecret(service, value string) error {
	command := exec.Command("security", "add-generic-password", "-U", "-s", service, "-a", "default", "-w", value)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("save API key to macOS Keychain: %s", strings.TrimSpace(string(output)))
	}
	return nil
}

func loadKeychainSecret(service string) (string, error) {
	output, err := exec.Command("security", "find-generic-password", "-s", service, "-a", "default", "-w").Output()
	if err != nil {
		return "", errors.New("API key is not configured in macOS Keychain")
	}
	return strings.TrimSpace(string(output)), nil
}

func deleteKeychainSecret(service string) error {
	if !keychainSecretConfigured(service) {
		return nil
	}
	output, err := exec.Command("security", "delete-generic-password", "-s", service, "-a", "default").CombinedOutput()
	if err != nil {
		return fmt.Errorf("delete API key from macOS Keychain: %s", strings.TrimSpace(string(output)))
	}
	return nil
}

func keychainSecretConfigured(service string) bool {
	_, err := loadKeychainSecret(service)
	return err == nil
}

func (a *App) SaveCorporateAction(action CorporateAction) (CorporateAction, error) {
	var err error
	action, err = normalizeCorporateAction(action)
	if err != nil {
		return CorporateAction{}, err
	}
	if _, err := a.assetByID(action.AssetID); err != nil {
		return CorporateAction{}, errors.New("asset does not exist")
	}
	if action.ID == "" {
		action.ID = fmt.Sprintf("CA-%d", time.Now().UnixNano())
	}
	tx, err := a.db.Begin()
	if err != nil {
		return CorporateAction{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := saveCorporateActionTx(tx, &action); err != nil {
		return CorporateAction{}, err
	}
	if err := tx.Commit(); err != nil {
		return CorporateAction{}, err
	}
	return action, nil
}

func saveCorporateActionTx(tx *sql.Tx, action *CorporateAction) error {
	if action.ID == "" {
		action.ID = fmt.Sprintf("CA-%d", time.Now().UnixNano())
	}
	if err := ensureAllAccountBasesForAssetTx(tx, action.AssetID); err != nil {
		return err
	}
	if err := applyActionTaxRuleTx(tx, action); err != nil {
		return err
	}
	if err := populateActionTaxPerShareTx(tx, action); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO corporate_actions(id, asset_id, action_type, action_date, cash_per_share, tax_amount, tax_per_share, tax_mode, tax_rule_id, tax_rate, split_ratio, note, updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		action.ID, action.AssetID, action.Type, action.Date, action.CashPerShare, action.TaxAmount, action.TaxPerShare, action.TaxMode, nullableString(action.TaxRuleID), action.TaxRate, action.SplitRatio, action.Note, nowString()); err != nil {
		return err
	}
	return rebuildPositionFromLedgerTx(tx, action.AssetID)
}

func (a *App) UpdateCorporateAction(action CorporateAction) (CorporateAction, error) {
	action.ID = strings.TrimSpace(action.ID)
	if action.ID == "" {
		return CorporateAction{}, errors.New("corporate action id is required")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return CorporateAction{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var assetID string
	if err := tx.QueryRow(`SELECT asset_id FROM corporate_actions WHERE id=?`, action.ID).Scan(&assetID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return CorporateAction{}, errors.New("corporate action does not exist")
		}
		return CorporateAction{}, err
	}
	if action.AssetID != "" && strings.TrimSpace(action.AssetID) != assetID {
		return CorporateAction{}, errors.New("corporate action asset cannot be changed")
	}
	action.AssetID = assetID
	action, err = normalizeCorporateAction(action)
	if err != nil {
		return CorporateAction{}, err
	}
	if err := applyActionTaxRuleTx(tx, &action); err != nil {
		return CorporateAction{}, err
	}
	if err := populateActionTaxPerShareTx(tx, &action); err != nil {
		return CorporateAction{}, err
	}
	if _, err := tx.Exec(`UPDATE corporate_actions SET action_type=?, action_date=?, cash_per_share=?, tax_amount=?, tax_per_share=?, tax_mode=?, tax_rule_id=?, tax_rate=?, split_ratio=?, note=?, updated_at=? WHERE id=?`,
		action.Type, action.Date, action.CashPerShare, action.TaxAmount, action.TaxPerShare, action.TaxMode, nullableString(action.TaxRuleID), action.TaxRate, action.SplitRatio, action.Note, nowString(), action.ID); err != nil {
		return CorporateAction{}, err
	}
	if err := rebuildPositionFromLedgerTx(tx, assetID); err != nil {
		return CorporateAction{}, err
	}
	if err := tx.Commit(); err != nil {
		return CorporateAction{}, err
	}
	return action, nil
}

func (a *App) RemoveCorporateAction(actionID string) (bool, error) {
	actionID = strings.TrimSpace(actionID)
	if actionID == "" {
		return false, errors.New("corporate action id is required")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var assetID string
	if err := tx.QueryRow(`SELECT asset_id FROM corporate_actions WHERE id=?`, actionID).Scan(&assetID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if _, err := tx.Exec(`DELETE FROM corporate_actions WHERE id=?`, actionID); err != nil {
		return false, err
	}
	if err := rebuildPositionFromLedgerTx(tx, assetID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func normalizeCorporateAction(action CorporateAction) (CorporateAction, error) {
	action.AssetID = strings.TrimSpace(action.AssetID)
	action.Type = strings.ToLower(strings.TrimSpace(action.Type))
	action.Date = strings.TrimSpace(action.Date)
	action.Note = strings.TrimSpace(action.Note)
	action.TaxMode = strings.ToLower(strings.TrimSpace(action.TaxMode))
	if action.AssetID == "" {
		return CorporateAction{}, errors.New("assetId is required")
	}
	if action.Type != "dividend" && action.Type != "split" {
		return CorporateAction{}, errors.New("type must be dividend or split")
	}
	if _, err := time.Parse("2006-01-02", action.Date); err != nil {
		return CorporateAction{}, errors.New("date must use YYYY-MM-DD")
	}
	if action.TaxAmount < 0 {
		return CorporateAction{}, errors.New("tax amount cannot be negative")
	}
	if action.Type == "dividend" {
		if action.CashPerShare <= 0 {
			return CorporateAction{}, errors.New("cash per share must be greater than zero")
		}
		action.SplitRatio = 1
		if action.TaxMode == "" {
			action.TaxMode = "manual"
		}
		if action.TaxMode != "manual" && action.TaxMode != "auto" {
			return CorporateAction{}, errors.New("tax mode must be manual or auto")
		}
		return action, nil
	}
	if action.SplitRatio <= 0 {
		return CorporateAction{}, errors.New("split ratio must be greater than zero")
	}
	action.CashPerShare = 0
	action.TaxAmount = 0
	action.TaxPerShare = 0
	action.TaxMode = "manual"
	action.TaxRuleID = ""
	action.TaxRate = 0
	return action, nil
}

func (a *App) GetAccountTransfers(assetID string) ([]AccountTransfer, error) {
	query := `SELECT id, asset_id, from_account, to_account, transfer_date, quantity, cost, fee, coalesce(note,'') FROM account_transfers`
	args := []any{}
	if assetID != "" {
		query += ` WHERE asset_id=?`
		args = append(args, assetID)
	}
	query += ` ORDER BY transfer_date DESC, id DESC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	transfers := []AccountTransfer{}
	for rows.Next() {
		var transfer AccountTransfer
		if err := rows.Scan(&transfer.ID, &transfer.AssetID, &transfer.FromAccount, &transfer.ToAccount, &transfer.Date, &transfer.Quantity, &transfer.Cost, &transfer.Fee, &transfer.Note); err != nil {
			return nil, err
		}
		transfers = append(transfers, transfer)
	}
	return transfers, rows.Err()
}

func (a *App) SaveAccountTransfer(transfer AccountTransfer) (AccountTransfer, error) {
	var err error
	transfer, err = normalizeAccountTransfer(transfer)
	if err != nil {
		return AccountTransfer{}, err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return AccountTransfer{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if transfer.Cost == 0 {
		source, err := accountPositionBeforeLedgerDateTx(tx, transfer.AssetID, transfer.FromAccount, transfer.Date)
		if err != nil {
			return AccountTransfer{}, err
		}
		if source.Quantity+1e-9 < transfer.Quantity {
			return AccountTransfer{}, errors.New("transfer quantity exceeds source account position on transfer date")
		}
		transfer.Cost = source.Cost
	}
	if transfer.ID == "" {
		transfer.ID = fmt.Sprintf("TR-%d", time.Now().UnixNano())
	}
	if _, err := tx.Exec(`INSERT INTO account_transfers(id, asset_id, from_account, to_account, transfer_date, quantity, cost, fee, note, updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, transfer.ID, transfer.AssetID, transfer.FromAccount, transfer.ToAccount, transfer.Date, transfer.Quantity, transfer.Cost, transfer.Fee, transfer.Note, nowString()); err != nil {
		return AccountTransfer{}, err
	}
	if err := rebuildPositionFromLedgerTx(tx, transfer.AssetID); err != nil {
		return AccountTransfer{}, err
	}
	if err := tx.Commit(); err != nil {
		return AccountTransfer{}, err
	}
	return transfer, nil
}

func (a *App) UpdateAccountTransfer(transfer AccountTransfer) (AccountTransfer, error) {
	transfer.ID = strings.TrimSpace(transfer.ID)
	if transfer.ID == "" {
		return AccountTransfer{}, errors.New("transfer id is required")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return AccountTransfer{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var assetID string
	if err := tx.QueryRow(`SELECT asset_id FROM account_transfers WHERE id=?`, transfer.ID).Scan(&assetID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AccountTransfer{}, errors.New("transfer does not exist")
		}
		return AccountTransfer{}, err
	}
	if transfer.AssetID != "" && transfer.AssetID != assetID {
		return AccountTransfer{}, errors.New("transfer asset cannot be changed")
	}
	transfer.AssetID = assetID
	transfer, err = normalizeAccountTransfer(transfer)
	if err != nil {
		return AccountTransfer{}, err
	}
	if transfer.Cost == 0 {
		source, err := accountPositionBeforeLedgerDateTx(tx, transfer.AssetID, transfer.FromAccount, transfer.Date)
		if err != nil {
			return AccountTransfer{}, err
		}
		if source.Quantity+1e-9 < transfer.Quantity {
			return AccountTransfer{}, errors.New("transfer quantity exceeds source account position on transfer date")
		}
		transfer.Cost = source.Cost
	}
	if _, err := tx.Exec(`UPDATE account_transfers SET from_account=?, to_account=?, transfer_date=?, quantity=?, cost=?, fee=?, note=?, updated_at=? WHERE id=?`, transfer.FromAccount, transfer.ToAccount, transfer.Date, transfer.Quantity, transfer.Cost, transfer.Fee, transfer.Note, nowString(), transfer.ID); err != nil {
		return AccountTransfer{}, err
	}
	if err := rebuildPositionFromLedgerTx(tx, assetID); err != nil {
		return AccountTransfer{}, err
	}
	if err := tx.Commit(); err != nil {
		return AccountTransfer{}, err
	}
	return transfer, nil
}

func (a *App) RemoveAccountTransfer(transferID string) (bool, error) {
	transferID = strings.TrimSpace(transferID)
	if transferID == "" {
		return false, errors.New("transfer id is required")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var assetID string
	if err := tx.QueryRow(`SELECT asset_id FROM account_transfers WHERE id=?`, transferID).Scan(&assetID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if _, err := tx.Exec(`DELETE FROM account_transfers WHERE id=?`, transferID); err != nil {
		return false, err
	}
	if err := rebuildPositionFromLedgerTx(tx, assetID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func normalizeAccountTransfer(transfer AccountTransfer) (AccountTransfer, error) {
	transfer.AssetID = strings.TrimSpace(transfer.AssetID)
	transfer.FromAccount = strings.TrimSpace(transfer.FromAccount)
	transfer.ToAccount = strings.TrimSpace(transfer.ToAccount)
	transfer.Date = strings.TrimSpace(transfer.Date)
	transfer.Note = strings.TrimSpace(transfer.Note)
	if transfer.AssetID == "" || transfer.FromAccount == "" || transfer.ToAccount == "" {
		return AccountTransfer{}, errors.New("assetId, fromAccount and toAccount are required")
	}
	if transfer.FromAccount == transfer.ToAccount {
		return AccountTransfer{}, errors.New("source and destination accounts must differ")
	}
	if _, err := time.Parse("2006-01-02", transfer.Date); err != nil {
		return AccountTransfer{}, errors.New("date must use YYYY-MM-DD")
	}
	if transfer.Quantity <= 0 || transfer.Cost < 0 || transfer.Fee < 0 {
		return AccountTransfer{}, errors.New("quantity must be greater than zero; cost and fee cannot be negative")
	}
	return transfer, nil
}

func saveTransactionTx(tx *sql.Tx, transaction Transaction) error {
	if transaction.ID == "" {
		transaction.ID = fmt.Sprintf("T-%d", time.Now().UnixNano())
	}
	if transaction.Account == "" {
		account, err := defaultAccountForAssetTx(tx, transaction.AssetID)
		if err != nil {
			return err
		}
		transaction.Account = account
	}
	if err := ensureAccountPositionBaseTx(tx, transaction.AssetID, transaction.Account); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO transactions(id, asset_id, side, trade_date, price, quantity, fee, account) VALUES(?,?,?,?,?,?,?,?)`,
		transaction.ID, transaction.AssetID, transaction.Side, transaction.Date, transaction.Price, transaction.Quantity, transaction.Fee, transaction.Account); err != nil {
		return err
	}
	return rebuildPositionFromLedgerTx(tx, transaction.AssetID)
}

func normalizeTransaction(transaction Transaction) (Transaction, error) {
	transaction.AssetID = strings.TrimSpace(transaction.AssetID)
	transaction.Side = strings.ToLower(strings.TrimSpace(transaction.Side))
	transaction.Date = strings.TrimSpace(transaction.Date)
	transaction.Account = strings.TrimSpace(transaction.Account)
	if transaction.AssetID == "" {
		return Transaction{}, errors.New("assetId is required")
	}
	if transaction.Side != "buy" && transaction.Side != "sell" {
		return Transaction{}, errors.New("side must be buy or sell")
	}
	if transaction.Price <= 0 || transaction.Quantity <= 0 || transaction.Fee < 0 {
		return Transaction{}, errors.New("price and quantity must be greater than zero, fee cannot be negative")
	}
	if transaction.Date == "" {
		transaction.Date = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", transaction.Date); err != nil {
		return Transaction{}, errors.New("date must use YYYY-MM-DD")
	}
	return transaction, nil
}

func ensurePositionBaseTx(tx *sql.Tx, assetID string) error {
	return ensureAccountPositionBaseTx(tx, assetID, "默认账户")
}

func ensureAllAccountBasesForAssetTx(tx *sql.Tx, assetID string) error {
	rows, err := tx.Query(`SELECT account FROM account_positions WHERE asset_id=?`, assetID)
	if err != nil {
		return err
	}
	accounts := []string{}
	for rows.Next() {
		var account string
		if err := rows.Scan(&account); err != nil {
			_ = rows.Close()
			return err
		}
		accounts = append(accounts, account)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, account := range accounts {
		if err := ensureAccountPositionBaseTx(tx, assetID, account); err != nil {
			return err
		}
	}
	return nil
}

func ensureAccountPositionBaseTx(tx *sql.Tx, assetID, account string) error {
	account = defaultString(strings.TrimSpace(account), "默认账户")
	var exists, eventCount int
	if err := tx.QueryRow(`SELECT COUNT(1) FROM account_position_bases WHERE asset_id=? AND account=?`, assetID, account).Scan(&exists); err != nil || exists > 0 {
		return err
	}
	if err := tx.QueryRow(`SELECT (SELECT COUNT(1) FROM transactions WHERE asset_id=? AND account=?) + (SELECT COUNT(1) FROM account_transfers WHERE asset_id=? AND (from_account=? OR to_account=?))`, assetID, account, assetID, account, account).Scan(&eventCount); err != nil || eventCount > 0 {
		return err
	}
	position := Position{}
	err := tx.QueryRow(`SELECT asset_id, account, quantity, cost, coalesce(stop_loss,0), coalesce(take_profit,0) FROM account_positions WHERE asset_id=? AND account=?`, assetID, account).
		Scan(&position.AssetID, &position.Account, &position.Quantity, &position.Cost, &position.StopLoss, &position.TakeProfit)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return upsertAccountPositionBaseTx(tx, position)
}

func defaultAccountForAssetTx(tx *sql.Tx, assetID string) (string, error) {
	rows, err := tx.Query(`SELECT account FROM account_positions WHERE asset_id=? ORDER BY account`, assetID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	accounts := []string{}
	for rows.Next() {
		var account string
		if err := rows.Scan(&account); err != nil {
			return "", err
		}
		accounts = append(accounts, account)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(accounts) == 1 {
		return accounts[0], nil
	}
	return "默认账户", nil
}

func upsertAccountPositionBaseTx(tx *sql.Tx, position Position) error {
	_, err := tx.Exec(`INSERT INTO account_position_bases(asset_id, account, quantity, cost, stop_loss, take_profit, updated_at) VALUES(?,?,?,?,?,?,?)
ON CONFLICT(asset_id, account) DO UPDATE SET quantity=excluded.quantity, cost=excluded.cost, stop_loss=excluded.stop_loss, take_profit=excluded.take_profit, updated_at=excluded.updated_at`,
		position.AssetID, defaultString(position.Account, "默认账户"), position.Quantity, position.Cost, nullZero(position.StopLoss), nullZero(position.TakeProfit), nowString())
	return err
}

func rebuildPositionFromLedgerTx(tx *sql.Tx, assetID string) error {
	accounts, err := accountKeysForAssetTx(tx, assetID)
	if err != nil {
		return err
	}
	aggregate := Position{AssetID: assetID}
	activeAccounts := 0
	for _, account := range accounts {
		state, err := calculateAccountLedgerStateTx(tx, assetID, account)
		if err != nil {
			return err
		}
		if state.Position.Quantity == 0 {
			if _, err := tx.Exec(`DELETE FROM account_positions WHERE asset_id=? AND account=?`, assetID, account); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(`INSERT INTO account_positions(asset_id, account, quantity, cost, stop_loss, take_profit, updated_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT(asset_id, account) DO UPDATE SET quantity=excluded.quantity, cost=excluded.cost, stop_loss=excluded.stop_loss, take_profit=excluded.take_profit, updated_at=excluded.updated_at`, state.Position.AssetID, state.Position.Account, state.Position.Quantity, state.Position.Cost, nullZero(state.Position.StopLoss), nullZero(state.Position.TakeProfit), nowString()); err != nil {
			return err
		}
		aggregate.Cost = (aggregate.Cost*aggregate.Quantity + state.Position.Cost*state.Position.Quantity) / (aggregate.Quantity + state.Position.Quantity)
		aggregate.Quantity += state.Position.Quantity
		aggregate.StopLoss = state.Position.StopLoss
		aggregate.TakeProfit = state.Position.TakeProfit
		aggregate.Account = state.Position.Account
		activeAccounts++
	}
	if aggregate.Quantity == 0 {
		_, err := tx.Exec(`DELETE FROM positions WHERE asset_id=?`, assetID)
		return err
	}
	if activeAccounts > 1 {
		aggregate.Account = "多账户"
	}
	_, err = tx.Exec(`INSERT INTO positions(asset_id, quantity, cost, account, stop_loss, take_profit, updated_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT(asset_id) DO UPDATE SET quantity=excluded.quantity, cost=excluded.cost, account=excluded.account, stop_loss=excluded.stop_loss, take_profit=excluded.take_profit, updated_at=excluded.updated_at`, aggregate.AssetID, aggregate.Quantity, aggregate.Cost, aggregate.Account, nullZero(aggregate.StopLoss), nullZero(aggregate.TakeProfit), nowString())
	return err
}

func accountKeysForAssetTx(tx *sql.Tx, assetID string) ([]string, error) {
	rows, err := tx.Query(`SELECT account FROM account_positions WHERE asset_id=? UNION SELECT account FROM account_position_bases WHERE asset_id=? UNION SELECT account FROM transactions WHERE asset_id=? UNION SELECT from_account FROM account_transfers WHERE asset_id=? UNION SELECT to_account FROM account_transfers WHERE asset_id=?`, assetID, assetID, assetID, assetID, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := []string{}
	for rows.Next() {
		var account string
		if err := rows.Scan(&account); err != nil {
			return nil, err
		}
		accounts = append(accounts, defaultString(account, "默认账户"))
	}
	return accounts, rows.Err()
}

// accountPositionBeforeLedgerDateTx reconstructs the source account just before
// a transfer date. Same-day stock splits are effective before transfers; cash
// dividends do not change the position and are intentionally ignored here.
func accountPositionBeforeLedgerDateTx(tx *sql.Tx, assetID, account, beforeDate string) (Position, error) {
	position := Position{AssetID: assetID, Account: account}
	err := tx.QueryRow(`SELECT asset_id, account, quantity, cost, coalesce(stop_loss,0), coalesce(take_profit,0) FROM account_position_bases WHERE asset_id=? AND account=?`, assetID, account).Scan(&position.AssetID, &position.Account, &position.Quantity, &position.Cost, &position.StopLoss, &position.TakeProfit)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Position{}, err
	}

	actions, err := corporateActionsTx(tx, assetID, true)
	if err != nil {
		return Position{}, err
	}
	transactions, err := transactionsTx(tx, assetID, true)
	if err != nil {
		return Position{}, err
	}
	transfers, err := accountTransfersForAccountTx(tx, assetID, account)
	if err != nil {
		return Position{}, err
	}

	events := make([]ledgerEvent, 0, len(actions)+len(transactions)+len(transfers))
	for index := range actions {
		action := actions[index]
		if action.Date > beforeDate || (action.Date == beforeDate && action.Type != "split") {
			continue
		}
		if action.Type == "split" {
			events = append(events, ledgerEvent{Date: action.Date, Order: 0, ID: action.ID, Action: &action})
		}
	}
	for index := range transactions {
		transaction := transactions[index]
		if transaction.Account == account && transaction.Date < beforeDate {
			events = append(events, ledgerEvent{Date: transaction.Date, Order: 3, ID: transaction.ID, Transaction: &transaction})
		}
	}
	for index := range transfers {
		transfer := transfers[index]
		if transfer.Date < beforeDate {
			events = append(events, ledgerEvent{Date: transfer.Date, Order: 2, ID: transfer.ID, Transfer: &transfer})
		}
	}
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].Date != events[j].Date {
			return events[i].Date < events[j].Date
		}
		if events[i].Order != events[j].Order {
			return events[i].Order < events[j].Order
		}
		return events[i].ID < events[j].ID
	})
	for _, event := range events {
		if event.Action != nil {
			if position.Quantity > 0 {
				position.Quantity *= event.Action.SplitRatio
				position.Cost /= event.Action.SplitRatio
			}
			continue
		}
		if event.Transfer != nil {
			if event.Transfer.FromAccount == account {
				if event.Transfer.Quantity > position.Quantity+1e-9 {
					return Position{}, fmt.Errorf("transfer %s exceeds source account position", event.Transfer.ID)
				}
				position.Quantity = maxFloat(0, position.Quantity-event.Transfer.Quantity)
			} else {
				newQuantity := position.Quantity + event.Transfer.Quantity
				position.Cost = (position.Cost*position.Quantity + event.Transfer.Cost*event.Transfer.Quantity + event.Transfer.Fee) / newQuantity
				position.Quantity = newQuantity
			}
			continue
		}
		if event.Transaction.Side == "sell" {
			if event.Transaction.Quantity > position.Quantity+1e-9 {
				return Position{}, fmt.Errorf("transaction %s sells more than the available position", event.Transaction.ID)
			}
			position.Quantity = maxFloat(0, position.Quantity-event.Transaction.Quantity)
			continue
		}
		newQuantity := position.Quantity + event.Transaction.Quantity
		position.Cost = (position.Cost*position.Quantity + event.Transaction.Price*event.Transaction.Quantity + event.Transaction.Fee) / newQuantity
		position.Quantity = newQuantity
	}
	return position, nil
}

func accountTransfersForAccountTx(tx *sql.Tx, assetID, account string) ([]AccountTransfer, error) {
	rows, err := tx.Query(`SELECT id, asset_id, from_account, to_account, transfer_date, quantity, cost, fee, coalesce(note,'') FROM account_transfers WHERE asset_id=? AND (from_account=? OR to_account=?) ORDER BY transfer_date ASC, id ASC`, assetID, account, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	transfers := []AccountTransfer{}
	for rows.Next() {
		var transfer AccountTransfer
		if err := rows.Scan(&transfer.ID, &transfer.AssetID, &transfer.FromAccount, &transfer.ToAccount, &transfer.Date, &transfer.Quantity, &transfer.Cost, &transfer.Fee, &transfer.Note); err != nil {
			return nil, err
		}
		transfers = append(transfers, transfer)
	}
	return transfers, rows.Err()
}

func populateActionTaxPerShareTx(tx *sql.Tx, action *CorporateAction) error {
	action.TaxPerShare = 0
	if action.Type != "dividend" || action.TaxAmount == 0 {
		return nil
	}
	accounts, err := accountKeysForAssetTx(tx, action.AssetID)
	if err != nil {
		return err
	}
	totalQuantity := 0.0
	for _, account := range accounts {
		position, err := accountPositionBeforeLedgerDateTx(tx, action.AssetID, account, action.Date)
		if err != nil {
			return err
		}
		totalQuantity += position.Quantity
	}
	if totalQuantity <= 0 {
		return errors.New("dividend action has no eligible holdings on action date")
	}
	action.TaxPerShare = action.TaxAmount / totalQuantity
	return nil
}

func applyActionTaxRuleTx(tx *sql.Tx, action *CorporateAction) error {
	if action.Type != "dividend" || action.TaxMode != "auto" {
		return nil
	}
	var market string
	if err := tx.QueryRow(`SELECT market FROM assets WHERE id=?`, action.AssetID).Scan(&market); err != nil {
		return err
	}
	var rule DividendTaxRule
	var enabled int
	err := tx.QueryRow(`SELECT id, name, market, rate, coalesce(effective_from,''), coalesce(effective_to,''), enabled
FROM dividend_tax_rules
WHERE enabled=1 AND (market=? OR market='全部')
  AND (effective_from IS NULL OR effective_from='' OR effective_from<=?)
  AND (effective_to IS NULL OR effective_to='' OR effective_to>=?)
ORDER BY CASE WHEN market=? THEN 0 ELSE 1 END, effective_from DESC, name ASC
LIMIT 1`, market, action.Date, action.Date, market).Scan(&rule.ID, &rule.Name, &rule.Market, &rule.Rate, &rule.EffectiveFrom, &rule.EffectiveTo, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		action.TaxRuleID = ""
		action.TaxRate = 0
		action.TaxAmount = 0
		return nil
	}
	if err != nil {
		return err
	}
	accounts, err := accountKeysForAssetTx(tx, action.AssetID)
	if err != nil {
		return err
	}
	totalQuantity := 0.0
	for _, account := range accounts {
		position, err := accountPositionBeforeLedgerDateTx(tx, action.AssetID, account, action.Date)
		if err != nil {
			return err
		}
		totalQuantity += position.Quantity
	}
	action.TaxRuleID = rule.ID
	action.TaxRate = rule.Rate
	action.TaxAmount = totalQuantity * action.CashPerShare * rule.Rate
	return nil
}

func (a *App) ledgerStates() (map[string]ledgerState, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.Query(`SELECT asset_id FROM account_positions UNION SELECT asset_id FROM account_position_bases UNION SELECT asset_id FROM transactions UNION SELECT asset_id FROM account_transfers`)
	if err != nil {
		return nil, err
	}
	assetIDs := []string{}
	for rows.Next() {
		var assetID string
		if err := rows.Scan(&assetID); err != nil {
			return nil, err
		}
		assetIDs = append(assetIDs, assetID)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	states := map[string]ledgerState{}
	for _, assetID := range assetIDs {
		accounts, err := accountKeysForAssetTx(tx, assetID)
		if err != nil {
			return nil, err
		}
		aggregate := ledgerState{Position: Position{AssetID: assetID, Account: "多账户"}}
		for _, account := range accounts {
			state, err := calculateAccountLedgerStateTx(tx, assetID, account)
			if err != nil {
				return nil, err
			}
			aggregate.RealizedPnl += state.RealizedPnl
			aggregate.DividendIncome += state.DividendIncome
			if state.CorporateActionCount > aggregate.CorporateActionCount {
				aggregate.CorporateActionCount = state.CorporateActionCount
			}
			aggregate.Position.Cost = (aggregate.Position.Cost*aggregate.Position.Quantity + state.Position.Cost*state.Position.Quantity) / maxFloat(aggregate.Position.Quantity+state.Position.Quantity, 1)
			aggregate.Position.Quantity += state.Position.Quantity
		}
		aggregate.RealizedPnl = round2(aggregate.RealizedPnl)
		aggregate.DividendIncome = round2(aggregate.DividendIncome)
		states[assetID] = aggregate
	}
	return states, rows.Err()
}

func calculateAccountLedgerStateTx(tx *sql.Tx, assetID, account string) (ledgerState, error) {
	state := ledgerState{Position: Position{AssetID: assetID, Account: account}}
	baseErr := tx.QueryRow(`SELECT asset_id, account, quantity, cost, coalesce(stop_loss,0), coalesce(take_profit,0) FROM account_position_bases WHERE asset_id=? AND account=?`, assetID, account).Scan(&state.Position.AssetID, &state.Position.Account, &state.Position.Quantity, &state.Position.Cost, &state.Position.StopLoss, &state.Position.TakeProfit)
	if baseErr != nil && !errors.Is(baseErr, sql.ErrNoRows) {
		return ledgerState{}, baseErr
	}
	actions, err := corporateActionsTx(tx, assetID, true)
	if err != nil {
		return ledgerState{}, err
	}
	rows, err := tx.Query(`SELECT id, asset_id, side, trade_date, price, quantity, fee, coalesce(account,'默认账户') FROM transactions WHERE asset_id=? AND account=? ORDER BY trade_date ASC, id ASC`, assetID, account)
	if err != nil {
		return ledgerState{}, err
	}
	transactions := []Transaction{}
	for rows.Next() {
		var transaction Transaction
		if err := rows.Scan(&transaction.ID, &transaction.AssetID, &transaction.Side, &transaction.Date, &transaction.Price, &transaction.Quantity, &transaction.Fee, &transaction.Account); err != nil {
			_ = rows.Close()
			return ledgerState{}, err
		}
		transactions = append(transactions, transaction)
	}
	if err := rows.Close(); err != nil {
		return ledgerState{}, err
	}
	transferRows, err := tx.Query(`SELECT id, asset_id, from_account, to_account, transfer_date, quantity, cost, fee, coalesce(note,'') FROM account_transfers WHERE asset_id=? AND (from_account=? OR to_account=?) ORDER BY transfer_date ASC, id ASC`, assetID, account, account)
	if err != nil {
		return ledgerState{}, err
	}
	transfers := []AccountTransfer{}
	for transferRows.Next() {
		var transfer AccountTransfer
		if err := transferRows.Scan(&transfer.ID, &transfer.AssetID, &transfer.FromAccount, &transfer.ToAccount, &transfer.Date, &transfer.Quantity, &transfer.Cost, &transfer.Fee, &transfer.Note); err != nil {
			_ = transferRows.Close()
			return ledgerState{}, err
		}
		transfers = append(transfers, transfer)
	}
	if err := transferRows.Close(); err != nil {
		return ledgerState{}, err
	}
	events := make([]ledgerEvent, 0, len(actions)+len(transactions)+len(transfers))
	for index := range actions {
		action := actions[index]
		order := 1
		if action.Type == "split" {
			order = 0
		}
		events = append(events, ledgerEvent{Date: action.Date, Order: order, ID: action.ID, Action: &action})
	}
	for index := range transactions {
		transaction := transactions[index]
		events = append(events, ledgerEvent{Date: transaction.Date, Order: 3, ID: transaction.ID, Transaction: &transaction})
	}
	for index := range transfers {
		transfer := transfers[index]
		events = append(events, ledgerEvent{Date: transfer.Date, Order: 2, ID: transfer.ID, Transfer: &transfer})
	}
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].Date != events[j].Date {
			return events[i].Date < events[j].Date
		}
		if events[i].Order != events[j].Order {
			return events[i].Order < events[j].Order
		}
		return events[i].ID < events[j].ID
	})
	for _, event := range events {
		if event.Action != nil {
			state.CorporateActionCount++
			if event.Action.Type == "split" && state.Position.Quantity > 0 {
				state.Position.Quantity *= event.Action.SplitRatio
				state.Position.Cost /= event.Action.SplitRatio
			}
			if event.Action.Type == "dividend" {
				state.DividendIncome += state.Position.Quantity * (event.Action.CashPerShare - event.Action.TaxPerShare)
			}
			continue
		}
		if event.Transfer != nil {
			transfer := event.Transfer
			if transfer.FromAccount == account {
				if transfer.Quantity > state.Position.Quantity+1e-9 {
					return ledgerState{}, fmt.Errorf("transfer %s exceeds source account position", transfer.ID)
				}
				state.Position.Quantity = maxFloat(0, state.Position.Quantity-transfer.Quantity)
			} else {
				newQuantity := state.Position.Quantity + transfer.Quantity
				state.Position.Cost = (state.Position.Cost*state.Position.Quantity + transfer.Cost*transfer.Quantity + transfer.Fee) / newQuantity
				state.Position.Quantity = newQuantity
			}
			continue
		}
		transaction := event.Transaction
		if transaction.Side == "sell" {
			if transaction.Quantity > state.Position.Quantity+1e-9 {
				return ledgerState{}, fmt.Errorf("transaction %s sells more than the available position", transaction.ID)
			}
			state.RealizedPnl += transaction.Price*transaction.Quantity - transaction.Fee - state.Position.Cost*transaction.Quantity
			state.Position.Quantity = maxFloat(0, state.Position.Quantity-transaction.Quantity)
			continue
		}
		newQuantity := state.Position.Quantity + transaction.Quantity
		state.Position.Cost = (state.Position.Cost*state.Position.Quantity + transaction.Price*transaction.Quantity + transaction.Fee) / newQuantity
		state.Position.Quantity = newQuantity
	}
	state.RealizedPnl, state.DividendIncome = round2(state.RealizedPnl), round2(state.DividendIncome)
	return state, nil
}

func maxFloat(left, right float64) float64 {
	if left > right {
		return left
	}
	return right
}

func transactionsTx(tx *sql.Tx, assetID string, ascending bool) ([]Transaction, error) {
	direction := "DESC"
	if ascending {
		direction = "ASC"
	}
	rows, err := tx.Query(`SELECT id, asset_id, side, trade_date, price, quantity, fee, coalesce(account,'默认账户') FROM transactions WHERE asset_id=? ORDER BY trade_date `+direction+`, id `+direction, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	transactions := []Transaction{}
	for rows.Next() {
		var transaction Transaction
		if err := rows.Scan(&transaction.ID, &transaction.AssetID, &transaction.Side, &transaction.Date, &transaction.Price, &transaction.Quantity, &transaction.Fee, &transaction.Account); err != nil {
			return nil, err
		}
		transactions = append(transactions, transaction)
	}
	return transactions, rows.Err()
}

func corporateActionsTx(tx *sql.Tx, assetID string, ascending bool) ([]CorporateAction, error) {
	direction := "DESC"
	if ascending {
		direction = "ASC"
	}
	rows, err := tx.Query(`SELECT id, asset_id, action_type, action_date, cash_per_share, tax_amount, tax_per_share, tax_mode, coalesce(tax_rule_id,''), tax_rate, split_ratio, coalesce(note,'') FROM corporate_actions WHERE asset_id=? ORDER BY action_date `+direction+`, id `+direction, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	actions := []CorporateAction{}
	for rows.Next() {
		var action CorporateAction
		if err := rows.Scan(&action.ID, &action.AssetID, &action.Type, &action.Date, &action.CashPerShare, &action.TaxAmount, &action.TaxPerShare, &action.TaxMode, &action.TaxRuleID, &action.TaxRate, &action.SplitRatio, &action.Note); err != nil {
			return nil, err
		}
		actions = append(actions, action)
	}
	return actions, rows.Err()
}

func (a *App) GetHoldingRiskAlerts() ([]HoldingRiskAlert, error) {
	portfolio, err := a.GetPortfolio()
	if err != nil {
		return nil, err
	}
	alerts := make([]HoldingRiskAlert, 0, len(portfolio.Positions))
	for _, row := range portfolio.Positions {
		level := "neutral"
		action := "继续持有"
		anomaly := "未触发明显异动"
		if row.RiskState == "high" {
			level = "high"
			action = "清仓警戒"
			anomaly = "接近止损或单日异常下跌"
		} else if row.RiskState == "medium" {
			level = "medium"
			action = "减仓观察"
			anomaly = "接近止盈区间"
		} else if row.RiskState == "opportunity" {
			level = "opportunity"
			action = "加仓观察"
			anomaly = "涨幅较强，等待回踩确认"
		}
		alerts = append(alerts, HoldingRiskAlert{
			ID: row.Asset.ID + "-risk", Asset: row.Asset, Level: level, Action: action, Price: row.Quote.Price, ChangePercent: row.Quote.ChangePercent,
			Anomaly: anomaly,
			Basis: []string{
				row.RiskReason,
				fmt.Sprintf("持仓盈亏 %.2f%%", row.PnlPercent),
				fmt.Sprintf("当前价 %.2f，成本 %.2f", row.Quote.Price, row.Position.Cost),
			},
			Trigger:      "接近止损/止盈、单日涨跌幅异常或持仓盈亏偏离时触发。",
			Invalidation: "价格重新回到成本安全垫上方，且成交量和板块风险未继续恶化。",
			UpdatedAt:    nowString(),
		})
	}
	return alerts, nil
}

func (a *App) GetHotRecommendations(market string) ([]HotRecommendation, error) {
	market = defaultString(strings.TrimSpace(market), "A股")
	snapshot, err := a.GetMarketSnapshot(market)
	if err != nil {
		return nil, err
	}
	candidates := a.researchCandidates(snapshot)
	recommendations := make([]HotRecommendation, 0, len(candidates))
	for _, candidate := range candidates {
		recommendations = append(recommendations, HotRecommendation{
			ID: fmt.Sprintf("hot-%s", candidate.Asset.ID), Rank: candidate.Rank, Asset: candidate.Asset,
			HeatScore: candidate.Score, ChangePercent: candidate.ChangePercent, MoneyFlow: 0,
			Reason: candidate.Reason, Risk: candidate.Risk, Action: candidate.Action, Tags: candidate.Tags,
		})
	}
	return recommendations, nil
}

func (a *App) GetQuote(asset Asset) (Quote, error) {
	if quote, ok := a.cachedQuote(asset.ID); ok && !isExpired(quote.CacheExpireAt) && (asset.Market == "基金" || isQuoteFresh(quote.FetchedAt)) {
		quote.Cached = true
		return quote, nil
	}
	config, configErr := a.GetRealtimeRefreshConfig()
	if configErr != nil {
		config = normalizeRefreshConfig(RealtimeRefreshConfig{})
	}
	quote, err := a.refreshQuoteWithConfig(asset, config)
	if err != nil {
		if mcpQuotes, mcpErr := a.fetchMCPQuotes(context.Background(), []Asset{asset}); mcpErr == nil {
			if mcpQuote, ok := mcpQuotes[asset.ID]; ok {
				if saveErr := a.saveQuote(mcpQuote); saveErr == nil {
					return mcpQuote, nil
				}
			}
		}
		if stale, ok := a.cachedQuote(asset.ID); ok {
			stale.Cached = true
			stale.Source = staleSource(stale.Source)
			return stale, nil
		}
		return Quote{}, fmt.Errorf("%s real-time quote unavailable: %w", asset.ID, err)
	}
	if err := a.saveQuote(quote); err != nil {
		return quote, err
	}
	return quote, nil
}

func (a *App) GetQuotes(assetIDs []string) (QuoteBatchResult, error) {
	assets := make([]Asset, 0, len(assetIDs))
	seen := map[string]bool{}
	for _, assetID := range assetIDs {
		assetID = strings.TrimSpace(assetID)
		if assetID == "" || seen[assetID] {
			continue
		}
		seen[assetID] = true
		asset, err := a.assetByID(assetID)
		if err != nil {
			return QuoteBatchResult{}, err
		}
		assets = append(assets, asset)
	}
	if len(assets) == 0 {
		return QuoteBatchResult{Quotes: map[string]Quote{}, Errors: map[string]string{}, Source: "cache", FetchedAt: nowString()}, nil
	}
	config, err := a.GetRealtimeRefreshConfig()
	if err != nil {
		config = normalizeRefreshConfig(RealtimeRefreshConfig{})
	}
	quotes, failures := a.refreshQuotesWithConfig(assets, config)
	missing := make([]Asset, 0, len(failures))
	for _, asset := range assets {
		if _, ok := quotes[asset.ID]; !ok {
			missing = append(missing, asset)
		}
	}
	if len(missing) > 0 {
		if mcpQuotes, mcpErr := a.fetchMCPQuotes(context.Background(), missing); mcpErr == nil {
			for assetID, quote := range mcpQuotes {
				quotes[assetID] = quote
				delete(failures, assetID)
				_ = a.saveQuote(quote)
			}
		}
	}
	result := QuoteBatchResult{Quotes: quotes, Errors: failures, FetchedAt: nowString(), Source: joinQuoteSources(quotes)}
	if result.Source == "" {
		result.Source = "cache"
	}
	return result, nil
}

func (a *App) GetKLines(assetID string, period string, start string, end string) ([]KLine, error) {
	if assetID == "" {
		return nil, errors.New("assetId is required")
	}
	if start == "" {
		start = time.Now().AddDate(-1, 0, 0).Format("2006-01-02")
	}
	asset, err := a.assetByID(assetID)
	if err != nil {
		return nil, err
	}
	rows, cached := a.cachedKLines(assetID, period, start, end)
	staleRows := rows
	if !cached {
		rows, err = a.fetchKLinesWithSources(context.Background(), asset, period, start, end)
		if err != nil {
			if len(staleRows) > 0 {
				for index := range staleRows {
					staleRows[index].Cached = true
					staleRows[index].Source = staleSource(staleRows[index].Source)
				}
				return staleRows, nil
			}
			return nil, fmt.Errorf("%s K-line unavailable: %w", asset.ID, err)
		}
	}
	if isLiveDailyPeriod(period) && isChinaMarketOpen() {
		if quote, quoteErr := a.GetQuote(asset); quoteErr == nil {
			rows = mergeLiveQuoteIntoDailyKLine(rows, quote)
		}
	}
	if err := a.saveKLines(assetID, period, rows); err != nil {
		return rows, err
	}
	return rows, nil
}

func isQuoteFresh(fetchedAt string) bool {
	parsed, err := time.Parse(time.RFC3339, fetchedAt)
	return err == nil && time.Since(parsed) < 15*time.Second
}

func isLiveDailyPeriod(period string) bool {
	return strings.EqualFold(strings.TrimSpace(period), "日线") || strings.EqualFold(strings.TrimSpace(period), "101")
}

func isChinaMarketOpen() bool {
	now := time.Now().In(time.FixedZone("CST", 8*60*60))
	if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
		return false
	}
	minutes := now.Hour()*60 + now.Minute()
	return minutes >= 9*60+15 && minutes <= 15*60+5
}

func mergeLiveQuoteIntoDailyKLine(rows []KLine, quote Quote) []KLine {
	if quote.Price <= 0 || quote.TradingDay == "" {
		return rows
	}
	open := quote.Open
	if open <= 0 {
		open = quote.PrevClose
	}
	if open <= 0 {
		open = quote.Price
	}
	live := KLine{AssetID: quote.AssetID, Date: quote.TradingDay, Open: open, High: maxFloat(quote.High, quote.Price), Low: quote.Low, Close: quote.Price, Amount: quote.Amount, Source: quote.Source + "+live-daily", FetchedAt: quote.FetchedAt, TradingDay: quote.TradingDay, Cached: false, CacheExpireAt: quote.CacheExpireAt}
	if live.Low <= 0 {
		live.Low = quote.Price
	}
	if len(rows) > 0 && rows[len(rows)-1].Date == live.Date {
		live.Volume = rows[len(rows)-1].Volume
		rows[len(rows)-1] = live
		return rows
	}
	return append(rows, live)
}

func (a *App) GetIndicators(assetID string, period string, indicators []string) (json.RawMessage, error) {
	payload, err := a.analysisPayload(assetID, period)
	if err != nil {
		return nil, err
	}
	payload["indicators"] = indicators
	return a.runSidecar("indicators", payload)
}

func (a *App) GetSignals(assetID string, period string) (json.RawMessage, error) {
	payload, err := a.analysisPayload(assetID, period)
	if err != nil {
		return nil, err
	}
	raw, err := a.runSidecar("signals", payload)
	if err != nil {
		return nil, err
	}
	_ = a.persistSignals(assetID, raw)
	return raw, nil
}

func (a *App) RunBacktest(cfg map[string]any) (json.RawMessage, error) {
	assetID, _ := cfg["assetId"].(string)
	if assetID == "" {
		assetID = "300750.SZ"
	}
	payload, err := a.analysisPayload(assetID, "日线")
	if err != nil {
		return nil, err
	}
	payload["strategyConfig"] = cfg
	raw, err := a.runSidecar("backtest", payload)
	if err != nil {
		return nil, err
	}
	_ = a.persistBacktest(assetID, cfg, raw)
	return raw, nil
}

func (a *App) AnalyzeStock(assetID string) (json.RawMessage, error) {
	if assetID == "" {
		assetID = "300750.SZ"
	}
	asset, err := a.assetByID(assetID)
	if err != nil {
		return nil, err
	}
	if _, err := a.refreshQuoteNow(asset); err != nil {
		return nil, err
	}
	payload, err := a.analysisPayload(assetID, "日线")
	if err != nil {
		return nil, err
	}
	research, _ := a.GetResearchItems(assetID)
	payload["researchItems"] = research
	evidenceContext, evidenceErr := a.GetStockEvidence(assetID, false)
	if evidenceErr != nil {
		return nil, evidenceErr
	}
	payload["evidenceContext"] = evidenceContext
	if position, ok := a.positionByAssetID(assetID); ok {
		payload["position"] = position
	}
	raw, err := a.runSidecar("stock_report", payload)
	if err != nil {
		return nil, err
	}
	if err := a.persistReport(assetID, "stock", raw); err != nil {
		return nil, err
	}
	if err := a.persistAnalysisSnapshot(assetID, raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func (a *App) refreshQuoteNow(asset Asset) (Quote, error) {
	return a.GetQuote(asset)
}

func (a *App) AnalyzePortfolio() (json.RawMessage, error) {
	positions, err := a.listPositions()
	if err != nil {
		return nil, err
	}
	assets := make([]Asset, 0, len(positions))
	assetIDs := make([]string, 0, len(positions))
	for _, position := range positions {
		asset, assetErr := a.assetByID(position.AssetID)
		if assetErr != nil {
			return nil, assetErr
		}
		assets = append(assets, asset)
		assetIDs = append(assetIDs, asset.ID)
	}
	quotes := map[string]Quote{}
	batch, quoteErr := a.GetQuotes(assetIDs)
	if quoteErr == nil {
		quotes = batch.Quotes
	}
	return a.runSidecar("portfolio_report", map[string]any{"assets": assets, "positions": positions, "quotes": quotes})
}

func (a *App) GetResearchItems(assetID string) ([]ResearchItem, error) {
	args := []any{}
	query := `SELECT id, coalesce(asset_id,''), type, title, summary, impact, coalesce(url,''), coalesce(published_at,''), source,
		coalesce(event_type,''), coalesce(relevance,0), coalesce(dedup_key,'') FROM research_items`
	if assetID != "" {
		query += ` WHERE asset_id=?`
		args = append(args, assetID)
	}
	query += ` ORDER BY published_at DESC, id LIMIT 100`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ResearchItem, 0)
	for rows.Next() {
		var item ResearchItem
		if err := rows.Scan(&item.ID, &item.AssetID, &item.Type, &item.Title, &item.Summary, &item.Impact, &item.URL, &item.PublishedAt, &item.Source, &item.EventType, &item.Relevance, &item.DedupKey); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *App) CreateAlertRule(rule AlertRule) (AlertRule, error) {
	rule.AssetID = strings.TrimSpace(rule.AssetID)
	rule.RuleType = strings.TrimSpace(rule.RuleType)
	if rule.AssetID == "" {
		return AlertRule{}, errors.New("assetId is required")
	}
	if _, err := a.assetByID(rule.AssetID); err != nil {
		return AlertRule{}, errors.New("asset does not exist")
	}
	validTypes := map[string]bool{"price_above": true, "price_below": true, "change_percent": true, "volume_change": true}
	if !validTypes[rule.RuleType] {
		return AlertRule{}, errors.New("unsupported alert rule type")
	}
	if rule.Threshold <= 0 {
		return AlertRule{}, errors.New("threshold must be greater than zero")
	}
	if rule.ID == "" {
		rule.ID = fmt.Sprintf("alert-%d", time.Now().UnixNano())
	}
	if !rule.Enabled {
		rule.Enabled = true
	}
	_, err := a.db.Exec(`INSERT INTO alert_rules(id, asset_id, rule_type, threshold, enabled) VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET asset_id=excluded.asset_id, rule_type=excluded.rule_type, threshold=excluded.threshold, enabled=excluded.enabled`, rule.ID, rule.AssetID, rule.RuleType, rule.Threshold, boolInt(rule.Enabled))
	return rule, err
}

func (a *App) GetAlertRules(assetID string) ([]AlertRule, error) {
	query := `SELECT id, asset_id, rule_type, threshold, enabled FROM alert_rules`
	args := []any{}
	if assetID != "" {
		query += ` WHERE asset_id=?`
		args = append(args, assetID)
	}
	query += ` ORDER BY created_at DESC, id DESC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := []AlertRule{}
	for rows.Next() {
		var rule AlertRule
		var enabled int
		if err := rows.Scan(&rule.ID, &rule.AssetID, &rule.RuleType, &rule.Threshold, &enabled); err != nil {
			return nil, err
		}
		rule.Enabled = enabled != 0
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

func (a *App) RemoveAlertRule(ruleID string) (bool, error) {
	if ruleID == "" {
		return false, errors.New("id is required")
	}
	result, err := a.db.Exec(`DELETE FROM alert_rules WHERE id=?`, ruleID)
	if err != nil {
		return false, err
	}
	changed, _ := result.RowsAffected()
	return changed > 0, nil
}

func (a *App) GetTasks() ([]Task, error) {
	rows, err := a.db.Query(`SELECT id, name, type, status, schedule, channel, coalesce(next_run_at,'') FROM tasks ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := []Task{}
	for rows.Next() {
		var task Task
		if err := rows.Scan(&task.ID, &task.Name, &task.Type, &task.Status, &task.Schedule, &task.Channel, &task.NextRunAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

func (a *App) GetRealtimeRefreshConfig() (RealtimeRefreshConfig, error) {
	var enabled int
	var tradingOnly int
	var alertOnRisk int
	var sessionsJSON string
	var sourcesJSON string
	config := RealtimeRefreshConfig{}
	err := a.db.QueryRow(`SELECT enabled, scope, interval_seconds, trading_sessions_json, source_priority_json, retry_times, cache_ttl_seconds, refresh_on_trading_days_only, alert_on_risk, updated_at FROM realtime_refresh_config WHERE id='default'`).
		Scan(&enabled, &config.Scope, &config.IntervalSeconds, &sessionsJSON, &sourcesJSON, &config.RetryTimes, &config.CacheTtlSeconds, &tradingOnly, &alertOnRisk, &config.UpdatedAt)
	if err != nil {
		return RealtimeRefreshConfig{}, err
	}
	config.Enabled = enabled == 1
	config.TradingDayOnly = tradingOnly == 1
	config.RefreshOnTradingDaysOnly = config.TradingDayOnly
	config.AlertOnRisk = alertOnRisk == 1
	_ = json.Unmarshal([]byte(sessionsJSON), &config.TradingSessions)
	_ = json.Unmarshal([]byte(sourcesJSON), &config.SourcePriority)
	return normalizeRefreshConfig(config), nil
}

func (a *App) SaveRealtimeRefreshConfig(config RealtimeRefreshConfig) (RealtimeRefreshConfig, error) {
	config = normalizeRefreshConfig(config)
	sessionsJSON, _ := json.Marshal(config.TradingSessions)
	sourcesJSON, _ := json.Marshal(config.SourcePriority)
	config.UpdatedAt = nowString()
	_, err := a.db.Exec(`INSERT INTO realtime_refresh_config(id, enabled, scope, interval_seconds, trading_sessions_json, source_priority_json, retry_times, cache_ttl_seconds, refresh_on_trading_days_only, alert_on_risk, updated_at)
VALUES('default',?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET enabled=excluded.enabled, scope=excluded.scope, interval_seconds=excluded.interval_seconds, trading_sessions_json=excluded.trading_sessions_json, source_priority_json=excluded.source_priority_json, retry_times=excluded.retry_times, cache_ttl_seconds=excluded.cache_ttl_seconds, refresh_on_trading_days_only=excluded.refresh_on_trading_days_only, alert_on_risk=excluded.alert_on_risk, updated_at=excluded.updated_at`,
		boolInt(config.Enabled), config.Scope, config.IntervalSeconds, string(sessionsJSON), string(sourcesJSON), config.RetryTimes, config.CacheTtlSeconds, boolInt(config.RefreshOnTradingDaysOnly), boolInt(config.AlertOnRisk), config.UpdatedAt)
	if err != nil {
		return RealtimeRefreshConfig{}, err
	}
	if err := a.restartRealtimeScheduler(); err != nil {
		return RealtimeRefreshConfig{}, err
	}
	return config, nil
}

func (a *App) GetRefreshStatus() (RefreshStatus, error) {
	config, err := a.GetRealtimeRefreshConfig()
	if err != nil {
		return RefreshStatus{}, err
	}
	page, _ := a.GetTaskLogs(TaskLogQuery{Page: 1, PageSize: 1, TaskID: "task-realtime-refresh"})
	var latest TaskRun
	if len(page.Rows) > 0 {
		latest = page.Rows[0]
	}
	a.refreshMu.Lock()
	running := a.refreshRunning
	nextRunAt := a.refreshNextRun
	a.refreshMu.Unlock()
	mode := "idle"
	if running {
		mode = "manual"
	} else if config.Enabled {
		mode = "scheduled"
	}
	if nextRunAt == "" && config.Enabled {
		nextRunAt = time.Now().Add(time.Duration(config.IntervalSeconds) * time.Second).Format(time.RFC3339)
	}
	lastRunAt := latest.FinishedAt
	if lastRunAt == "" {
		lastRunAt = latest.StartedAt
	}
	message := latest.Message
	if message == "" {
		if config.Enabled {
			message = "实时抓取已启用，等待下一次调度。"
		} else {
			message = "实时抓取已暂停，当前只使用手动刷新。"
		}
	}
	source := latest.Source
	if source == "" {
		source = strings.Join(config.SourcePriority, " + ")
	}
	return RefreshStatus{
		Enabled: config.Enabled, Running: config.Enabled || running, Mode: mode, Scope: config.Scope, LastRunAt: lastRunAt, NextRunAt: nextRunAt,
		RefreshedAssets: latest.SuccessCount, FailedAssets: latest.FailureCount, Source: source, Cached: strings.Contains(strings.ToLower(source), "cache"),
		Message: message, InTradingSession: inRefreshWindow(config, time.Now()), SourcePriority: config.SourcePriority, Disclaimer: disclaimer,
	}, nil
}

func (a *App) RunRefreshNow(scope string) (TaskRun, error) {
	config, err := a.GetRealtimeRefreshConfig()
	if err != nil {
		return TaskRun{}, err
	}
	scope = defaultString(strings.TrimSpace(scope), config.Scope)
	if !validRefreshScope(scope) {
		scope = "positions"
	}
	if !a.beginRefreshRun() {
		return TaskRun{ID: fmt.Sprintf("run-%d", time.Now().UnixNano()), TaskID: "task-realtime-refresh", TaskName: "自选/持仓行情刷新", Scope: scope, Status: "running", StartedAt: nowString(), Message: "刷新任务已在运行，请稍后再试。"}, nil
	}
	defer a.endRefreshRun()

	start := time.Now()
	run := TaskRun{
		ID:        fmt.Sprintf("run-%d", start.UnixNano()),
		TaskID:    "task-realtime-refresh",
		TaskName:  "自选/持仓行情刷新",
		Scope:     scope,
		Status:    "success",
		StartedAt: start.Format(time.RFC3339),
		Message:   "已刷新 Quote、市场快照、持仓风险提示和热股推荐。",
	}
	assets, err := a.refreshAssets(scope)
	if err != nil {
		run.Status = "failed"
		run.FailureCount = 1
		run.FailedCount = 1
		run.FailureReason = err.Error()
		run.Message = "刷新范围读取失败。"
		run.FinishedAt = time.Now().Format(time.RFC3339)
		run.DurationMS = time.Since(start).Milliseconds()
		run.Source = strings.Join(config.SourcePriority, " + ")
		_ = a.insertTaskRun(run, map[string]any{"disclaimer": disclaimer})
		return run, err
	}
	quotes, quoteFailures := a.refreshQuotesWithConfig(assets, config)
	sourceHits := map[string]bool{}
	failures := []string{}
	for assetID, quote := range quotes {
		_ = assetID
		run.SuccessCount++
		sourceHits[quote.Source] = true
	}
	for assetID, reason := range quoteFailures {
		run.FailureCount++
		failures = append(failures, fmt.Sprintf("%s: %s", assetID, reason))
	}
	if _, err := a.GetMarketSnapshot("A股"); err != nil {
		run.FailureCount++
		failures = append(failures, "market snapshot: "+err.Error())
	}
	if _, err := a.GetHoldingRiskAlerts(); err != nil {
		run.FailureCount++
		failures = append(failures, "holding risk alerts: "+err.Error())
	}
	if _, err := a.GetHotRecommendations("A股"); err != nil {
		run.FailureCount++
		failures = append(failures, "hot recommendations: "+err.Error())
	}
	run.FailedCount = run.FailureCount
	run.Source = joinSourceHits(sourceHits)
	if run.Source == "" {
		run.Source = strings.Join(config.SourcePriority, " + ")
	}
	if len(assets) == 0 {
		run.Message = "没有符合刷新范围的标的，未发起公网报价请求。"
	} else if run.FailureCount > 0 {
		run.Status = "failed"
		if run.SuccessCount > 0 {
			run.Status = "success"
			run.Message = "部分标的刷新失败，已使用最近一次真实缓存或返回明确错误。"
		} else {
			run.Message = "标的刷新失败，前端应继续使用缓存或明确错误。"
		}
		run.FailureReason = strings.Join(failures, "; ")
	}
	run.FinishedAt = time.Now().Format(time.RFC3339)
	run.DurationMS = time.Since(start).Milliseconds()
	if err := a.insertTaskRun(run, map[string]any{"scope": scope, "sources": config.SourcePriority, "failures": failures, "disclaimer": disclaimer}); err != nil {
		return run, err
	}
	status := "done"
	if run.Status == "failed" {
		status = "failed"
	}
	_, _ = a.db.Exec(`UPDATE tasks SET status=?, next_run_at=? WHERE id=?`, status, a.nextRefreshTime(config), "task-realtime-refresh")
	return run, nil
}

func (a *App) GetTaskLogs(query TaskLogQuery) (TaskLogPage, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize <= 0 || query.PageSize > 100 {
		query.PageSize = 20
	}
	args := []any{}
	clauses := []string{"1=1"}
	if query.TaskID != "" {
		clauses = append(clauses, "task_id=?")
		args = append(args, query.TaskID)
	}
	if query.Status != "" {
		clauses = append(clauses, "status=?")
		args = append(args, query.Status)
	}
	where := strings.Join(clauses, " AND ")
	var total int
	if err := a.db.QueryRow(`SELECT COUNT(1) FROM task_runs WHERE `+where, args...).Scan(&total); err != nil {
		return TaskLogPage{}, err
	}
	args = append(args, query.PageSize, (query.Page-1)*query.PageSize)
	rows, err := a.db.Query(`SELECT id, task_id, coalesce(task_name,''), coalesce(scope,''), status, started_at, coalesce(finished_at,''), coalesce(message,''), duration_ms, coalesce(source,''), success_count, failure_count, coalesce(failure_reason,'') FROM task_runs WHERE `+where+` ORDER BY started_at DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return TaskLogPage{}, err
	}
	defer rows.Close()
	page := TaskLogPage{Total: total, Page: query.Page, PageSize: query.PageSize}
	for rows.Next() {
		var run TaskRun
		if err := rows.Scan(&run.ID, &run.TaskID, &run.TaskName, &run.Scope, &run.Status, &run.StartedAt, &run.FinishedAt, &run.Message, &run.DurationMS, &run.Source, &run.SuccessCount, &run.FailureCount, &run.FailureReason); err != nil {
			return TaskLogPage{}, err
		}
		if run.TaskName == "" {
			run.TaskName = run.TaskID
		}
		run.FailedCount = run.FailureCount
		page.Rows = append(page.Rows, run)
	}
	return page, rows.Err()
}

func (a *App) RunTask(taskID string) (TaskRun, error) {
	if taskID == "" {
		return TaskRun{}, errors.New("taskId is required")
	}
	if taskID == "task-realtime-refresh" {
		return a.RunRefreshNow("")
	}
	start := time.Now()
	run := TaskRun{ID: fmt.Sprintf("run-%d", start.UnixNano()), TaskID: taskID, TaskName: a.taskName(taskID), Status: "success", StartedAt: start.Format(time.RFC3339), Message: "任务已手动执行", Source: "local-rules"}
	switch taskID {
	case "task-close":
		_, _ = a.AnalyzePortfolio()
	case "task-risk":
		alerts, _ := a.GetHoldingRiskAlerts()
		run.SuccessCount = len(alerts)
	case "task-analysis-evidence":
		assets, syncErr := a.trackedEvidenceAssets()
		if syncErr != nil {
			run.Status = "failed"
			run.FailureCount = 1
			run.FailureReason = syncErr.Error()
			run.Message = "读取自选和持仓范围失败。"
			break
		}
		run.Scope = "watchlist+positions"
		run.Source = "analysis_evidence_cache"
		failures := make([]string, 0)
		for _, asset := range assets {
			context, evidenceErr := a.GetStockEvidence(asset.ID, false)
			if evidenceErr != nil {
				run.FailureCount++
				failures = append(failures, asset.ID+": "+evidenceErr.Error())
				continue
			}
			if context.Coverage.CoveredDimensions == 0 {
				run.FailureCount++
				failures = append(failures, asset.ID+": no available evidence dimensions")
				continue
			}
			run.SuccessCount++
		}
		run.FailedCount = run.FailureCount
		if len(failures) > 0 {
			run.FailureReason = strings.Join(failures, "; ")
			if run.SuccessCount == 0 {
				run.Status = "failed"
			}
		}
		run.Message = fmt.Sprintf("已按 SQLite 跟踪范围同步 %d 个 A 股标的，失败 %d 个；未扫描全市场。", run.SuccessCount, run.FailureCount)
	case "task-health":
		_, _ = a.GetMarketSnapshot("A股")
		run.SuccessCount = 1
	case "task-market-catalog":
		result, syncErr := a.SyncMarketCatalog(context.Background())
		if syncErr != nil {
			run.Status = "failed"
			run.FailureCount = 1
			run.FailedCount = 1
			run.FailureReason = syncErr.Error()
			run.Message = "证券主数据同步失败：" + syncErr.Error()
		} else {
			run.SuccessCount = result.Upserted
			run.Source = result.Source
			run.Message = result.Message
		}
	case "task-tushare-eod":
		result, syncErr := a.SyncTushareEOD(context.Background())
		if syncErr != nil {
			run.Status = "failed"
			run.FailureCount = 1
			run.FailedCount = 1
			run.FailureReason = syncErr.Error()
			run.Message = "Tushare 收盘后同步失败：" + syncErr.Error()
		} else {
			run.SuccessCount = result.Upserted
			run.Source = result.Source
			run.Message = result.Message
		}
	default:
		_, _ = a.GetTasks()
	}
	run.FinishedAt = time.Now().Format(time.RFC3339)
	run.DurationMS = time.Since(start).Milliseconds()
	err := a.insertTaskRun(run, map[string]any{"disclaimer": disclaimer})
	if err == nil {
		taskStatus := "done"
		if run.Status == "failed" {
			taskStatus = "failed"
		}
		_, _ = a.db.Exec(`UPDATE tasks SET status=? WHERE id=?`, taskStatus, taskID)
	}
	return run, err
}

func (a *App) ExportReport(assetID string, format string) (json.RawMessage, error) {
	if format != "markdown" && format != "html" && format != "pdf" {
		return nil, errors.New("format must be markdown, html or pdf")
	}
	report, err := a.AnalyzeStock(defaultString(assetID, "300750.SZ"))
	if err != nil {
		return nil, err
	}
	portfolio, err := a.AnalyzePortfolio()
	if err != nil {
		return nil, err
	}
	backtest, err := a.RunBacktest(map[string]any{"assetId": defaultString(assetID, "300750.SZ"), "strategy": "ma-cross"})
	if err != nil {
		return nil, err
	}
	payload := map[string]json.RawMessage{"stockReport": report, "portfolioReport": portfolio, "backtest": backtest}
	return a.runSidecar("export_markdown", payload)
}

func (a *App) restartRealtimeScheduler() error {
	config, err := a.GetRealtimeRefreshConfig()
	if err != nil {
		return err
	}
	a.refreshMu.Lock()
	if a.refreshStop != nil {
		close(a.refreshStop)
		a.refreshStop = nil
	}
	a.refreshNextRun = ""
	if config.Enabled {
		stop := make(chan struct{})
		a.refreshStop = stop
		a.refreshNextRun = a.nextRefreshTime(config)
		go a.refreshLoop(stop)
	}
	a.refreshMu.Unlock()
	return nil
}

func (a *App) stopRealtimeScheduler() {
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	if a.refreshStop != nil {
		close(a.refreshStop)
		a.refreshStop = nil
	}
	a.refreshNextRun = ""
}

func (a *App) refreshLoop(stop <-chan struct{}) {
	for {
		config, err := a.GetRealtimeRefreshConfig()
		if err != nil || !config.Enabled {
			return
		}
		interval := time.Duration(config.IntervalSeconds) * time.Second
		if interval < 15*time.Second {
			interval = 15 * time.Second
		}
		a.setRefreshNext(time.Now().Add(interval).Format(time.RFC3339))
		timer := time.NewTimer(interval)
		select {
		case <-stop:
			timer.Stop()
			return
		case <-timer.C:
			config, err := a.GetRealtimeRefreshConfig()
			if err == nil && config.Enabled && inRefreshWindow(config, time.Now()) {
				_, _ = a.RunRefreshNow(config.Scope)
			}
		}
	}
}

func (a *App) setRefreshNext(value string) {
	a.refreshMu.Lock()
	a.refreshNextRun = value
	a.refreshMu.Unlock()
}

func (a *App) beginRefreshRun() bool {
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	if a.refreshRunning {
		return false
	}
	a.refreshRunning = true
	return true
}

func (a *App) endRefreshRun() {
	a.refreshMu.Lock()
	a.refreshRunning = false
	a.refreshMu.Unlock()
}

func (a *App) nextRefreshTime(config RealtimeRefreshConfig) string {
	seconds := config.IntervalSeconds
	if seconds < 15 {
		seconds = 15
	}
	return time.Now().Add(time.Duration(seconds) * time.Second).Format(time.RFC3339)
}

func (a *App) refreshAssets(scope string) ([]Asset, error) {
	switch scope {
	case "watchlist":
		return a.assetsFromQuery(`SELECT DISTINCT a.id, a.code, a.name, a.market, a.exchange, coalesce(a.industry,''), coalesce(a.pinyin,'') FROM assets a JOIN watchlist_items w ON w.asset_id=a.id ORDER BY a.market, a.code`)
	case "positions":
		return a.assetsFromQuery(`SELECT DISTINCT a.id, a.code, a.name, a.market, a.exchange, coalesce(a.industry,''), coalesce(a.pinyin,'') FROM assets a JOIN positions p ON p.asset_id=a.id ORDER BY a.market, a.code`)
	case "all":
		return a.SearchAssets("", "")
	default:
		return nil, fmt.Errorf("unsupported refresh scope: %s", scope)
	}
}

func (a *App) trackedEvidenceAssets() ([]Asset, error) {
	return a.assetsFromQuery(`
		SELECT DISTINCT a.id, a.code, a.name, a.market, a.exchange, coalesce(a.industry,''), coalesce(a.pinyin,'')
		FROM assets a
		WHERE a.market='A股' AND (
			a.id IN (SELECT asset_id FROM watchlist_items)
			OR a.id IN (SELECT asset_id FROM positions)
		)
		ORDER BY a.exchange, a.code`)
}

func (a *App) assetsFromQuery(query string) ([]Asset, error) {
	rows, err := a.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	assets := []Asset{}
	for rows.Next() {
		var asset Asset
		if err := rows.Scan(&asset.ID, &asset.Code, &asset.Name, &asset.Market, &asset.Exchange, &asset.Industry, &asset.Pinyin); err != nil {
			return nil, err
		}
		assets = append(assets, asset)
	}
	return assets, rows.Err()
}

func (a *App) refreshQuoteWithConfig(asset Asset, config RealtimeRefreshConfig) (Quote, error) {
	quotes, failures := a.refreshQuotesWithConfig([]Asset{asset}, config)
	if quote, ok := quotes[asset.ID]; ok {
		return quote, nil
	}
	if reason := failures[asset.ID]; reason != "" {
		return Quote{}, errors.New(reason)
	}
	return Quote{}, errors.New("no quote source returned data")
}

// refreshQuotesWithConfig returns only fresh upstream prices or previously
// persisted real-data cache. It never creates synthetic market prices.
func (a *App) refreshQuotesWithConfig(assets []Asset, config RealtimeRefreshConfig) (map[string]Quote, map[string]string) {
	config = normalizeRefreshConfig(config)
	quotes := map[string]Quote{}
	failures := map[string]string{}
	pending := append([]Asset(nil), assets...)
	for _, source := range config.SourcePriority {
		if len(pending) == 0 {
			break
		}
		next := make([]Asset, 0, len(pending))
		switch source {
		case "eastmoney":
			batch := map[string]Quote{}
			var batchErr error
			regularAssets := make([]Asset, 0, len(pending))
			for _, asset := range pending {
				if asset.Market != "基金" {
					regularAssets = append(regularAssets, asset)
					continue
				}
				if cached, ok := a.cachedQuote(asset.ID); ok && !isExpired(cached.CacheExpireAt) {
					cached.Cached = true
					batch[asset.ID] = cached
					continue
				}
				quote, fundErr := a.fetchEastMoneyFundQuote(context.Background(), asset)
				if fundErr != nil {
					failures[asset.ID] = fundErr.Error()
					continue
				}
				batch[asset.ID] = quote
			}
			if len(regularAssets) > 0 {
				regularBatch, regularErr := a.fetchEastMoneyQuotes(context.Background(), regularAssets)
				batchErr = regularErr
				for assetID, quote := range regularBatch {
					batch[assetID] = quote
				}
			}
			if batchErr != nil && len(regularAssets) > 0 {
				// Keep the EastMoney batch as the primary source. Some edge nodes
				// intermittently close multi-secid requests, so one Tencent batch
				// request can complete the whole portfolio without returning to N
				// individual quote requests.
				if backup, backupErr := a.fetchTencentQuotes(context.Background(), regularAssets); backupErr == nil {
					for assetID, quote := range backup {
						batch[assetID] = quote
					}
					batchErr = nil
				} else {
					batchErr = fmt.Errorf("EastMoney batch failed: %v; Tencent batch failed: %w", batchErr, backupErr)
				}
			}
			for _, asset := range pending {
				if quote, ok := batch[asset.ID]; ok {
					quote.CacheExpireAt = refreshExpire(config.CacheTtlSeconds)
					if saveErr := a.saveQuote(quote); saveErr == nil {
						quotes[asset.ID] = quote
						continue
					} else {
						failures[asset.ID] = saveErr.Error()
					}
				}
				if batchErr != nil {
					failures[asset.ID] = batchErr.Error()
				} else if failures[asset.ID] == "" {
					failures[asset.ID] = "EastMoney did not return this security"
				}
				next = append(next, asset)
			}
		case "yfinance":
			for _, asset := range pending {
				quote, err := a.fetchYahooQuote(context.Background(), asset)
				if err == nil {
					quote.CacheExpireAt = refreshExpire(config.CacheTtlSeconds)
					if saveErr := a.saveQuote(quote); saveErr == nil {
						quotes[asset.ID] = quote
						continue
					} else {
						err = saveErr
					}
				}
				failures[asset.ID] = err.Error()
				next = append(next, asset)
			}
		case "cache":
			for _, asset := range pending {
				if cached, ok := a.cachedQuote(asset.ID); ok {
					cached.Cached = true
					cached.Source = staleSource(cached.Source)
					quotes[asset.ID] = cached
					continue
				}
				if failures[asset.ID] == "" {
					failures[asset.ID] = "no local real-data cache"
				}
			}
		default:
			for _, asset := range pending {
				failures[asset.ID] = fmt.Sprintf("%s is not a real-time quote source", source)
				next = append(next, asset)
			}
		}
		pending = next
	}
	for assetID := range quotes {
		delete(failures, assetID)
	}
	return quotes, failures
}

func (a *App) insertTaskRun(run TaskRun, metadata any) error {
	run.FailedCount = run.FailureCount
	payload, _ := json.Marshal(metadata)
	_, err := a.db.Exec(`INSERT INTO task_runs(id, task_id, task_name, scope, status, started_at, finished_at, message, duration_ms, source, success_count, failure_count, failure_reason, metadata_json) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		run.ID, run.TaskID, run.TaskName, run.Scope, run.Status, run.StartedAt, nullEmpty(run.FinishedAt), run.Message, run.DurationMS, run.Source, run.SuccessCount, run.FailureCount, run.FailureReason, string(payload))
	return err
}

func (a *App) taskName(taskID string) string {
	var name string
	if err := a.db.QueryRow(`SELECT name FROM tasks WHERE id=?`, taskID).Scan(&name); err == nil {
		return name
	}
	return taskID
}

func (a *App) assetByID(assetID string) (Asset, error) {
	var asset Asset
	err := a.db.QueryRow(`SELECT id, code, name, market, exchange, coalesce(industry,''), coalesce(pinyin,'') FROM assets WHERE id=?`, assetID).Scan(&asset.ID, &asset.Code, &asset.Name, &asset.Market, &asset.Exchange, &asset.Industry, &asset.Pinyin)
	return asset, err
}

func (a *App) listPositions() ([]Position, error) {
	rows, err := a.db.Query(`SELECT asset_id, quantity, cost, coalesce(account,''), coalesce(stop_loss,0), coalesce(take_profit,0) FROM positions ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	positions := []Position{}
	for rows.Next() {
		var position Position
		if err := rows.Scan(&position.AssetID, &position.Quantity, &position.Cost, &position.Account, &position.StopLoss, &position.TakeProfit); err != nil {
			return nil, err
		}
		positions = append(positions, position)
	}
	return positions, rows.Err()
}

func (a *App) positionByAssetID(assetID string) (Position, bool) {
	var position Position
	err := a.db.QueryRow(`SELECT asset_id, quantity, cost, coalesce(account,''), coalesce(stop_loss,0), coalesce(take_profit,0) FROM positions WHERE asset_id=?`, assetID).Scan(&position.AssetID, &position.Quantity, &position.Cost, &position.Account, &position.StopLoss, &position.TakeProfit)
	return position, err == nil
}

func (a *App) analysisPayload(assetID string, period string) (map[string]any, error) {
	asset, err := a.assetByID(assetID)
	if err != nil {
		return nil, err
	}
	quote, err := a.GetQuote(asset)
	if err != nil {
		return nil, err
	}
	klines, err := a.GetKLines(assetID, period, "", "")
	if err != nil {
		return nil, err
	}
	return map[string]any{"assetId": assetID, "period": period, "asset": asset, "quote": quote, "klines": klines}, nil
}

func (a *App) runSidecar(command string, payload any) (json.RawMessage, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, a.cfg.Python, a.cfg.SidecarPath, command)
	cmd.Stdin = bytes.NewReader(body)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("sidecar timeout: %w", ctx.Err())
	}
	if err != nil && stdout.Len() == 0 {
		return nil, fmt.Errorf("sidecar failed: %w %s", err, stderr.String())
	}
	var envelope sidecarEnvelope
	if decodeErr := json.Unmarshal(stdout.Bytes(), &envelope); decodeErr != nil {
		return nil, fmt.Errorf("sidecar returned invalid json: %w: %s", decodeErr, stdout.String())
	}
	if envelope.Error != nil {
		return nil, errors.New(envelope.Error.Message + ": " + envelope.Error.Detail)
	}
	return envelope.Data, nil
}

func (a *App) fetchEastMoneyQuote(ctx context.Context, asset Asset) (Quote, error) {
	quotes, err := a.fetchEastMoneyQuotes(ctx, []Asset{asset})
	if err != nil {
		return Quote{}, err
	}
	quote, ok := quotes[asset.ID]
	if !ok {
		return Quote{}, errors.New("EastMoney did not return this security")
	}
	return quote, nil
}

// fetchEastMoneyQuotes uses EastMoney's ulist endpoint so a watchlist or
// portfolio refresh becomes one network request (two only when secids exceed
// the conservative batch limit) instead of one request per asset.
func (a *App) fetchEastMoneyQuotes(ctx context.Context, assets []Asset) (map[string]Quote, error) {
	quotes := map[string]Quote{}
	bySecID := map[string]Asset{}
	secids := make([]string, 0, len(assets))
	for _, asset := range assets {
		if asset.Market != "A股" && asset.Market != "ETF" {
			continue
		}
		secid := secID(asset)
		if secid == "" {
			continue
		}
		bySecID[secid] = asset
		secids = append(secids, secid)
	}
	if len(secids) == 0 {
		return quotes, errors.New("EastMoney batch quote supports A股/ETF only")
	}
	config, err := a.dataSourceConfig("eastmoney")
	if err != nil {
		return nil, err
	}
	if !config.Enabled {
		return nil, errors.New("EastMoney data source is disabled")
	}
	values := url.Values{}
	values.Set("ut", "bd1d9ddb04089700cf9c27f6f7426281")
	values.Set("fltt", "2")
	values.Set("invt", "2")
	values.Set("secids", strings.Join(secids, ","))
	values.Set("fields", "f12,f13,f14,f2,f17,f18,f15,f16,f6,f8,f9,f23,f4,f3,f124")
	endpoint := strings.TrimRight(config.BaseURL, "/") + "/api/qt/ulist.np/get?" + values.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124 Safari/537.36")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", "https://quote.eastmoney.com/")
	// EastMoney's ulist edge occasionally closes Go's reused HTTP/2 stream.
	// A short-lived HTTP/1.1 request is more stable for the 1-2 batch calls.
	req.Close = true
	batchClient := &http.Client{Timeout: a.client.Timeout, Transport: &http.Transport{ForceAttemptHTTP2: false, DisableKeepAlives: true}}
	resp, err := batchClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("eastmoney batch quote http %d", resp.StatusCode)
	}
	var result struct {
		Data struct {
			Diff []map[string]any `json:"diff"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if len(result.Data.Diff) == 0 {
		return nil, errors.New("empty EastMoney batch quote response")
	}
	now, tradingDay, expire := marketTimes()
	for _, row := range result.Data.Diff {
		code := strings.TrimSpace(str(row["f12"]))
		exchange := int(number(row["f13"]))
		secid := fmt.Sprintf("%d.%s", exchange, code)
		asset, ok := bySecID[secid]
		if !ok {
			continue
		}
		price := number(row["f2"])
		previous := number(row["f18"])
		change := number(row["f4"])
		if change == 0 && previous != 0 {
			change = price - previous
		}
		quoteTradingDay := tradingDayFromUnix(number(row["f124"]), tradingDay)
		quotes[asset.ID] = Quote{
			AssetID: asset.ID, Price: round2(price), Open: round2(number(row["f17"])), PrevClose: round2(previous), Change: round2(change), ChangePercent: round2(number(row["f3"])),
			High: round2(number(row["f15"])), Low: round2(number(row["f16"])), Amount: round2(number(row["f6"]) / 100000000), Turnover: round2(number(row["f8"])),
			PE: round2(number(row["f9"])), PB: round2(number(row["f23"])), Source: "eastmoney", FetchedAt: now, TradingDay: quoteTradingDay, Cached: false, CacheExpireAt: expire,
		}
	}
	return quotes, nil
}

func (a *App) fetchTencentQuotes(ctx context.Context, assets []Asset) (map[string]Quote, error) {
	config, err := a.dataSourceConfig("tencent")
	if err != nil {
		return nil, err
	}
	if !config.Enabled {
		return nil, errors.New("Tencent data source is disabled")
	}
	bySymbol := map[string]Asset{}
	symbols := make([]string, 0, len(assets))
	for _, asset := range assets {
		if asset.Market != "A股" && asset.Market != "ETF" {
			continue
		}
		prefix := "sz"
		if strings.EqualFold(asset.Exchange, "SH") {
			prefix = "sh"
		}
		symbol := prefix + asset.Code
		bySymbol[symbol] = asset
		symbols = append(symbols, symbol)
	}
	if len(symbols) == 0 {
		return nil, errors.New("Tencent batch quote supports A股/ETF only")
	}
	endpoint := "https://qt.gtimg.cn/q=" + url.QueryEscape(strings.Join(symbols, ","))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		return nil, fmt.Errorf("Tencent batch quote http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	now, tradingDay, expire := marketTimes()
	quotes := map[string]Quote{}
	for _, statement := range strings.Split(string(body), ";") {
		statement = strings.TrimSpace(statement)
		if !strings.HasPrefix(statement, "v_") || !strings.Contains(statement, "=") {
			continue
		}
		parts := strings.SplitN(statement, "=", 2)
		symbol := strings.TrimPrefix(parts[0], "v_")
		asset, ok := bySymbol[symbol]
		if !ok {
			continue
		}
		value := strings.Trim(parts[1], "\"")
		fields := strings.Split(value, "~")
		if len(fields) < 6 {
			continue
		}
		price, previous := parseFloat(fields[3]), parseFloat(fields[4])
		if price <= 0 {
			continue
		}
		change := price - previous
		changePercent := float64(0)
		if previous > 0 {
			changePercent = change / previous * 100
		}
		quoteTradingDay := tradingDay
		if len(fields) > 30 {
			quoteTradingDay = tradingDayFromTencentTimestamp(fields[30], tradingDay)
		}
		quote := Quote{AssetID: asset.ID, Price: round2(price), PrevClose: round2(previous), Open: round2(parseFloat(fields[5])), Change: round2(change), ChangePercent: round2(changePercent), Source: "tencent", FetchedAt: now, TradingDay: quoteTradingDay, CacheExpireAt: expire}
		if len(fields) > 33 {
			quote.High, quote.Low = round2(parseFloat(fields[33])), round2(parseFloat(fields[34]))
		}
		quotes[asset.ID] = quote
	}
	if len(quotes) == 0 {
		return nil, errors.New("empty Tencent batch quote response")
	}
	return quotes, nil
}

func (a *App) fetchYahooQuote(ctx context.Context, asset Asset) (Quote, error) {
	if asset.Market != "美股" && asset.Market != "港股" {
		return Quote{}, errors.New("Yahoo Finance quote supports 美股/港股")
	}
	config, err := a.dataSourceConfig("yfinance")
	if err != nil {
		return Quote{}, err
	}
	if !config.Enabled {
		return Quote{}, errors.New("Yahoo Finance data source is disabled")
	}
	symbol := yahooSymbol(asset)
	if symbol == "" {
		return Quote{}, errors.New("cannot map asset to Yahoo Finance symbol")
	}
	endpoint := strings.TrimRight(config.BaseURL, "/") + "/v8/finance/chart/" + url.PathEscape(symbol) + "?range=5d&interval=1d"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Quote{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124 Safari/537.36")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	resp, err := a.client.Do(req)
	if err != nil {
		return Quote{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return Quote{}, fmt.Errorf("Yahoo Finance quote http %d", resp.StatusCode)
	}
	var payload struct {
		Chart struct {
			Result []struct {
				Meta struct {
					RegularMarketPrice         float64 `json:"regularMarketPrice"`
					RegularMarketPreviousClose float64 `json:"regularMarketPreviousClose"`
					PreviousClose              float64 `json:"previousClose"`
					RegularMarketDayHigh       float64 `json:"regularMarketDayHigh"`
					RegularMarketDayLow        float64 `json:"regularMarketDayLow"`
				} `json:"meta"`
				Indicators struct {
					Quote []struct {
						Close  []float64 `json:"close"`
						Volume []float64 `json:"volume"`
					} `json:"quote"`
				} `json:"indicators"`
			} `json:"result"`
		} `json:"chart"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return Quote{}, err
	}
	if len(payload.Chart.Result) == 0 {
		return Quote{}, errors.New("empty Yahoo Finance quote response")
	}
	row := payload.Chart.Result[0]
	price := row.Meta.RegularMarketPrice
	if price == 0 && len(row.Indicators.Quote) > 0 {
		for i := len(row.Indicators.Quote[0].Close) - 1; i >= 0; i-- {
			if row.Indicators.Quote[0].Close[i] != 0 {
				price = row.Indicators.Quote[0].Close[i]
				break
			}
		}
	}
	if price == 0 {
		return Quote{}, errors.New("Yahoo Finance response has no market price")
	}
	previous := row.Meta.RegularMarketPreviousClose
	if previous == 0 {
		previous = row.Meta.PreviousClose
	}
	volume := float64(0)
	if len(row.Indicators.Quote) > 0 {
		for i := len(row.Indicators.Quote[0].Volume) - 1; i >= 0; i-- {
			if row.Indicators.Quote[0].Volume[i] > 0 {
				volume = row.Indicators.Quote[0].Volume[i]
				break
			}
		}
	}
	change := price - previous
	changePercent := float64(0)
	if previous != 0 {
		changePercent = change / previous * 100
	}
	now, tradingDay, expire := marketTimes()
	return Quote{AssetID: asset.ID, Price: round2(price), PrevClose: round2(previous), Change: round2(change), ChangePercent: round2(changePercent), High: round2(row.Meta.RegularMarketDayHigh), Low: round2(row.Meta.RegularMarketDayLow), Amount: round2(price * volume / 100000000), Source: "yfinance", FetchedAt: now, TradingDay: tradingDay, CacheExpireAt: expire}, nil
}

func yahooSymbol(asset Asset) string {
	code := strings.ToUpper(strings.TrimSpace(asset.Code))
	if code == "" {
		return ""
	}
	if asset.Market == "港股" {
		code = strings.TrimSuffix(code, ".HK")
		if allDigits(code) {
			code = fmt.Sprintf("%04s", code)
		}
		return code + ".HK"
	}
	return strings.TrimSuffix(code, ".US")
}

func (a *App) fetchTushareQuote(ctx context.Context, asset Asset) (Quote, error) {
	if asset.Market != "A股" && asset.Market != "ETF" {
		return Quote{}, errors.New("Tushare quote supports A股/ETF")
	}
	config, err := a.dataSourceConfig("tushare")
	if err != nil {
		return Quote{}, err
	}
	if !config.Enabled {
		return Quote{}, errors.New("Tushare data source is disabled")
	}
	token, err := loadKeychainSecret(dataSourceKeychainService("tushare"))
	if err != nil {
		return Quote{}, errors.New("Tushare Token is not configured")
	}
	tsCode := strings.ToUpper(strings.TrimSpace(asset.Code))
	if !strings.Contains(tsCode, ".") {
		if strings.EqualFold(asset.Exchange, "SH") {
			tsCode += ".SH"
		} else {
			tsCode += ".SZ"
		}
	}
	payload := map[string]any{
		"api_name": "daily",
		"token":    token,
		"params": map[string]any{
			"ts_code":    tsCode,
			"start_date": time.Now().AddDate(0, 0, -10).Format("20060102"),
			"end_date":   time.Now().Format("20060102"),
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Quote{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(config.BaseURL, "/"), bytes.NewReader(body))
	if err != nil {
		return Quote{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return Quote{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return Quote{}, fmt.Errorf("Tushare quote http %d", resp.StatusCode)
	}
	var result struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Fields []string `json:"fields"`
			Items  [][]any  `json:"items"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return Quote{}, err
	}
	if result.Code != 0 {
		return Quote{}, fmt.Errorf("Tushare: %s", defaultString(result.Msg, "request failed"))
	}
	if len(result.Data.Items) == 0 {
		return Quote{}, errors.New("empty Tushare daily response")
	}
	fieldIndex := map[string]int{}
	for index, field := range result.Data.Fields {
		fieldIndex[field] = index
	}
	valueAt := func(row []any, field string) float64 {
		index, ok := fieldIndex[field]
		if !ok || index >= len(row) {
			return 0
		}
		return number(row[index])
	}
	row := result.Data.Items[0]
	price := valueAt(row, "close")
	previous := valueAt(row, "pre_close")
	if price == 0 {
		return Quote{}, errors.New("Tushare response has no close price")
	}
	change := valueAt(row, "change")
	if change == 0 && previous != 0 {
		change = price - previous
	}
	changePercent := valueAt(row, "pct_chg")
	if changePercent == 0 && previous != 0 {
		changePercent = change / previous * 100
	}
	now, tradingDay, expire := marketTimes()
	return Quote{AssetID: asset.ID, Price: round2(price), Open: round2(valueAt(row, "open")), PrevClose: round2(previous), Change: round2(change), ChangePercent: round2(changePercent), High: round2(valueAt(row, "high")), Low: round2(valueAt(row, "low")), Amount: round2(valueAt(row, "amount") / 100000), Turnover: round2(valueAt(row, "vol")), Source: "tushare", FetchedAt: now, TradingDay: tradingDay, CacheExpireAt: expire}, nil
}

// SyncTushareEOD is deliberately isolated from real-time quote refresh. It
// writes the official daily close cache only after the mainland market closes.
func (a *App) SyncTushareEOD(ctx context.Context) (MarketCatalogSyncResult, error) {
	if !isChinaAfterClose(time.Now()) {
		return MarketCatalogSyncResult{}, errors.New("Tushare 同步仅允许在交易日 15:30 后执行")
	}
	config, err := a.dataSourceConfig("tushare")
	if err != nil {
		return MarketCatalogSyncResult{}, err
	}
	if !config.Enabled || !config.APIKeyConfigured {
		return MarketCatalogSyncResult{}, errors.New("Tushare 未启用或 Token 未配置")
	}
	token, err := loadKeychainSecret(dataSourceKeychainService("tushare"))
	if err != nil {
		return MarketCatalogSyncResult{}, errors.New("Tushare Token is not configured")
	}
	started := nowString()
	tradeDate := time.Now().In(time.FixedZone("CST", 8*60*60)).Format("20060102")
	payload := map[string]any{"api_name": "daily", "token": token, "params": map[string]any{"trade_date": tradeDate}}
	body, err := json.Marshal(payload)
	if err != nil {
		return MarketCatalogSyncResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(config.BaseURL, "/"), bytes.NewReader(body))
	if err != nil {
		return MarketCatalogSyncResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return MarketCatalogSyncResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		return MarketCatalogSyncResult{}, fmt.Errorf("Tushare daily http %d", resp.StatusCode)
	}
	var result struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Fields []string `json:"fields"`
			Items  [][]any  `json:"items"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return MarketCatalogSyncResult{}, err
	}
	if result.Code != 0 {
		return MarketCatalogSyncResult{}, fmt.Errorf("Tushare: %s", defaultString(result.Msg, "request failed"))
	}
	index := map[string]int{}
	for i, field := range result.Data.Fields {
		index[field] = i
	}
	value := func(row []any, name string) float64 {
		if i, ok := index[name]; ok && i < len(row) {
			return number(row[i])
		}
		return 0
	}
	text := func(row []any, name string) string {
		if i, ok := index[name]; ok && i < len(row) {
			return str(row[i])
		}
		return ""
	}
	assets, err := a.SearchAssets("", "A股")
	if err != nil {
		return MarketCatalogSyncResult{}, err
	}
	byTSCode := map[string]Asset{}
	for _, asset := range assets {
		byTSCode[asset.Code+"."+asset.Exchange] = asset
	}
	count := 0
	for _, row := range result.Data.Items {
		asset, ok := byTSCode[strings.ToUpper(text(row, "ts_code"))]
		if !ok {
			continue
		}
		price, previous := value(row, "close"), value(row, "pre_close")
		if price <= 0 {
			continue
		}
		change := value(row, "change")
		if change == 0 && previous != 0 {
			change = price - previous
		}
		quote := Quote{AssetID: asset.ID, Price: round2(price), Open: round2(value(row, "open")), PrevClose: round2(previous), Change: round2(change), ChangePercent: round2(value(row, "pct_chg")), High: round2(value(row, "high")), Low: round2(value(row, "low")), Amount: round2(value(row, "amount") / 100000), Source: "tushare_eod", FetchedAt: nowString(), TradingDay: time.Now().Format("2006-01-02"), CacheExpireAt: time.Now().Add(24 * time.Hour).Format(time.RFC3339)}
		if err := a.saveQuote(quote); err != nil {
			return MarketCatalogSyncResult{}, err
		}
		count++
	}
	return MarketCatalogSyncResult{Source: "tushare_eod", StartedAt: started, FinishedAt: nowString(), Total: len(result.Data.Items), Upserted: count, Message: fmt.Sprintf("已同步 %d 条收盘后日线缓存；财务、复权因子与交易日历仅由收盘后任务使用。", count)}, nil
}

func isChinaAfterClose(now time.Time) bool {
	local := now.In(time.FixedZone("CST", 8*60*60))
	if local.Weekday() == time.Saturday || local.Weekday() == time.Sunday {
		return false
	}
	return local.Hour()*60+local.Minute() >= 15*60+30
}

func (a *App) fetchEastMoneyKLines(ctx context.Context, asset Asset, period string, start string, end string) ([]KLine, error) {
	if asset.Market != "A股" && asset.Market != "ETF" {
		return nil, errors.New("eastmoney kline supports A股/ETF in phase one")
	}
	klt := klinePeriod(period)
	values := url.Values{}
	values.Set("secid", secID(asset))
	values.Set("fields1", "f1,f2,f3,f4,f5,f6")
	values.Set("fields2", "f51,f52,f53,f54,f55,f56,f57,f58,f59,f60,f61")
	values.Set("klt", klt)
	values.Set("fqt", "1")
	values.Set("beg", dateParam(start, "0"))
	values.Set("end", dateParam(end, "20500101"))
	values.Set("lmt", "260")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://push2his.eastmoney.com/api/qt/stock/kline/get?"+values.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("eastmoney kline http %d", resp.StatusCode)
	}
	var result eastMoneyKLineResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if result.Data == nil || len(result.Data.KLines) == 0 {
		return nil, errors.New("empty eastmoney kline response")
	}
	now, _, expire := marketTimes()
	rows := make([]KLine, 0, len(result.Data.KLines))
	for _, raw := range result.Data.KLines {
		parts := strings.Split(raw, ",")
		if len(parts) < 7 {
			continue
		}
		date := normalizeDate(parts[0])
		rows = append(rows, KLine{
			AssetID: asset.ID, Date: date, Open: parseFloat(parts[1]), Close: parseFloat(parts[2]), High: parseFloat(parts[3]), Low: parseFloat(parts[4]),
			Volume: parseFloat(parts[5]), Amount: round2(parseFloat(parts[6]) / 100000000), Source: "eastmoney", FetchedAt: now, TradingDay: date, Cached: false, CacheExpireAt: expire,
		})
	}
	if len(rows) == 0 {
		return nil, errors.New("no parseable eastmoney kline rows")
	}
	return rows, nil
}

func (a *App) fetchKLinesWithSources(ctx context.Context, asset Asset, period string, start string, end string) ([]KLine, error) {
	if asset.Market == "基金" {
		return a.fetchEastMoneyFundKLines(ctx, asset, period, start, end)
	}
	providers := []struct {
		id    string
		fetch func(context.Context, Asset, string, string, string) ([]KLine, error)
	}{
		{"mcp", a.fetchMCPKLines},
		{"eastmoney", a.fetchEastMoneyKLines},
		{"tencent", a.fetchTencentKLines},
		{"tdx", a.fetchTDXKLines},
	}
	var reasons []string
	for _, provider := range providers {
		if provider.id == "mcp" {
			if connected, _ := a.connectedMCPProviderRecords(); len(connected) == 0 {
				continue
			}
			rows, err := provider.fetch(ctx, asset, period, start, end)
			if err == nil && len(rows) > 0 {
				return rows, nil
			}
			if err != nil {
				reasons = append(reasons, provider.id+": "+err.Error())
			}
			continue
		}
		config, err := a.dataSourceConfig(provider.id)
		if err != nil || !config.Enabled {
			continue
		}
		rows, err := provider.fetch(ctx, asset, period, start, end)
		if err == nil && len(rows) > 0 {
			return rows, nil
		}
		if err != nil {
			reasons = append(reasons, provider.id+": "+err.Error())
		}
	}
	if len(reasons) == 0 {
		return nil, errors.New("no enabled K-line provider")
	}
	return nil, errors.New(strings.Join(reasons, "; "))
}

func (a *App) fetchTencentKLines(ctx context.Context, asset Asset, period string, start string, end string) ([]KLine, error) {
	if asset.Market != "A股" && asset.Market != "ETF" {
		return nil, errors.New("Tencent K-line supports A股/ETF only")
	}
	config, err := a.dataSourceConfig("tencent")
	if err != nil {
		return nil, err
	}
	if !config.Enabled {
		return nil, errors.New("Tencent data source is disabled")
	}
	frequency := tencentKLinePeriod(period)
	if frequency == "" {
		return nil, fmt.Errorf("Tencent does not support period %s", period)
	}
	prefix := "sz"
	if strings.EqualFold(asset.Exchange, "SH") {
		prefix = "sh"
	}
	values := url.Values{}
	values.Set("param", fmt.Sprintf("%s%s,%s,,,%d,qfq", prefix, asset.Code, frequency, 320))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(config.BaseURL, "/")+"/appstock/app/fqkline/get?"+values.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		return nil, fmt.Errorf("Tencent K-line http %d", resp.StatusCode)
	}
	var payload struct {
		Code int                              `json:"code"`
		Msg  string                           `json:"msg"`
		Data map[string]map[string][][]string `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.Code != 0 {
		return nil, fmt.Errorf("Tencent K-line: %s", defaultString(payload.Msg, "request failed"))
	}
	key := prefix + asset.Code
	series := payload.Data[key]["qfq"+frequency]
	if len(series) == 0 {
		series = payload.Data[key][frequency]
	}
	if len(series) == 0 {
		return nil, errors.New("empty Tencent K-line response")
	}
	now, _, expire := marketTimes()
	rows := make([]KLine, 0, len(series))
	for _, item := range series {
		if len(item) < 6 {
			continue
		}
		date := normalizeDate(item[0])
		if start != "" && date < start || end != "" && date > end {
			continue
		}
		rows = append(rows, KLine{AssetID: asset.ID, Date: date, Open: parseFloat(item[1]), Close: parseFloat(item[2]), High: parseFloat(item[3]), Low: parseFloat(item[4]), Volume: parseFloat(item[5]), Amount: 0, Source: "tencent", FetchedAt: now, TradingDay: date, CacheExpireAt: expire})
	}
	if len(rows) == 0 {
		return nil, errors.New("no parseable Tencent K-line rows")
	}
	return rows, nil
}

func tencentKLinePeriod(period string) string {
	switch strings.TrimSpace(period) {
	case "日线", "101":
		return "day"
	case "周线", "102":
		return "week"
	case "月线", "103":
		return "month"
	case "1分", "1":
		return "m1"
	case "5分", "5":
		return "m5"
	case "15分", "15":
		return "m15"
	case "30分", "30":
		return "m30"
	case "60分", "60":
		return "m60"
	default:
		return ""
	}
}

func (a *App) fetchTDXKLines(ctx context.Context, asset Asset, period string, start string, end string) ([]KLine, error) {
	if asset.Market != "A股" && asset.Market != "ETF" {
		return nil, errors.New("TDX K-line supports A股/ETF only")
	}
	config, err := a.dataSourceConfig("tdx")
	if err != nil {
		return nil, err
	}
	if !config.Enabled {
		return nil, errors.New("TDX data source is disabled")
	}
	category, ok := tdxKLineCategory(period)
	if !ok {
		return nil, fmt.Errorf("TDX does not support period %s", period)
	}
	market := uint8(types.MarketSZ)
	if strings.EqualFold(asset.Exchange, "SH") {
		market = uint8(types.MarketSH)
	}
	if strings.EqualFold(asset.Exchange, "BJ") {
		market = uint8(types.MarketBJ)
	}
	client := gotdx.New(gotdx.WithAutoSelectFastest(true), gotdx.WithTimeoutSec(8))
	defer client.Disconnect()
	// The package does not accept context directly; its short timeout limits the
	// fallback path so an unavailable TDX server cannot stall the UI request.
	bars, err := client.StockKLine(category, market, asset.Code, 0, 320, 0, types.AdjustQFQ)
	if err != nil {
		return nil, err
	}
	if len(bars) == 0 {
		return nil, errors.New("empty TDX K-line response")
	}
	now, _, expire := marketTimes()
	rows := make([]KLine, 0, len(bars))
	for _, bar := range bars {
		date := bar.DateTime.Format("2006-01-02")
		if date == "0001-01-01" {
			date = fmt.Sprintf("%04d-%02d-%02d", bar.Year, bar.Month, bar.Day)
		}
		if start != "" && date < start || end != "" && date > end {
			continue
		}
		rows = append(rows, KLine{AssetID: asset.ID, Date: date, Open: round2(bar.Open), Close: round2(bar.Close), High: round2(bar.High), Low: round2(bar.Low), Volume: round2(bar.Vol), Amount: round2(bar.Amount / 100000000), Source: "tdx", FetchedAt: now, TradingDay: date, CacheExpireAt: expire})
	}
	if len(rows) == 0 {
		return nil, errors.New("TDX returned no K-line rows in the requested date range")
	}
	return rows, nil
}

func tdxKLineCategory(period string) (uint16, bool) {
	switch strings.TrimSpace(period) {
	case "日线", "101":
		return proto.KLINE_TYPE_DAILY, true
	case "周线", "102":
		return proto.KLINE_TYPE_WEEKLY, true
	case "月线", "103":
		return proto.KLINE_TYPE_MONTHLY, true
	case "1分", "1":
		return proto.KLINE_TYPE_1MIN, true
	case "5分", "5":
		return proto.KLINE_TYPE_5MIN, true
	case "15分", "15":
		return proto.KLINE_TYPE_15MIN, true
	case "30分", "30":
		return proto.KLINE_TYPE_30MIN, true
	case "60分", "60":
		return proto.KLINE_TYPE_1HOUR, true
	default:
		return 0, false
	}
}

func (a *App) cachedQuote(assetID string) (Quote, bool) {
	var quote Quote
	var cached int
	err := a.db.QueryRow(`SELECT asset_id, price, change, change_percent, high, low, amount, coalesce(turnover,0), coalesce(pe,0), coalesce(pb,0), source, fetched_at, trading_day, cached, cache_expire_at FROM quotes WHERE asset_id=?`, assetID).Scan(&quote.AssetID, &quote.Price, &quote.Change, &quote.ChangePercent, &quote.High, &quote.Low, &quote.Amount, &quote.Turnover, &quote.PE, &quote.PB, &quote.Source, &quote.FetchedAt, &quote.TradingDay, &cached, &quote.CacheExpireAt)
	quote.Cached = cached == 1
	return quote, err == nil
}

func (a *App) saveQuote(quote Quote) error {
	_, err := a.db.Exec(`INSERT INTO quotes(asset_id, price, change, change_percent, high, low, amount, turnover, pe, pb, source, fetched_at, trading_day, cached, cache_expire_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(asset_id) DO UPDATE SET price=excluded.price, change=excluded.change, change_percent=excluded.change_percent, high=excluded.high, low=excluded.low, amount=excluded.amount, turnover=excluded.turnover, pe=excluded.pe, pb=excluded.pb, source=excluded.source, fetched_at=excluded.fetched_at, trading_day=excluded.trading_day, cached=excluded.cached, cache_expire_at=excluded.cache_expire_at`,
		quote.AssetID, quote.Price, quote.Change, quote.ChangePercent, quote.High, quote.Low, quote.Amount, quote.Turnover, quote.PE, quote.PB, quote.Source, quote.FetchedAt, quote.TradingDay, boolInt(quote.Cached), quote.CacheExpireAt)
	return err
}

func (a *App) cachedKLines(assetID string, period string, start string, end string) ([]KLine, bool) {
	query := `SELECT asset_id, trade_date, open, high, low, close, volume, amount, source, fetched_at, trading_day, cached, cache_expire_at FROM klines WHERE asset_id=? AND period=?`
	args := []any{assetID, period}
	if start != "" {
		query += ` AND trade_date >= ?`
		args = append(args, start)
	}
	if end != "" {
		query += ` AND trade_date <= ?`
		args = append(args, end)
	}
	query += ` ORDER BY trade_date`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	var klines []KLine
	for rows.Next() {
		var row KLine
		var cached int
		if err := rows.Scan(&row.AssetID, &row.Date, &row.Open, &row.High, &row.Low, &row.Close, &row.Volume, &row.Amount, &row.Source, &row.FetchedAt, &row.TradingDay, &cached, &row.CacheExpireAt); err != nil {
			return nil, false
		}
		row.Cached = true
		klines = append(klines, row)
	}
	if len(klines) < 40 {
		return nil, false
	}
	if isExpired(klines[len(klines)-1].CacheExpireAt) {
		// Preserve previously fetched market data as an explicit stale cache when
		// all live providers are temporarily unavailable.
		return klines, false
	}
	return klines, rows.Err() == nil
}

func (a *App) saveKLines(assetID string, period string, rows []KLine) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO klines(asset_id, period, trade_date, open, high, low, close, volume, amount, source, fetched_at, trading_day, cached, cache_expire_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(asset_id, period, trade_date) DO UPDATE SET open=excluded.open, high=excluded.high, low=excluded.low, close=excluded.close, volume=excluded.volume, amount=excluded.amount, source=excluded.source, fetched_at=excluded.fetched_at, trading_day=excluded.trading_day, cached=excluded.cached, cache_expire_at=excluded.cache_expire_at`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, row := range rows {
		if _, err := stmt.Exec(assetID, period, row.Date, row.Open, row.High, row.Low, row.Close, row.Volume, row.Amount, row.Source, row.FetchedAt, row.TradingDay, boolInt(row.Cached), row.CacheExpireAt); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (a *App) persistSignals(assetID string, raw json.RawMessage) error {
	var signals []map[string]any
	if err := json.Unmarshal(raw, &signals); err != nil {
		return err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	for i, signal := range signals {
		payload, _ := json.Marshal(signal)
		id := fmt.Sprintf("sig-%s-%d-%d", assetID, time.Now().UnixNano(), i)
		_, err := tx.Exec(`INSERT INTO signals(id, asset_id, signal_type, direction, strength, reason, trigger_price, invalid_price, created_at, data_timestamp, payload_json) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
			id, assetID, str(signal["signal_type"]), str(signal["direction"]), num(signal["strength"]), str(signal["reason"]), num(signal["trigger_price"]), num(signal["invalid_price"]), str(signal["created_at"]), str(signal["data_timestamp"]), string(payload))
		if err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (a *App) persistBacktest(assetID string, cfg map[string]any, raw json.RawMessage) error {
	var result map[string]any
	_ = json.Unmarshal(raw, &result)
	id := str(result["id"])
	if id == "" {
		id = fmt.Sprintf("bt-%d", time.Now().UnixNano())
	}
	strategy := str(cfg["strategy"])
	if strategy == "" {
		strategy = str(result["strategy"])
	}
	_, err := a.db.Exec(`INSERT INTO backtest_runs(id, asset_id, strategy, created_at, payload_json) VALUES(?,?,?,?,?)`, id, assetID, strategy, nowString(), string(raw))
	return err
}

func (a *App) persistReport(assetID string, reportType string, raw json.RawMessage) error {
	var result map[string]any
	_ = json.Unmarshal(raw, &result)
	id := fmt.Sprintf("report-%s-%d", reportType, time.Now().UnixNano())
	title := str(result["title"])
	_, err := a.db.Exec(`INSERT INTO analysis_reports(id, asset_id, report_type, title, created_at, payload_json) VALUES(?,?,?,?,?,?)`, id, assetID, reportType, title, nowString(), string(raw))
	return err
}

func (a *App) persistAnalysisSnapshot(assetID string, raw json.RawMessage) error {
	var report struct {
		TradingDay     string   `json:"tradingDay"`
		Score          *float64 `json:"score"`
		Trend          string   `json:"trend"`
		ScoringVersion string   `json:"scoringVersion"`
		Source         string   `json:"source"`
		Coverage       struct {
			Percent float64 `json:"percent"`
		} `json:"coverage"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		return err
	}
	if report.TradingDay == "" {
		return errors.New("analysis report is missing tradingDay")
	}
	if report.ScoringVersion == "" {
		report.ScoringVersion = "stock-analysis-evidence-v1"
	}
	createdAt := nowString()
	id := fmt.Sprintf("snapshot-%s-%s-%s", assetID, report.TradingDay, report.ScoringVersion)
	_, err := a.db.Exec(`
		INSERT INTO analysis_snapshots(id, asset_id, trading_day, score, coverage_percent, trend, scoring_version, source, created_at, payload_json)
		VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(asset_id, trading_day, scoring_version) DO UPDATE SET
		  score=excluded.score,
		  coverage_percent=excluded.coverage_percent,
		  trend=excluded.trend,
		  source=excluded.source,
		  created_at=excluded.created_at,
		  payload_json=excluded.payload_json`,
		id, assetID, report.TradingDay, report.Score, report.Coverage.Percent, report.Trend, report.ScoringVersion, report.Source, createdAt, string(raw))
	return err
}

func (a *App) GetAnalysisSnapshots(assetID string, limit int) ([]AnalysisSnapshot, error) {
	assetID = strings.TrimSpace(assetID)
	if assetID == "" {
		return nil, errors.New("assetId is required")
	}
	if limit <= 0 || limit > 365 {
		limit = 60
	}
	rows, err := a.db.Query(`
		SELECT id, asset_id, trading_day, score, coverage_percent, trend, scoring_version, source, created_at, payload_json
		FROM analysis_snapshots WHERE asset_id=? ORDER BY trading_day DESC, created_at DESC LIMIT ?`, assetID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	snapshots := make([]AnalysisSnapshot, 0)
	for rows.Next() {
		var snapshot AnalysisSnapshot
		var score sql.NullFloat64
		var payload string
		if err := rows.Scan(&snapshot.ID, &snapshot.AssetID, &snapshot.TradingDay, &score, &snapshot.CoveragePercent, &snapshot.Trend, &snapshot.ScoringVersion, &snapshot.Source, &snapshot.CreatedAt, &payload); err != nil {
			return nil, err
		}
		if score.Valid {
			snapshot.Score = &score.Float64
		}
		snapshot.Payload = json.RawMessage(payload)
		snapshots = append(snapshots, snapshot)
	}
	return snapshots, rows.Err()
}

func writeResult[T any](w http.ResponseWriter, data T, err error) {
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "backend_error", "request failed", err.Error(), true)
		return
	}
	writeOK(w, data)
}

func writeOK[T any](w http.ResponseWriter, data T) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(APIResult[T]{Data: data})
}

func writeHTTPError(w http.ResponseWriter, status int, code string, message string, detail string, retryable bool) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(APIResult[any]{Error: &APIError{Code: code, Message: message, Detail: detail, Retryable: retryable}})
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	return json.Unmarshal(body, target)
}

func splitList(value string) []string {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func defaultString(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func intParam(value string, fallback int) int {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func nullZero(value float64) any {
	if value == 0 {
		return nil
	}
	return value
}

func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func nowString() string {
	return time.Now().Format(time.RFC3339)
}

func marketTimes() (string, string, string) {
	now := time.Now()
	return now.Format(time.RFC3339), now.Format("2006-01-02"), time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location()).Format(time.RFC3339)
}

func tradingDayFromTencentTimestamp(value, fallback string) string {
	value = strings.TrimSpace(value)
	if len(value) < 8 {
		return fallback
	}
	parsed, err := time.Parse("20060102", value[:8])
	if err != nil {
		return fallback
	}
	return parsed.Format("2006-01-02")
}

func tradingDayFromUnix(value float64, fallback string) string {
	if value <= 0 {
		return fallback
	}
	return time.Unix(int64(value), 0).In(time.FixedZone("CST", 8*60*60)).Format("2006-01-02")
}

func isExpired(value string) bool {
	if value == "" {
		return true
	}
	parsed, err := time.Parse(time.RFC3339, value)
	return err != nil || time.Now().After(parsed)
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func riskState(position Position, quote Quote) (string, string) {
	if position.StopLoss > 0 && quote.Price <= position.StopLoss*1.05 {
		return "high", "当前价接近止损位，需要复核是否触发清仓警戒。"
	}
	if position.TakeProfit > 0 && quote.Price >= position.TakeProfit*0.95 {
		return "medium", "当前价接近止盈位，适合观察减仓纪律。"
	}
	if quote.ChangePercent <= -4 {
		return "high", "当日跌幅异常，需确认是否有公告、板块或资金风险。"
	}
	if quote.ChangePercent >= 4 {
		return "opportunity", "当日涨幅较大，适合观察是否放量但不宜无条件追高。"
	}
	return "neutral", "未触发主要风险阈值，继续跟踪触发和失效条件。"
}

func normalizeRefreshConfig(config RealtimeRefreshConfig) RealtimeRefreshConfig {
	if !validRefreshScope(config.Scope) {
		config.Scope = "positions"
	}
	if config.IntervalSeconds < 15 {
		config.IntervalSeconds = 60
	}
	if config.IntervalSeconds > 3600 {
		config.IntervalSeconds = 3600
	}
	if config.RetryTimes < 0 {
		config.RetryTimes = 0
	}
	if config.RetryTimes > 5 {
		config.RetryTimes = 5
	}
	if config.CacheTtlSeconds < 15 {
		config.CacheTtlSeconds = 45
	}
	if config.CacheTtlSeconds > 1800 {
		config.CacheTtlSeconds = 1800
	}
	if strings.TrimSpace(config.TradingHours) != "" {
		if sessions := parseTradingSessions(config.TradingHours); len(sessions) > 0 {
			config.TradingSessions = sessions
		}
	}
	if len(config.TradingSessions) == 0 {
		config.TradingSessions = defaultTradingSessions()
	}
	config.TradingHours = formatTradingSessions(config.TradingSessions)
	if len(config.DataSources) > 0 {
		config.SourcePriority = config.DataSources
	}
	config.SourcePriority = normalizeSourcePriority(config.SourcePriority)
	config.DataSources = prettySourceNames(config.SourcePriority)
	config.RefreshOnTradingDaysOnly = config.TradingDayOnly
	if config.Scope == "" && config.UpdatedAt == "" {
		config.AlertOnRisk = true
	}
	config.Disclaimer = disclaimer
	return config
}

func validRefreshScope(scope string) bool {
	return scope == "watchlist" || scope == "positions" || scope == "all"
}

func defaultTradingSessions() []TradingSession {
	return []TradingSession{{Start: "09:30", End: "11:30"}, {Start: "13:00", End: "15:00"}}
}

func parseTradingSessions(value string) []TradingSession {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	sessions := make([]TradingSession, 0, len(parts))
	for _, part := range parts {
		times := strings.Split(strings.TrimSpace(part), "-")
		if len(times) != 2 {
			continue
		}
		start := strings.TrimSpace(times[0])
		end := strings.TrimSpace(times[1])
		if parseClock(start) >= 0 && parseClock(end) > parseClock(start) {
			sessions = append(sessions, TradingSession{Start: start, End: end})
		}
	}
	return sessions
}

func formatTradingSessions(sessions []TradingSession) string {
	parts := make([]string, 0, len(sessions))
	for _, session := range sessions {
		if session.Start != "" && session.End != "" {
			parts = append(parts, session.Start+"-"+session.End)
		}
	}
	return strings.Join(parts, ",")
}

func inRefreshWindow(config RealtimeRefreshConfig, now time.Time) bool {
	config = normalizeRefreshConfig(config)
	if config.RefreshOnTradingDaysOnly && (now.Weekday() == time.Saturday || now.Weekday() == time.Sunday) {
		return false
	}
	current := now.Hour()*60 + now.Minute()
	for _, session := range config.TradingSessions {
		start := parseClock(session.Start)
		end := parseClock(session.End)
		if start >= 0 && end > start && current >= start && current <= end {
			return true
		}
	}
	return false
}

func parseClock(value string) int {
	parts := strings.Split(value, ":")
	if len(parts) != 2 {
		return -1
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return -1
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return -1
	}
	return hour*60 + minute
}

func normalizeSourcePriority(values []string) []string {
	if len(values) == 0 {
		values = []string{"eastmoney", "cache"}
	}
	out := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		key := normalizeSourceName(value)
		if key == "" || key == "fallback" || seen[key] {
			continue
		}
		out = append(out, key)
		seen[key] = true
	}
	for _, required := range []string{"cache"} {
		if !seen[required] {
			out = append(out, required)
			seen[required] = true
		}
	}
	return out
}

func normalizeSourceName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, " ", "")
	value = strings.ReplaceAll(value, "-", "")
	switch value {
	case "eastmoney", "东方财富":
		return "eastmoney"
	case "akshare":
		return "akshare"
	case "tushare":
		return "tushare"
	case "yahoofinance", "yfinance", "yahoo":
		return "yfinance"
	case "openbb":
		return "openbb"
	case "本地缓存", "localcache", "cache":
		return "cache"
	case "fallback", "mock":
		return "fallback"
	default:
		return value
	}
}

func prettySourceNames(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		if value == "fallback" {
			continue
		}
		name := value
		switch value {
		case "eastmoney":
			name = "EastMoney"
		case "akshare":
			name = "AkShare"
		case "tushare":
			name = "Tushare"
		case "yfinance":
			name = "Yahoo Finance"
		case "openbb":
			name = "OpenBB"
		case "cache":
			name = "本地缓存"
		case "tencent":
			name = "腾讯财经"
		case "tdx":
			name = "通达信"
		}
		if !seen[name] {
			out = append(out, name)
			seen[name] = true
		}
	}
	return out
}

func staleSource(source string) string {
	if strings.Contains(source, "stale-cache") {
		return source
	}
	return source + "+stale-cache"
}

func joinQuoteSources(quotes map[string]Quote) string {
	sources := map[string]bool{}
	for _, quote := range quotes {
		if quote.Source != "" {
			sources[quote.Source] = true
		}
	}
	return joinSourceHits(sources)
}

func refreshExpire(ttlSeconds int) string {
	if ttlSeconds < 15 {
		ttlSeconds = 45
	}
	return time.Now().Add(time.Duration(ttlSeconds) * time.Second).Format(time.RFC3339)
}

func joinSourceHits(hits map[string]bool) string {
	if len(hits) == 0 {
		return ""
	}
	values := make([]string, 0, len(hits))
	for value := range hits {
		values = append(values, value)
	}
	sort.Strings(values)
	return strings.Join(values, " + ")
}

func nullEmpty(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func secID(asset Asset) string {
	code := asset.Code
	if strings.HasPrefix(asset.ID, "6") || strings.EqualFold(asset.Exchange, "SH") {
		return "1." + code
	}
	return "0." + code
}

func klinePeriod(period string) string {
	switch strings.ToLower(period) {
	case "分时", "1m", "1分":
		return "1"
	case "5m", "5分":
		return "5"
	case "15m", "15分":
		return "15"
	case "30m", "30分":
		return "30"
	case "60m", "60分":
		return "60"
	case "周线", "1w":
		return "102"
	case "月线", "1mth", "1M":
		return "103"
	default:
		return "101"
	}
}

func dateParam(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return strings.ReplaceAll(value, "-", "")
}

func normalizeDate(value string) string {
	if len(value) >= 10 {
		return value[:10]
	}
	return value
}

func parseFloat(value string) float64 {
	out, _ := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return out
}

func scaled(value any, scale float64) float64 {
	return number(value) / scale
}

func number(value any) float64 {
	switch typed := value.(type) {
	case float64:
		return typed
	case int:
		return float64(typed)
	case json.Number:
		out, _ := typed.Float64()
		return out
	case string:
		if typed == "-" || typed == "" {
			return 0
		}
		out, _ := strconv.ParseFloat(typed, 64)
		return out
	default:
		return 0
	}
}

func num(value any) float64 {
	return number(value)
}

func str(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case fmt.Stringer:
		return typed.String()
	case nil:
		return ""
	default:
		return fmt.Sprint(typed)
	}
}
