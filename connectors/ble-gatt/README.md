# BLE GATT Connector

默认构建支持可独立部署的远端只读 BlueZ 网关，配置、协议和启动命令见 [BRIDGE.md](BRIDGE.md)。当前 live/case.json 使用独立外部模拟器，不再依赖 fleetlab 编译标签。

独立 ThingsPanel 设备连接器，通过 Linux BlueZ 的系统 D-Bus 扫描 BLE 设备、连接设备并调用 GATT `ReadValue` 读取特征。只实现被动读取，不写入特征、不订阅通知、不配对，也不修改 BlueZ 系统配置。

## 运行条件

- Linux 主机运行 BlueZ `bluetoothd`，且有可用适配器，例如 `hci0`。
- 连接器进程需要访问主机系统总线（通常是 `/run/dbus/system_bus_socket`）以及 BlueZ 管理的蓝牙适配器。容器部署需将 D-Bus socket 映射进去，并按主机的 BlueZ/容器策略提供适配器访问权限。镜像自身不启动 BlueZ。
- 设备须广播且其 GATT 特征允许读取。受加密/授权保护的特征可能要求先在主机完成配对，当前连接器不会主动配对。

本地构建和运行

```sh
cd connectors/ble-gatt
go mod download
GOMAXPROCS=2 go test -p 2 ./...
go vet ./...
go build -o ble-gatt .
CONNECTOR_SERVICE_IDENTIFIER=ble-gatt CONNECTOR_INSTANCE_ID=local ./ble-gatt
```

需要 SDK 所需的其余运行时环境变量和平台连接参数时，请依照 ThingsPanel Device Connector SDK 的部署配置填写。仅启动本进程不会自动连接 ThingsPanel。

## 接入点配置

`sample-config.json` 是可复制的配置样本。`source_id` 是运行时加入的来源标识，请在不同 BLE 主机/适配器之间设置不同值并在设备绑定后保持固定。适配器 `adapter` 默认 `hci0`。`scan_seconds` 控制发现时扫描时长，范围 1 至 60 秒。`address` 可选，填写 BLE 地址可限制发现与采集目标，留空则处理扫描到的设备。

`characteristics` 每项指定完整 UUID、唯一遥测字段名、数据格式和可选换算参数。整数/浮点格式使用所配置的字节序，`byte_offset` 跳过特征值开头的字节，数值结果按 `raw * scale + value_offset` 换算。可用类型为 `uint8/int8/uint16/int16/uint32/int32/uint64/int64/float32/float64/bool/string/hex`。

## 工作方式和限制

- `Discover` 调用 BlueZ `Adapter1.StartDiscovery`，等待配置时长，停止扫描后读取 BlueZ 对象树。设备 ID 使用 BlueZ 的 BLE 地址（大写），结果按地址排序并去重。
- `Collect` 先做 1 秒短扫描，对扫描到的地址逐一调用 `Device1.Connect`，按配置 UUID 定位 `GattCharacteristic1` 并调用 `ReadValue`。读取失败或配置非法时返回错误，避免把不完整/错误数据伪装成成功采集。
- 空地址配置下每次采集都会做 1 秒扫描。多设备高频采集或隐私地址轮换场景需要现场验证。当前实现按 BlueZ 当前暴露的地址映射设备，不支持厂商私有广播解析、主动写入、通知订阅、自动重连缓存和跨设备服务复用。
- 真实蓝牙硬件和 BlueZ D-Bus 不在离线测试范围内。运行时需用目标适配器与设备验证权限、特征 UUID、数据格式及访问控制。

## 离线样本与测试

`sample-config.json` 给出标准环境温湿度特征配置示例。驱动测试使用本地 fake BlueZ 边界，验证稳定设备 ID、地址过滤、采集映射、常见字节解码、短数据拒绝和非法格式拒绝，不会访问外部设备。

## 依赖和资料

- `github.com/godbus/dbus/v5 v5.2.2`，BSD-2-Clause。使用 Go 原生 D-Bus 客户端，无 CGO 依赖。
- ThingsPanel `github.com/thingspanel/device-connector-sdk-go v1.1.0`，由仓库既有连接器运行时使用。
- BlueZ 官方 `Adapter1` D-Bus API 文档 <https://bluez.readthedocs.io/en/latest/adapter-api/>，定义发现会话及 `StartDiscovery`/`StopDiscovery`。
- BlueZ 官方 `GattCharacteristic1` D-Bus API 文档 <https://bluez.readthedocs.io/en/latest/gatt-api/>，定义远端特征及 `ReadValue`。
- godbus 项目与许可 <https://github.com/godbus/dbus>。
