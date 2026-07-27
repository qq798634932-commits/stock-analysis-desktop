# 知行股析

面向个人投资研究与复盘的本地桌面应用。项目使用 Vue 3、Go、SQLite 和 Python 构建，覆盖行情、自选与持仓、K 线、四维证据分析、策略回测、研究任务和数据源管理。

> 当前版本：`0.1.0`，处于持续开发阶段。现阶段优先保证真实数据、证据可追溯和本地隐私，不承诺商业级行情稳定性。

## 应用现状

| 模块 | 当前状态 |
| --- | --- |
| A 股与 ETF 行情 | 已接入实时行情、K 线、市场板块与异动数据 |
| 港股、美股 | 已提供公开报价，完整 K 线与基本面仍在完善 |
| 场外基金 | 支持搜索、估值、历史净值、持仓与结构化分析 |
| 自选、持仓与账本 | 使用本地 SQLite，支持多账户、交易、公司行为、收益与对账 |
| 四维证据分析 | 已实现技术面、基本面、资金面、消息面及可反算评分 |
| 策略实验室 | 支持常用技术指标、轻量回测与交易明细 |
| AI 总结 | 仅总结结构化证据，不允许凭空生成行情、财务、资金或新闻事实 |
| macOS 应用 | 提供本地 arm64 构建脚本，尚未提供公证签名的公开安装包 |

## 四维证据分析

- 技术面：只按趋势、动量、量价、风险位置四组分析，避免相关指标重复扣分。
- 基本面：覆盖成长、盈利质量、现金流、资产负债和估值，缺失项不按零分处理。
- 资金面：要求明确交易日和连续 3/5/10 日明细；历史窗口按 45、90、180 个自然日逐级扩展，仍不足 10 个交易日时保持禁评。
- 消息面：按官方公告、法定披露、权威财经媒体、普通新闻排序，合并公告与转载，方向敏感公告需读取正文。
- 四个维度基础权重各 25%；质量不合格的维度返回 `null`，并单独返回证据置信度。

详细规则见 [API 契约](docs/API_CONTRACT.md) 和 [项目状态](docs/PRD_STATUS.md)。

## 数据与隐私

- 用户自选、持仓、交易、缓存和报告默认只保存在本机 SQLite。
- AI Key、MCP Token 和数据源密钥保存在 macOS 钥匙串，不写入数据库或前端页面。
- Git 已忽略数据库、环境变量、日志、缓存和构建产物；仓库不包含用户持仓或访问令牌。
- 发布构建通过 `VITE_DISABLE_MOCK=1` 禁用 Mock 数据；真实数据源失败时返回真实缓存或明确错误。
- MCP 同步范围只允许自选、持仓和当前查看证券，不做全市场逐股抓取。

## 技术架构

```text
Vue 3 + Vite UI
       |
Go HTTP API
       |-- SQLite 账本、缓存与分析快照
       |-- 行情、公告、新闻及只读 MCP 适配器
       `-- Python sidecar：指标、信号、回测与结构化报告
```

主要目录：

```text
analysis/           Python 分析侧车与测试
cmd/backend/        Go API 入口
internal/backend/   数据模型、适配器、分析与 HTTP API
migrations/         SQLite 迁移
packaging/macos/    macOS 原生应用壳
scripts/            开发、迁移、测试与发布脚本
src/                Vue 前端
third_party/        已保留许可证的第三方源码
docs/               API 契约、PRD 状态和开发交接文档
```

## 本地运行

环境要求：

- Node.js 20+
- Go 1.26+
- Python 3
- macOS 打包另需 Xcode Command Line Tools

```bash
git clone https://github.com/qq798634932-commits/stock-analysis-desktop.git
cd stock-analysis-desktop
npm ci
npm run db:migrate
npm run backend:dev
```

另开一个终端启动前端：

```bash
npm run dev
```

打开 `http://127.0.0.1:5174`。后端默认监听 `http://127.0.0.1:8765`。

如果本机 Go 不在 `PATH`，可为脚本传入 `GO_BIN=/path/to/go`。

## 检查与构建

```bash
npm run check:backend
npm run check
VITE_DISABLE_MOCK=1 npm run build
```

macOS arm64 本地应用构建：

```bash
./scripts/build_release_macos.sh
```

产物生成在 `build/release/`，不会提交到 Git。

## 数据源说明

项目目前使用或支持 EastMoney、腾讯财经、通达信、Yahoo Finance、Tushare、巨潮资讯，以及用户主动授权的只读金融 MCP。不同数据源可能受网络、接口调整、授权状态和服务条款影响；使用者应自行确认当地法规、数据许可和请求成本。

第三方代码及许可证见 [third_party/NOTICE.md](third_party/NOTICE.md)。本项目当前未附加独立开源许可证；公开仓库仅代表源码可查看，不自动授予复制、分发或商业使用权。

## 风险提示

本项目仅用于个人学习、数据整理和投资复盘，不构成投资建议。行情可能延迟或缺失，评分和回测不代表未来收益，任何交易决定均应由使用者独立判断。
