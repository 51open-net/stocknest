# StockNest

StockNest 采集沪深 A 股、港股和美股的行情快照与分钟线，汇总小时线和日线，并通过 HTTP 接口向外部应用提供数据。后台用于管理关注的股票、刷新报价和补拉分钟线。

## 外部接口

先按下方开发步骤启动服务并创建账号。客户端通过 Connect 协议发送 JSON POST 请求，登录后携带 `stocknest_session` Cookie。每个账号只能查询自己关注的股票。跨机器部署请使用 HTTPS 保护登录凭证和会话。

行情接口的路径前缀为 `/stocknest.market.v1.MarketService/`。完整字段见 [market.proto](proto/market/v1/market.proto)。

| 方法 | 请求体示例 | 用途 |
| --- | --- | --- |
| `ListWatchlist` | `{}` | 读取已关注股票的最近一次报价 |
| `GetMinutes` | `{"symbol":"US.AAPL","date":"2025-07-07"}` | 按时间升序读取已入库的分钟线 `minutes` |
| `GetKLines` | `{"symbol":"US.AAPL"}` | 查询小时线 `hours` 和日线 `day` |
| `FollowStock` | `{"symbol":"US.AAPL"}` | 抓取报价并加入关注列表 |
| `RefreshQuotes` | `{}` | 批量抓取当前账号关注的股票报价 |
| `PullMinutes` | `{"symbol":"US.AAPL","start":"2025-07-07T09:30:00-04:00","end":"2025-07-07T10:00:00-04:00"}` | 从数据源补拉指定时段，返回每只股票的采集结果。实际使用时选择最近的交易日 |
| `UnfollowStock` | `{"symbol":"US.AAPL"}` | 取消关注，保留历史数据 |

前三个方法只读库内数据。两种 K 线查询的 `date` 均为交易所当地日期，默认当天。价格和成交量在 JSON 中以字符串表示。无记录时响应可能省略空数组，客户端可按空列表处理。未登录或会话过期返回 HTTP 401。

以下 Python 3 示例仅使用标准库。首次执行会关注 `US.AAPL`，随后读取快照和当日 K 线。刚关注时可能还没有分钟线，可等待自动同步或调用 `PullMinutes`。

```python
import getpass
import http.cookiejar
import json
import urllib.request

base = "http://127.0.0.1:8080/stocknest."
client = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

def call(method, **params):
    request = urllib.request.Request(base + method, json.dumps(params).encode(),
                                     {"Content-Type": "application/json"})
    with client.open(request, timeout=30) as response:
        return json.load(response)

auth = "auth.v1.AuthService/"
market = "market.v1.MarketService/"
call(auth + "Login", username="alice", password=getpass.getpass())
try:
    symbol = "US.AAPL"
    quotes = call(market + "ListWatchlist").get("quotes", [])
    if not any(q["symbol"] == symbol for q in quotes):
        quotes = call(market + "FollowStock", symbol=symbol).get("quotes", [])
    print(quotes)
    print(call(market + "GetMinutes", symbol=symbol).get("minutes", []))
    print(call(market + "GetKLines", symbol=symbol))
finally:
    call(auth + "Logout")
```

## 目录结构

```text
cmd/                Cobra 命令入口、数据库和用户管理命令
configs/            TOML 配置
proto/              Protobuf 协议定义
pkg/gen/            Protobuf 和 Connect 生成代码
internal/app/       应用装配
internal/config/    配置加载与校验
internal/module/    领域模块和业务服务
internal/server/    HTTP 路由、静态文件与优雅关闭
internal/transport/v1/    认证和行情 Connect RPC v1 接口
pkg/db/             GORM 泛型 DAO、过滤器与查询选项
web/                行情采集管理后台
```

## 开发

使用 Go 1.27.3 或更高版本，先创建 MySQL 数据库 `stocknest` 并在 `configs/config.toml` 配置连接。构建后台页面还需 Node.js 和 npm。

```bash
go mod tidy
make web-install
make web-build
make test
go run ./cmd db migrate
go run ./cmd user create alice
make run
```

