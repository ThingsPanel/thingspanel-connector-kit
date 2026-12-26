# Zenoh 资源接入 ThingsPanel

本插件直接调用 **Zenoh 官方 `zenoh-plugin-rest`**：通过 Zenoh Get 查询存储或 Queryable 返回的资源，或通过官方 SSE 订阅 PUT/DELETE 事件。每个具体资源 key 对应一个设备，发现与采集使用相同 key。绑定、来源隔离和 MQTT 上报由现有 SDK runtime 负责。

## 当前支持与边界

- 协议依据固定为 Zenoh **1.7.2** REST 插件源码；本插件使用 Go 标准库 HTTP/SSE 客户端，无 Zenoh 原生库、CGO 或另造的桥接接口。其他版本需要先做兼容验收。
- `query`：每次 Discover/Collect 都发起 `GET /<key_expr>`，`Accept: application/json`。只有存储或 Queryable 可返回资源；Zenoh 不会自动保存所有历史发布。没有回复时返回空列表/空采集结果，不伪造设备、不读取缓存。
- `subscribe`：同一 URL，`Accept: text/event-stream`，在响应头到达后监听 `window_ms`，每个 key 取窗口内最后一个 PUT/DELETE。Discover 排除最后事件为 DELETE 的 key；Collect 返回删除标记。窗口为空就是空结果，不代表资源被删除。
- **SSE 是有限窗口，不是持续订阅、事件队列或全量设备目录**。默认 runtime 约每 10 秒触发采集，窗口之间及发现/绑定期间可能漏事件；同窗中间事件也不会逐条上报。需要完整当前值时使用 query 并配置真实存储/Queryable。需要无损事件消费时，本版本不能满足。
- ID 是完整 key（如 `thingspanel/demo/temperature`），不截断、不取 basename。平台设备号还包含 runtime 提供的 `source_id`，不同接入点请使用不同、绑定后固定的 source_id。表达式或来源标识改变可能影响可发现范围和绑定。
- 不向上游发送 PUT/DELETE；不管理路由、存储、客户端发布者或物理设备。这里的 DELETE 仅上报遥测标记，不解绑平台设备，也不会清除平台中已保存的历史属性或设置离线状态。
- REST 地址仅支持 HTTP(S) origin，不支持路径前缀、URL 内凭证、查询参数或重定向。可用 `bearer_token` 对接反向代理；这不是 Zenoh 原生鉴权配置。HTTPS 保持系统证书验证。
- 由于该版官方插件按 URL 原始 path 解释 key，表达式限定为 ASCII 字母、数字及 `_@./*:$-`，不接受空格、中文、百分号、点目录段。通配符以原始 `*` 发送；驱动避免 Go 将其改为 `%2A`。完整 Zenoh 表达式语法由上游验证。
- 单次响应/窗口最多 4 MiB、10000 个样本/事件；SSE 单行或单事件最多 1 MiB。超限、重复查询 key、HTTP 非 200、错误 Content-Type、坏样本、上游 `ERROR`、提前断流、父调用取消均报错，不将部分结果当作成功。`ERROR` 是官方错误样本的保留 key，不能作为正常设备 key 使用。

## 接入点配置

可复制 [examples/access-point.json](examples/access-point.json)。在平台的服务接入点中填写这些参数，设备级配置由 runtime 自动绑定，不要手填 `remote_id`。

| 参数 | 必填 | 含义 |
| --- | --- | --- |
| `rest_url` | 是 | 例如 `http://127.0.0.1:8000`，必须从插件进程/容器可达 |
| `key_expr` | 是 | 例如 `thingspanel/demo/**`，无前导 `/` |
| `mode` | 否 | `query`（默认）或 `subscribe` |
| `timeout_ms` | 否 | 请求总超时，100–12000，默认 12000 毫秒 |
| `window_ms` | 否 | SSE 响应头之后的监听时长，100–10000，默认 2000 毫秒，必须小于 timeout_ms |
| `bearer_token` | 否 | 反向代理 Bearer 凭证，错误信息不会返回响应正文 |
| `source_id` | runtime 表单加入 | 接入点唯一标识，绑定后保持固定 |

