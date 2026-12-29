# StockNest

StockNest 采集沪深 A 股、港股和美股的行情快照与分钟线，汇总小时线和日线，并通过 HTTP 接口向外部应用提供数据。后台用于管理股票库和采集开关、刷新报价和补拉分钟线。

## 外部接口

先按下方开发步骤启动服务并创建账号。客户端通过 Connect 协议发送 JSON POST 请求，登录后携带 `stocknest_session` Cookie。所有登录账号共享股票库、采集设置和行情数据。跨机器部署请使用 HTTPS 保护登录凭证和会话。

行情接口的路径前缀为 `/stocknest.market.v1.MarketService/`。完整字段见 [market.proto](proto/stocknest/market/v1/market.proto)。

| 方法 | 请求体示例 | 用途 |
| --- | --- | --- |
| `AddStock` | `{"symbol":"00700"}` | 录入共享股票库，返回代码、名称、币种和采集开关 |
| `ListStocks` | `{}` | 读取共享股票库 |
| `ListQuotes` | `{}` | 读取股票库中每只已有快照的股票的最新报价 |
| `GetMinutes` | `{"symbol":"US.AAPL","date":"2025-07-07"}` | 按时间升序读取已入库的分钟线 `minutes` |
| `GetKLines` | `{"symbol":"US.AAPL"}` | 查询小时线 `hours` 和日线 `day` |
| `SetStockCollection` | `{"symbol":"US.AAPL","enabled":false}` | 关闭该股票的数据采集，传 `true` 开启 |
| `RefreshQuotes` | `{}` | 批量抓取已开启采集的股票报价 |
| `PullMinutes` | `{"symbol":"US.AAPL","start":"2025-07-07T09:30:00-04:00","end":"2025-07-07T10:00:00-04:00"}` | 从数据源补拉指定时段，返回每只股票的采集结果。实际使用时选择最近的交易日 |

前三个方法只读库内数据。两种 K 线查询的 `date` 均为交易所当地日期，默认当天。价格和成交量在 JSON 中以字符串表示。无记录时响应可能省略空数组，客户端可按空列表处理。未登录或会话过期返回 HTTP 401。

以下 Python 3 示例仅使用标准库。示例将 `US.AAPL` 加入股票库，读取已有的快照和当日 K 线。新股票可能暂无数据。可调用 `RefreshQuotes` 获取快照，等待自动同步或调用 `PullMinutes` 获取分钟线。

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
    call(market + "AddStock", symbol=symbol)
    quotes = call(market + "ListQuotes").get("quotes", [])
    print([q for q in quotes if q["symbol"] == symbol])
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
  src/api/          认证、行情和监控接口
  src/components/   可复用的界面组件
  src/composables/  Vue 组合式函数
  src/constants/    常量和状态文案
  src/gen/          Protobuf TypeScript 消息和服务定义
  src/layouts/      后台布局与侧栏
  src/router/       路由和页面导航配置
  src/stores/       共享会话状态
  src/styles/       全局样式
  src/types/        TypeScript 类型
  src/utils/        通用工具函数
  src/views/        登录页和业务页面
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

