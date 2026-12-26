# ThingsPanel IgH EtherCAT Connector

该连接器通过 IgH EtherCAT Master 自带的 `ethercat` 命令发现总线从站，并对每个从站执行显式配置的 CoE SDO 上传读取。连接器本身不实现 EtherCAT 主站，不启动主站，不修改从站状态，也不写入 SDO。

## 适用范围

- 运行环境已经安装并启动 IgH EtherCAT Master，且 `ethercat` 命令可以访问指定主站。
- 采集对象支持 CoE SDO 上传。需要根据设备 ESI、对象字典或厂家资料配置索引、子索引和数据类型。
- 发现 ID 使用 IgH 显示的绝对环位置，例如 `position-1`。总线拓扑保持不变时 ID 可复现，插拔或调换从站后环位置可能改变。
- telemetry 包含从站名称、位置、别名、状态，以及配置的 SDO 值。SDO 是邮箱访问，轮询速度受设备和主站响应时间约束。
- 本连接器不读取 PDO 周期过程数据，不提供实时控制，不支持 SoE、FoE 或厂家私有邮箱对象。

## 配置

平台接入点配置示例：

```json
{
  "source_id": "line-a-master-0",
  "master_index": 0,
  "timeout_ms": 5000,
  "objects": [
    {
      "name": "device_serial",
      "index": "0x1018",
      "subindex": "4",
      "type": "uint32",
      "scale": 1
    },
    {
      "name": "measured_value",
      "index": "0x2000",
      "subindex": "1",
      "type": "int16",
      "scale": 0.01
    }
  ]
}
```

索引范围为 16 位，子索引范围为 8 位。支持 bool、int8/16/32/64、uint8/16/32/64、float、double 和 string。每个对象的 name 必须唯一。没有配置 objects 时仍可发现从站，并采集从站状态信息。

## 宿主机安装和检查

请按目标 Linux 发行版和网卡驱动方式安装 IgH EtherCAT Master。先在宿主机检查主站和从站：

```sh
ethercat master
ethercat -m 0 slaves
ethercat -m 0 upload --position 1 --type uint32 0x1018 0x04
```

最后一条仅上传读取对象字典中的厂商 ID 对象，不执行写入。实际设备的采集对象应由设备文档确定。

## 在容器中运行

容器镜像不内置 IgH 主站或 `ethercat` 命令。将宿主机可用的 CLI、其配置文件和主站字符设备映射进容器，并根据宿主机设备权限调整运行用户。示例命令中的路径和组号需按现场系统确认：

```sh
docker build -t thingspanel-ethercat:1.0.0 .
docker run --rm \
  --device=/dev/EtherCAT0:/dev/EtherCAT0 \
  -v /usr/bin/ethercat:/usr/bin/ethercat:ro \
  -v /etc/ethercat.conf:/etc/ethercat.conf:ro \
  --group-add "$(stat -c %g /dev/EtherCAT0)" \
  -e CONNECTOR_SERVICE_IDENTIFIER=ethercat \
  -e CONNECTOR_INSTANCE_ID=ethercat-line-a \
  -e CONNECTOR_RUNTIME_TOKEN=替换为平台运行令牌 \
  -e CONNECTOR_BACKEND_URL=http://平台地址 \
  -e CONNECTOR_MQTT_BROKER=tcp://MQTT地址:1883 \
  thingspanel-ethercat:1.0.0
```

若宿主机 IgH CLI 使用其他配置位置，应将其只读挂载到对应位置。部署前请确认 CLI 在容器内能够访问主站，且运行用户有设备节点权限。该示例描述启动方式，不代表已在实体主站或设备上验收。

## 本地离线验证

```sh
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

测试使用 `testdata/slaves.txt` 与 `testdata/sdo-upload.txt` 两段离线 CLI 输出，注入命令执行器并验证发现 ID、采集值、调用参数、错误输出和对象配置边界。测试不会访问 EtherCAT 网卡或外部设备。

平台共享验收使用的无硬件模式通过 `-tags fleetlab` 替代底层 IgH CLI 传输响应，复用 Discover 和 Collect 的生产解析路径。配置与预期值见 `live/case.json`，复现方式和限制见 `live/NOTES.md`。该模式不替代真实主站验收。

## 官方资料和许可

- IgH EtherCAT Master 官方手册 1.5.4 的 [命令行工具与从站列表](https://docs.etherlab.org/ethercat/1.5/pdf/ethercat_doc.pdf)，介绍 `ethercat slaves`、`upload`、主站选择参数和 SDO 数据类型。
- EtherCAT Technology Group 的 [IgH EtherCAT Master 产品说明](https://www.ethercat.org/en/products/A45238D5D95C4A519D1FD189201ED906.htm)。
- 官方手册说明主站代码采用 GPL-2.0，用户态库采用 LGPL-2.1。本连接器通过外部命令调用 CLI，不链接该库，也未新增 Go 依赖。使用者仍应依其部署的 IgH 发行包及许可证文本履行分发义务。

## 依赖版本

- Go 1.22 及以上
- `github.com/thingspanel/device-connector-sdk-go v1.1.0`
- `github.com/eclipse/paho.mqtt.golang v1.5.0`
- 运行时外部组件由系统提供，需为与本机 IgH Master 匹配的 `ethercat` CLI。

程序路径由部署方通过环境变量 `TP_ETHERCAT_BIN` 指定，接入点不能指定可执行文件。

## 远程网关

默认构建支持接入点显式配置 gateway_url 和 gateway_token，通过远端 IgH 网关只读采集。网关真实实现、启动命令和协议见 bridge/README.md。独立无硬件联调使用 live/sim.py 与 live/case.json，默认构建集成测试见 gateway_integration_test.go，发布复核见 live/发包复核.md。未配置 gateway_url 时继续使用本机 CLI。