总超时包含连接和读响应的时间，若上游响应头耗时过长，SSE 窗口也可能因总超时失败。runtime 对每次采集还有 15 秒父超时。

## 遥测映射

上游 `[{"key":"thingspanel/demo/temperature","value":{"temperature":21.5},"encoding":"application/json","timestamp":null}]` 会产生：

```json
{
  "thingspanel/demo/temperature": {
    "temperature": 21.5,
    "_zenoh": {
      "key": "thingspanel/demo/temperature",
      "encoding": "application/json",
      "deleted": false
    }
  }
}
```

外层 key 用于 runtime 找到已绑定设备，不作为额外设备号。JSON 对象字段直接作为遥测字段；嵌套对象/数组原样保留，需要平台物模型支持相应类型。非对象值统一放在 `value`，包含字符串、数组、数字、布尔和 null。数字使用 `json.Number`，防止大整数先经 float64 丢精度。

`_zenoh` 是保留字段；若上游 JSON 对象已有此字段，Collect 明确报错，避免覆盖。非空 timestamp 原样保留 HLC 字符串，不假装它是 Unix 时间。DELETE 仅含 `_zenoh`，其中 `deleted:true`，不发送先前 payload。

官方插件会将二进制/未知 encoding 编成 Base64 字符串，本驱动按原样放入 `value` 并保留 encoding。官方也可能把错误 JSON/无效 UTF-8 fallback 成 Base64；该信封不能无歧义区分所有 fallback，本驱动不猜测、不自动二次解析字符串、不反解二进制。

## 构建与安装

在本目录执行，需 Go 1.22+；实际验证使用 Go 1.26.2：

```sh
go mod download
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
CGO_ENABLED=0 go build -trimpath -o zenoh-connector .
```

已有独立 go.mod/go.sum、Dockerfile、device-connector.yaml 和市场条目示例。构建容器：

```sh
docker build -t zenoh-connector:1.0.0 .
```

由平台安装时将 `device-connector.yaml` 的示例 image 及市场条目中的全零 image_id 替换成实际制品信息，注入平台分配的实例身份与运行凭证。原始条目是模板，不是已经发布的镜像。

手工启动插件进程（以下地址须替换为实际平台环境）：

```sh
export CONNECTOR_SERVICE_IDENTIFIER=zenoh
export CONNECTOR_INSTANCE_ID=zenoh-1
export CONNECTOR_LISTEN_ADDR=:9001
export THINGSPANEL_BACKEND_URL=http://backend:9999
export TP_MQTT_BROKER=tcp://mosquitto:1883
export TP_PLUGIN_RUNTIME_TOKEN_FILE=/run/secrets/zenoh-runtime-token
./zenoh-connector
```

平台令牌文件由平台提供；插件每 60 秒同步绑定，可用 `SERVICE_SYNC_INTERVAL` 调整（至少 5 秒）。容器中的 `127.0.0.1` 是容器自身，请在平台接入点里使用实际可达的 Zenoh REST 服务地址。

## 真正的官方路由器复现