修改 `proto/` 下的协议后，在仓库根目录运行 Buf。项目使用 Buf v2 配置，已用 Buf CLI 1.70.0 验证。首次生成前安装 [Buf CLI](https://buf.build/docs/installation/) 和以下本地插件，确保插件在 `PATH` 中。

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
go install connectrpc.com/connect/v2/cmd/protoc-gen-connect-go@v2.0.0
npm install -g @bufbuild/protoc-gen-es@2.11.0
```

`make proto-lint` 按 Buf STANDARD 检查协议。协议目录与包名一致，每个 RPC 使用独立的 `方法名Request` 和 `方法名Response`。`make generate` 按 `go_package` 将 Go 和 Connect Go 代码写入 `pkg/gen/`，将 TypeScript 定义写入 `web/src/gen/stocknest/`。

```bash
make proto-lint
make generate
```

服务默认监听 `http://127.0.0.1:8080`，健康检查地址是 `GET /healthz`。构建前端后，打开服务地址即可进入后台登录页。

侧栏一级菜单依次为运行概览（`/monitor/overview`）、行情快照（`/quotes`）、添加股票（`/stocks`）、交易市场（`/exchanges`）、执行记录（`/monitor/runs`）和股票采集状态（`/monitor/stocks`）。运行概览和执行记录仅对监控管理员可见。各页面均可直接访问和收藏。访问旧地址 `/monitor` 时，监控管理员进入运行概览，普通账号进入股票采集状态。未登录时会先显示登录页，登录成功后进入原地址。根路径和未知页面默认跳转到行情快照。

登录接口使用 Connect 协议，服务定义是 `stocknest.auth.v1.AuthService`，包括 `Login`、`Logout` 和 `CurrentSession` 三个 unary RPC。

### 添加股票

登录后点击侧栏「添加股票」，输入股票代码，按回车或点击「添加股票」。系统从腾讯行情获取股票名称和币种，按标准代码去重，写入共享股票库 `market_stocks`。新股票默认开启采集，重复添加保留原设置。录入只保存股票信息，不写入报价快照。

在「添加股票」的「数据采集」列切换开关。所有登录账号都可以修改，设置全局生效。关闭后，新的定时同步、手动补拉和报价刷新都会跳过这只股票。已保存的快照、分钟线和 K 线仍可查询，库内结算照常进行。接口返回的 `collectionEnabled` 为 `true` 表示开启，值为 `false` 时 JSON 响应可能省略该字段。

升级前备份数据库，停止服务后执行 `go run ./cmd db migrate` 并重新构建前后端。迁移为已有股票添加 `market_stocks.collection_enabled`，默认开启。旧的个人关注表不再读写，迁移不会删除该表。原个人关注接口已移除，客户端请改用股票库接口和 `ListQuotes`。

支持沪深 A 股六位代码（如 `600519`、`000001`）、港股五位代码（如 `00700`）和美股字母代码（如 `AAPL`）。也可以输入带市场前缀的 `SH.600519`、`SZ.000001`、`HK.00700` 或 `US.AAPL`。

点击股票库「所属市场」列的市场名称，可查看市场代码、当地时区和各段交易时间。市场资料加载失败时，列表仍显示市场代码，点击代码可重试。

### 行情快照

页面打开时读取已存行情，点击「刷新行情」可批量获取最新报价。接口可能延迟或不可用，刷新失败的股票仍显示上次报价。报价时间按交易所当地时间显示，沪深成交量以手计，港美股以股计。

行情快照由所有用户共享，按市场、代码和报价时间去重。`RefreshQuotes` 刷新结果中的 `failedSymbols` 列出未获取有效报价的代码。

`market_exchanges` 和 `market_stocks` 使用自增主键 `id`，分别保留 `code` 和 `symbol` 的唯一约束。股票通过 `exchange_id` 关联交易所。

三张 K 线表通过 `stock_id` 关联股票，使用 `(stock_id, open_time)` 联合唯一键。快照表 `market_quotes` 继续使用 `(symbol, open_time)` 联合唯一键。重复同步会保留原行 ID。对外接口仍按股票代码查询。

MySQL 索引名省略表名，唯一索引使用 `uk_` 前缀，普通索引使用 `idx_` 前缀。执行 `db migrate` 时会先重命名已有索引，再同步模型。

快照的 `open_time` 为 UTC 的 `DATETIME`，保留报价时间到秒。接口通过 `quotedAt` 返回交易所当地时间。

### 交易市场

升级后先执行 `go run ./cmd db migrate`，初始化 `market_exchanges`。重复执行会保留已保存的交易时段。登录后进入「交易市场」，点击「设置时段」即可修改开市、闭市时间。各账号共享设置，保存后自动采集和结算在下一次检查时使用新时间，手动补拉仍按指定区间执行。

| 市场 | 当地时区 | 默认交易时段 |
| --- | --- | --- |
| 沪市 SH、深市 SZ | Asia/Shanghai | 09:30–11:30、13:00–15:00 |
| 港股 HK | Asia/Hong_Kong | 09:30–12:00、13:00–16:00 |
| 美股 US | America/New_York | 09:30–16:00 |

「新增市场」可登记其他市场的代码、名称、IANA 时区和交易时段。市场代码为 2 至 12 位字母或数字，以字母开头。交易时段使用当地 24 小时制，按时间顺序填写，同一天内不能重叠或跨午夜。现有行情源仅支持上表四个市场，新增市场不会自动接入报价或分钟线。

以下接口均需登录，使用上文的 `MarketService` 路径前缀。

| 方法 | 请求体示例 | 用途 |
| --- | --- | --- |
| `ListExchanges` | `{}` | 查询交易市场及交易时段 |
| `AddExchange` | `{"code":"JP","name":"东京","timeZone":"Asia/Tokyo","sessions":[{"open":"09:00","close":"11:30"},{"open":"12:30","close":"15:30"}]}` | 新增市场 |
| `SetTradingHours` | `{"code":"US","sessions":[{"open":"09:30","close":"16:00"}]}` | 替换指定市场的全部时段 |

### 分钟线、小时线和日线

分钟线、小时线和日线分别存储在 `market_kline_minute`、`market_kline_hour` 和 `market_kline_day`。三张表的 `open_time` 使用 `DATETIME` 存储 UTC 时间。页面拉取区间和结果使用北京时间。

小时线按交易所当地整点划分，日线按当地零点划分，沪深和港股使用北京时间，美股使用纽约时间（含夏令时）。例如北京时间 09:30 的港股行情归入 09:00 开始的小时线。

小时结束或当日最后一个交易时段闭市后预留 3 分钟接收延迟行情，随后在下一次检查时保存已结束的小时线和日线。收盘时刻标记的分钟也计入当天。服务启动时会从库内已有分钟线补齐缺失的已结束周期，午休和收盘后无需等待下一笔行情。补录或修正已结算的分钟时，同一事务内更新受影响的小时线和已收盘日线。

登录后调用 `POST /stocknest.market.v1.MarketService/GetKLines`，例如 `{"symbol":"US.AAPL","date":"2025-07-07"}`。可查询股票库中的股票，省略 `date` 默认查询交易所当地今天。返回 `hours` 和 `day`，其中 `openTime` 为 UTC 时间。已保存的周期直接读取，未结算的小时按分钟线临时计算，当天日线合并已保存和临时小时线。临时结果标记 `provisional: true`，查询不会写入数据库。

聚合只使用已有分钟，缺失的分钟不会补齐。开盘取首分钟开盘价，收盘取末分钟收盘价，成交量求和。任一分钟缺少最高价或最低价时，对应的极值留空。来源不一致时标记为 `mixed`。

默认启用 `[market] minute_sync = true`。服务运行期间，每分钟按交易所当地工作日和交易时段同步股票库中已开启采集的股票，按代码去重，每个时段闭市后继续半小时以接收延迟行情。节假日以数据源实际返回为准。多实例部署建议仅保留一个实例自动拉取分钟线，其他实例设置 `STOCKNEST_MARKET_MINUTE_SYNC=false`。该开关不影响手动拉取和库内 K 线结算。

在「行情快照 → 拉取分钟线」选择单只或全部已开启采集的股票，按北京时间填写起止分钟（包含两端），点击「开始拉取」。页面显示实际同步条数、来源和时间范围。对应的 `MarketService.PullMinutes` 接收 `symbol`（空表示全部已开启采集的股票）、`start` 和 `end`（精确到分钟的 RFC 3339 时间，如 `2026-12-28T09:30:00+08:00`）。重复拉取只更新同一股票、同一分钟的记录，不改变定时任务。

东方财富提供最近最多 5 个交易日的开高低收及成交量。接口不可用时，腾讯分时提供沪深和港股最近最多 5 个交易日、美股最近 1 个交易日的分钟价与成交量，缺失的开高低留空，已存的完整行情优先保留。沪深成交量以手计，港美股以股计。数据可能延迟，区间超出覆盖范围时只保存实际返回的分钟。分钟线与腾讯快照独立存储。

### 采集监控

升级前停止所有服务实例并备份数据库，运行 `go run ./cmd db migrate`、`make web-build` 后再启动服务。迁移会创建或升级 `market_task_states`、`market_task_runs`、`market_task_items`。MySQL 会先复制历史记录，再切换表名，旧表保留为原表名加 `_before_datetime` 后缀。请预留复制所需的磁盘空间。

三张监控表的时间点统一使用 UTC `DATETIME(3)`。迁移会转换旧的毫秒时间戳，缺失时间由 `0` 改为 `NULL`。明细的 `duration` 仍以毫秒计。实例状态表使用自增主键 `id` 和唯一索引 `uk_instance`。监控不推断升级前未记录的执行结果。

在 `configs/config.toml` 的已有 `[market]` 段里设置以下选项，示例中的 `alice` 请替换为实际登录名。

```toml
monitor_admins = ["alice"]
delay_minutes = 3
stale_minutes = 5
```

也可以设置 `STOCKNEST_MARKET_MONITOR_ADMINS=alice,bob`、`STOCKNEST_MARKET_DELAY_MINUTES` 和 `STOCKNEST_MARKET_STALE_MINUTES`。用户名按数据库中保存的大小写精确匹配。默认管理员名单为空，所有登录账号都能查看股票库的采集状态。已关闭的股票显示为“已关闭”，不计入市场采集统计。

- 「运行概览」每 15 秒刷新。定时任务只显示活跃实例，已停止或心跳超过 2 分钟未更新的实例不再列出。多实例同时开启分钟线采集会提示重复调度。
- 「最近 60 分钟」按分钟线采集和 K 线结算分两行，合并各实例的历史记录。同一格有多个批次时优先显示异常，状态相同则显示计划时间较晚的批次。点击可查看该批次，其余批次可在「执行记录」按实例编号核对。红框表示有漏执行。
- 超过 60 秒仍在运行的批次显示超时。计划时间过 5 秒仍无记录暂计漏执行，迟到的记录会修正统计。启动前、停止后和关闭自动采集的时段不计漏执行。
- 今日检查按北京时间统计，包含休市跳过。近 24 小时分钟线成功率按股票尝试次数计算，备用源成功计入成功，无数据单列并计入分母。重复写入同一分钟也算成功，最新分钟以数据库中的实际时间为准。
- 「执行记录」保留 90 天的定时检查、启动结算、手动刷新及补拉批次，明细保留 14 天，过期后分批清理。按股票筛选依赖明细。点击有记录的时间格可查看执行详情，K 线结算成功表示已检查该股票并完成需要的结算。
- 「股票采集状态」按市场时区和交易时段判断，默认超过 3 分钟显示延迟，超过 5 分钟显示滞后待确认。午休、休市和延迟采集窗口不累计延迟。连续失败 3 次标记失败，手动补拉不改变定时失败计数。节假日或停牌也可能导致数据滞后。
- `MarketService` 的 `ListStockCollectionStatus` 返回股票库中所有股票的状态及当前账号的监控权限。`GetCollectionOverview`、`ListTaskRuns`、`GetTaskRun` 仅监控管理员可用。查询不访问行情源。监控接口使用 Unix 毫秒时间戳，执行记录的 `start` 包含起点，`end` 不包含终点。
- `ListTaskRuns` 的 `page` 从 1 开始，`pageSize` 可选 10、20、50，省略时兼容旧版每页 25 条。响应的 `total` 为符合筛选条件的记录总数。执行记录页面默认每页 20 条，显示总页数，支持输入页码跳转。

### 自动建表

先创建 MySQL 数据库并配置 `[database]`，然后在项目根目录执行以下命令。

```bash
go run ./cmd db migrate --config configs/config.toml
```

首次初始化请使用空数据库。旧版按股票代码保存 K 线的部署需要离线升级。

1. 停止所有写入实例和定时任务，备份数据库，预留可容纳五张表副本的磁盘空间。
2. 执行上面的迁移命令。迁移会保留交易时段，补齐历史 K 线及快照中缺少的股票，优先采用最近快照的名称和币种。没有快照时以代码作名称，按市场确定币种。
3. MySQL 在复制并检查行数后一次切换表名。旧表保留为带 `_before_stock_ids` 后缀的备份。核对三张 K 线表的行数、原有 ID、时间及关联股票后，再启动新版服务。迁移中断时先检查原表、备份和 `_next` 暂存表，避免覆盖数据。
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