开发时可以用 `make dev` 代替 `make run`。项目通过 `go tool gowatch` 启动后端，无需全局安装。
修改 Go 源码、TOML 配置或 `.env` 后，Gowatch 会自动重新编译并重启服务。
监听规则见 `gowatch.yml`，默认跳过 `web/` 和 `data/`。前端开发可另开终端执行 `make web-dev`。

协议代码生成：

```bash
make generate
```

服务默认监听 `http://127.0.0.1:8080`，健康检查地址是 `GET /healthz`。构建前端后，打开服务地址即可进入后台登录页。

登录接口使用 Connect 协议，服务定义是 `stocknest.auth.v1.AuthService`，包括 `Login`、`Logout` 和 `CurrentSession` 三个 unary RPC。

### 自选行情

登录后进入「自选行情」，输入沪深 A 股六位代码（如 `600519`、`000001`）、港股五位代码（如 `00700`）或美股字母代码（如 `AAPL`）。也可以输入带市场前缀的 `SH.600519`、`SZ.000001`、`HK.00700` 或 `US.AAPL`。

添加时，后端向腾讯公开行情接口 `https://qt.gtimg.cn` 发送股票代码，获取有效报价后保存关注关系和首笔快照。无需配置密钥。页面打开时读取已存行情，点击「刷新行情」可批量获取最新报价。接口可能延迟或不可用，刷新失败的股票仍显示上次报价。报价时间按交易所当地时间显示，沪深成交量以手计，港美股以股计。

关注列表按用户隔离。行情快照由所有用户共享，按市场、代码和报价时间去重。取消关注会保留历史快照。登录后可调用 `stocknest.market.v1.MarketService` 的 `ListWatchlist`、`FollowStock`、`UnfollowStock` 和 `RefreshQuotes`，刷新结果中的 `failedSymbols` 列出未获取有效报价的代码。

快照表 `market_quotes` 和三张 K 线表各自使用自增主键 `id`，并以 `(symbol, open_time)` 为联合唯一键。重复同步同一代码和时间的数据会保留原 ID。

快照的 `open_time` 为 UTC 的 `DATETIME`，保留报价时间到秒。接口通过 `quotedAt` 返回交易所当地时间。

### 分钟线、小时线和日线

分钟线、小时线和日线分别存储在 `market_kline_minute`、`market_kline_hour` 和 `market_kline_day`。三张表的 `open_time` 使用 `DATETIME` 存储 UTC 时间。页面拉取区间和结果使用北京时间。

小时线按交易所当地整点划分，日线按当地零点划分，沪深和港股使用北京时间，美股使用纽约时间（含夏令时）。例如北京时间 09:30 的港股行情归入 09:00 开始的小时线。

交易期间只写入分钟线。小时结束或当日收盘后预留 3 分钟接收延迟行情，随后在下一次检查时保存已结束的小时线和日线。按常规收盘时间计算，沪深为 15:00，港股和美股为当地 16:00。收盘时刻标记的分钟也计入当天。服务启动时会从库内已有分钟线补齐缺失的已结束周期，午休和收盘后无需等待下一笔行情。补录或修正已结算的分钟时，同一事务内更新受影响的小时线和已收盘日线。

登录后调用 `POST /stocknest.market.v1.MarketService/GetKLines`，例如 `{"symbol":"US.AAPL","date":"2025-07-07"}`。仅可查询本人自选股，省略 `date` 默认查询交易所当地今天。返回 `hours` 和 `day`，其中 `openTime` 为 UTC 时间。已保存的周期直接读取，未结算的小时按分钟线临时计算，当天日线合并已保存和临时小时线。临时结果标记 `provisional: true`，查询不会写入数据库。

聚合只使用已有分钟，缺失的分钟不会补齐。开盘取首分钟开盘价，收盘取末分钟收盘价，成交量求和。任一分钟缺少最高价或最低价时，对应的极值留空。来源不一致时标记为 `mixed`。

默认启用 `[market] minute_sync = true`。服务运行期间，每分钟按交易所当地工作日和交易时段同步全部用户关注的股票，按代码去重，收盘后继续半小时以接收延迟行情。节假日以数据源实际返回为准。多实例部署建议仅保留一个实例自动拉取分钟线，其他实例设置 `STOCKNEST_MARKET_MINUTE_SYNC=false`。该开关不影响手动拉取和库内 K 线结算。