从 [Zenoh 1.7.2 官方发行页](https://github.com/eclipse-zenoh/zenoh/releases/tag/1.7.2) 安装对应系统的 zenohd，或按官方说明自行构建同版本。确认 `zenohd --version` 为 1.7.2。官方发行的 zenohd 静态包含 REST 和 storage_manager 插件，不需要本项目实现额外桥接服务。

本地路由器启动命令（此步骤由使用者主动运行，本任务未部署路由器）：

```sh
zenohd -c examples/zenoh-router.json5
```

配置将 REST 绑定本机 8000，原生 Zenoh 绑定本机 7447，并为 `thingspanel/demo/**` 创建内存存储。此样例存储重启后清空。现有生产环境应接自己的 Queryable/存储，不要把这个样例当持久化部署方案。

另一个终端写入并查询自己的测试资源：

```sh
curl --fail -X PUT -H 'Content-Type: application/json' \
  --data '{"temperature":21.5,"sequence":9007199254740993}' \
  http://127.0.0.1:8000/thingspanel/demo/temperature
curl --fail -H 'Accept: application/json' \
  'http://127.0.0.1:8000/thingspanel/demo/**'
ZENOH_LIVE_URL=http://127.0.0.1:8000 \
  GOMAXPROCS=2 go test -p 2 -run '^TestLiveZenohREST$' -v .
```

将 temperature 改成 24.75 再运行测试可验证后续读取；默认测试不会自动连接真实路由器。可用 `ZENOH_LIVE_KEY_EXPR` 指定已有资源范围，用 `ZENOH_LIVE_BEARER_TOKEN` 接反向代理。可选 live 测试只读，且要求发现与采集期间资源不消失。

验证官方变化流时先保持终端订阅，再在另一终端 PUT 和 DELETE 测试 key：

```sh
curl --fail -N -H 'Accept: text/event-stream' \
  'http://127.0.0.1:8000/thingspanel/demo/**'
```

插件服务接入点选 `mode:subscribe` 后，会读同一官方流的有限窗口；需要在对应窗口内持续产生真实事件，不能期待发现查询能列出从未存储或尚未发布的 key。

## 完全离线的样本与测试

[testdata/query.json](testdata/query.json)、[query-updated.json](testdata/query-updated.json) 和 [events.sse](testdata/events.sse) 是按官方 1.7.2 信封**人工编写的可复现样本**，不是设备录制或真实路由器抓包。测试通过 httptest 上游服务实际运行 Discover 与 Collect，检查路径、通配符、Accept、Bearer、刷新值、稳定 ID、整数精度、PUT/DELETE、CRLF、多行、取消、断流、畸形和大小限制。保留的 runtime 测试还验证绑定、凭证轮换、解绑；新增 runtime 集成测试验证不同 source_id 的设备号隔离。

依赖已下载或预装 Go module cache 后，断网运行：

```sh
GOPROXY=off GOMAXPROCS=2 go test -p 2 ./...
```

离线观察 HTTP 信封，可单独启动明确标记为样本的回放工具：

```sh
go run ./cmd/rest-fixture
```

再执行：

```sh
curl --fail -H 'Accept: application/json' \
  'http://127.0.0.1:18000/thingspanel/demo/**'
curl --fail -N --max-time 2 -H 'Accept: text/event-stream' \
  'http://127.0.0.1:18000/thingspanel/demo/**'
ZENOH_LIVE_URL=http://127.0.0.1:18000 \
  GOMAXPROCS=2 go test -p 2 -run '^TestLiveZenohREST$' -v .
```

这里最后一条只是连回放服务验证驱动通路，不构成真正 Zenoh 验收。SSE curl 到 2 秒时预期以超时退出。工具默认只监听本机，只支持 `GET /thingspanel/demo/**`，不实现 Zenoh 协议、不用于部署。`-query testdata/query-updated.json` 可改用变化后的快照；查询文件每次请求重新读取。

## 依赖、许可与参考

详见 [DEPENDENCIES.md](DEPENDENCIES.md)。本次未新增 Go 第三方依赖。实际路由器、生产权限、真实 Queryable/发布者、平台完整安装上报和长期运行仍需验收；当前通过的是本地驱动/SDK runtime 测试与交叉编译。

- [官方 REST API](https://zenoh.io/docs/apis/rest/)：Get 与 SSE 基本语义；其说明中的旧字段 time 不作为本实现的信封依据。
- [1.7.2 REST 实现](https://github.com/eclipse-zenoh/zenoh/blob/1.7.2/plugins/zenoh-plugin-rest/src/lib.rs)：JSONSample、编码、ERROR、PUT/DELETE SSE 和原始 URL path 的实际行为。
- [1.7.2 REST 插件安装说明](https://github.com/eclipse-zenoh/zenoh/blob/1.7.2/plugins/zenoh-plugin-rest/README.md)：插件已静态编入 zenohd。
- [官方存储与查询示例](https://zenoh.io/docs/getting-started/first-app/)：默认无存储，memory storage 与 Queryable 的用途。
- [1.7.2 zenohd 参数](https://github.com/eclipse-zenoh/zenoh/blob/1.7.2/zenohd/README.md)：REST 监听配置、插件和存储启动参数。
