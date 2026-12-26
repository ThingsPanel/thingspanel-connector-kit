# 欧姆龙 Host Link 连接器

本连接器通过 TCP 连接到串口服务器的透明透传端口，向欧姆龙 PLC 发送 Host Link C-mode `RD` 命令读取连续 DM 字，并验证每条响应的 FCS。它不配置串口服务器，也不直接打开本机串口。

## 接入配置

复制 [sample-config.json](sample-config.json) 并修改 `host`、`port` 和点位。`source_id` 由运行层维护，需在接入点创建后保持不变。每个点位的 `id` 是平台发现与采集对应使用的稳定 ID，`name` 用作发现名称，遥测按 `dm0100` 这样的字段名返回 16 位无符号原始字。`address` 为 DM 起始地址，`words` 为连续字数，支持 1 到 30 字。

串口服务器需设为透明 TCP Server/Client 转发模式，并与 PLC 侧 Host Link 串口设置一致。驱动不协商波特率、校验位、停止位或流控。若设备要求特定的串口参数，请先在串口服务器中配置。每次采集打开一个 TCP 连接，按点位顺序逐条读取。

## 构建和运行

本目录是独立 Go module，可本地构建，也可通过现有 Dockerfile 打包。

```sh
cd connectors/hostlink
go build -o hostlink-connector .
docker build -t hostlink-connector:local .
docker run --rm -p 9001:9001 \
  -e CONNECTOR_SERVICE_IDENTIFIER=hostlink \
  -e CONNECTOR_INSTANCE_ID=local-dev \
  -e THINGSPANEL_BACKEND_URL=http://thingspanel.example \
  -e TP_PLUGIN_RUNTIME_TOKEN='由安装器注入的运行令牌' \
  -e TP_MQTT_BROKER=tcp://mqtt.example:1883 \
  hostlink-connector:local
```

实际部署应由 ThingsPanel Device Connector Runtime 注入身份、平台地址和 MQTT 配置。上面的 `docker run` 是变量齐全的启动示例，示例地址和令牌需要替换。离线执行下面命令可运行本目录协议样本测试，无需连接 PLC 或串口设备。

```sh
GOMAXPROCS=2 go test -p 2 ./...
```

## 协议与依赖

- 欧姆龙 [Host Link Units System Manual W182-E1-1A](https://edata.omron.com.au/eData/Networks/Host_Link/W182-E1-1A.pdf)，DM Area Read 及 FCS Calculation 章节。C-mode 命令以 `@` 开始，以 `*`、CR 结束，FCS 是从 `@` 起至 FCS 之前所有字符的逐字节 XOR。
- 欧姆龙 [Host Link 命令样例](https://automation-knowledge-base.omron.eu/support/solutions/articles/103000351547-sample-programs-for-host-link-commands)，展示 `RD` 读连续 DM 字的指令格式。
- `github.com/thingspanel/device-connector-sdk-go v1.1.0`，用于 ThingsPanel 连接器运行层。本模块上游仓库未在已检出的模块目录附带 LICENSE 文件，发布前应由依赖治理流程确认其许可声明。
- `github.com/eclipse/paho.mqtt.golang v1.5.0`，EPL-2.0 / EDL-1.0。
- 间接依赖 `gorilla/websocket v1.5.3` 为 BSD-2-Clause，`golang.org/x/net v0.27.0` 与 `golang.org/x/sync v0.7.0` 为 BSD-3-Clause。

## 范围

当前实现覆盖透明 TCP 转串口、C-mode `RD` 命令、FCS 校验、单字及连续 DM 字采集。它不支持 FINS、Host Link 命令写入、位寻址、计时器/计数器区、多帧长响应、动态串口参数设置或真实 PLC 的型号差异适配。设备侧通信和寄存器语义仍需在目标 PLC 上验收。