在「自选行情 → 拉取分钟线」选择单只或全部自选股，按北京时间填写起止分钟（包含两端），点击「开始拉取」。页面显示实际同步条数、来源和时间范围。对应的 `MarketService.PullMinutes` 接收 `symbol`（空表示全部自选股）、`start` 和 `end`（精确到分钟的 RFC 3339 时间，如 `2026-12-28T09:30:00+08:00`）。重复拉取只更新同一股票、同一分钟的记录，不改变定时任务。

东方财富提供最近最多 5 个交易日的开高低收及成交量。接口不可用时，腾讯分时提供沪深和港股最近最多 5 个交易日、美股最近 1 个交易日的分钟价与成交量，缺失的开高低留空，已存的完整行情优先保留。沪深成交量以手计，港美股以股计。数据可能延迟，区间超出覆盖范围时只保存实际返回的分钟。分钟线与腾讯快照独立存储。

### 自动建表

先创建 MySQL 数据库并配置 `[database]`，然后在项目根目录执行以下命令。

```bash
go run ./cmd db migrate --config configs/config.toml
```

命令使用 GORM AutoMigrate 按当前模型初始化用户、会话、关注、行情快照及三张 K 线表。请使用空数据库进行首次初始化。
可重复执行，已有表的字段和索引可能会随模型变更而更新。执行时无需启动 HTTP 服务，也不会创建用户。

### 新增用户

先创建 MySQL 数据库并配置连接，再执行以下命令。无需启动 HTTP 服务。

```bash
go run ./cmd user create alice --config configs/config.toml
```

终端会隐藏密码输入并要求确认。用户名最长 191 个字符，密码不能为空或全为空白，最长 72 字节。
命令会初始化用户和会话表，用 bcrypt 保存密码哈希。新账号可直接登录，同名账号会报错并保留原密码。
脚本可用 `--password-stdin` 从标准输入读取一行密码，例如从受保护的文件读取：

```bash
go run ./cmd user create alice --password-stdin < /run/secrets/alice_password
```

### 服务配置

配置文件是 `configs/config.toml`。配置项可以用 `STOCKNEST_` 前缀的环境变量覆盖，例如：

```bash
STOCKNEST_ADMIN_PORT=9080 go run ./cmd serve
```

管理端的监听地址由 `[admin]` 下的 `host` 和 `port` 设置，对应 `STOCKNEST_ADMIN_HOST` 和
`STOCKNEST_ADMIN_PORT`。所有端点共用 `[server]` 下的 `shutdown_timeout`。
旧版 `[server]` 地址配置和 `STOCKNEST_SERVER_HOST`、`STOCKNEST_SERVER_PORT` 仍可使用。
进程环境变量优先于 `.env`，`.env` 优先于 TOML。同一来源中优先使用管理端的新配置名。

认证配置还支持 `STOCKNEST_AUTH_SESSION_TIMEOUT`，例如 `24h`。也可以设置
`STOCKNEST_WEB_STATIC_DIR`，让服务提供另一个包含 `index.html` 的前端目录。

认证数据使用 MySQL 持久化，数据库配置位于 `[database]`，也支持
`STOCKNEST_DATABASE_HOST`、`STOCKNEST_DATABASE_PORT`、`STOCKNEST_DATABASE_USERNAME`、
`STOCKNEST_DATABASE_PASSWORD` 和 `STOCKNEST_DATABASE_NAME` 等环境变量。登录使用数据库中的启用账号。

## Docker Compose

生产镜像会在构建阶段编译前端，并通过 `deployments/docker-compose.yml` 启动服务：

```bash
docker compose -f deployments/docker-compose.yml up --build -d
```

管理后台默认访问 `http://localhost:8080`。可以用 `STOCKNEST_PORT` 修改宿主机端口。

开发模式会挂载源码，在容器内运行 Gowatch 自动重启后端：

```bash
docker compose -f deployments/docker-compose.yml \
  -f deployments/docker-compose.dev.yml up --build
```
