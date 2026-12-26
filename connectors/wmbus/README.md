# Wireless M-Bus ThingsPanel 连接器

连接器读取 `wmbusmeters` 解码后的 JSON Lines 文件或 HTTP JSONL 流。接收器、无线制式、仪表解密密钥与仪表驱动仍由现场的 `wmbusmeters` 进程配置。现场可通过 `--format=json` 和 `shell=` 将每条已解码读数追加到共享文件，本地/联网部署也可将同格式 JSONL 暴露为 HTTP(S) 响应。

## 接入边界

- 当前版本接入的是 `wmbusmeters` 解码输出，不直接打开 USB/串口接收器，也不自行解码无线电报文。
- `Discover` 只会发现 JSONL 文件中出现过且带有 `id` 的仪表。仪表必须已被现场的 `wmbusmeters` 配置识别并解码。
- 设备稳定 ID 是上游 JSON 的 `id` 字段，读数也按此 ID 返回。文件中同一 ID 多次出现时，最后一条记录作为最新读数。
- JSONL 文件需要由运行连接器的环境只读挂载。`source_id` 是接收器/数据源的固定编号，绑定后不要更改。
- 若配置 `endpoint`，连接器会 GET 该 HTTP(S) 地址并把响应按 JSONL 解析。配置了 `endpoint` 时优先使用它，适合与同网络的解码桥接服务连接。
- 上游加密电报需要在 `wmbusmeters` 侧提供正确密钥。没有解密密钥时，连接器无法补解密或还原缺失字段。

## 配置与启动

在运行 `wmbusmeters` 的主机上先准备共享目录，并确保它对运行 `wmbusmeters` 的账号可写：

```sh
sudo install -d -o wmbusmeters -g wmbusmeters /var/lib/wmbusmeters
sudo -u wmbusmeters touch /var/lib/wmbusmeters/readings.jsonl
```

在现有 `/etc/wmbusmeters.conf` 中配置接收器、JSON 输出和追加命令。下例使用 IMST `im871a` 接收器，实际设备名、模式和仪表配置按现场硬件及仪表调整：

```ini
device=/dev/ttyUSB0:im871a
loglevel=normal
format=json
shell=printf '%s\n' "$METER_JSON" >> /var/lib/wmbusmeters/readings.jsonl
```

`wmbusmeters` 还需要按其配置格式在 `/etc/wmbusmeters.d/` 中配置要解码的仪表。用真实接收器前先确认该配置能产生 JSON 输出：

```sh
sudo systemctl restart wmbusmeters
sudo tail -n 5 /var/lib/wmbusmeters/readings.jsonl
```

JSONL 行应是解码后的仪表对象，至少包含稳定 `id`，例如 `{"name":"Meter-A","id":"12345678","total_m3":6.388,"timestamp":"2024-06-01T12:30:00Z"}`。`--format=json` 的其他字段会原样作为 ThingsPanel 遥测上报。

在 ThingsPanel 服务配置中设置：

```json
{"source_id":"plant-a-wmbus-01","readings_file":"/var/lib/wmbusmeters/readings.jsonl"}
```

若连接器在容器中运行，需将同一主机目录挂载到容器内相同路径，且容器用户可读。例如 Docker Compose 可给连接器服务添加：

```yaml
volumes:
  - /var/lib/wmbusmeters:/var/lib/wmbusmeters:ro
```

连接器本身启动命令仍为 SDK 容器入口 `/app`。本地编译与运行可用：

```sh
cd connectors/wmbus
go build -o wmbus-connector .
./wmbus-connector
```

进程还需设置 SDK 要求的 `CONNECTOR_SERVICE_IDENTIFIER`、`CONNECTOR_INSTANCE_ID`、平台地址及运行令牌环境变量。容器部署时还需配置 `TP_MQTT_BROKER`。此示例只说明连接器侧文件挂载，不代表已经部署或连接真实接收器。

## 离线测试

`testdata/wmbusmeters.jsonl` 是可离线重放的上游 JSON 行样本。运行：

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

## 上游参考、依赖与许可

- [wmbusmeters 官方仓库与使用说明](https://github.com/wmbusmeters/wmbusmeters) 说明了无线 M-Bus 接收解码、JSON 输出以及 `METER_JSON` shell 环境变量。本连接器使用其解码后的 JSON 输出约定，不链接或嵌入其代码。
- [wmbusmeters 手册](https://github.com/wmbusmeters/wmbusmeters/blob/master/wmbusmeters.1) 记录 `--format=json` 和 `--shell` 选项。
- 上游项目声明 GPL-3.0-or-later。连接器与它作为独立进程通过 JSONL 文件交互，未复制其实现。
- Go 依赖由独立 `go.mod` 固定：SDK `github.com/thingspanel/device-connector-sdk-go v1.1.0`，Paho `github.com/eclipse/paho.mqtt.golang v1.5.0`，以及 `github.com/gorilla/websocket v1.5.3`、`golang.org/x/net v0.27.0`、`golang.org/x/sync v0.7.0`；校验和记录在 `go.sum`。Paho v1.5.0 附 EPL-2.0 / EDL-1.0 双许可文本，Gorilla 与 Go x 项目采用 BSD 风格许可。已缓存的 SDK v1.1.0 模块目录没有携带许可文件，需从 SDK 发布方确认其许可后再作分发合规判断。

## 尚待现场验证

还没有在真实接收器、实际仪表、带密钥电报、容器共享目录和 ThingsPanel 平台完成联调。上游仪表字段由各自 `wmbusmeters` 驱动决定，连接器保留字段名和值，不做跨仪表字段统一或单位换算。JSONL 文件会持续增长，部署方应配置轮转或清理策略，并确保轮转时追加目标路径仍可用。
