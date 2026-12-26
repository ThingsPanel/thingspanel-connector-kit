默认构建已支持显式远程只读网关。外部模拟器与发布复核分别见 [live/NOTES.md](live/NOTES.md) 和 [live/发包复核.md](live/发包复核.md)。

# FANUC FOCAS 独立接入插件

本插件通过本目录的 **C 只读桥直接调用 FANUC 厂家 FOCAS 库**，从机床 Ethernet/FOCAS 接口读取系统信息、运行状态、实际主轴速度和实际进给率。Go 进程启动本地桥进程，不使用 CGO；桥内没有 HTTP 服务或通用 JSON 数据入口。

已完成真实驱动代码与厂家调用替身的离线验证，尚未连接真实机床、未用授权厂家库编译验证。**Linux ARM64 的 Go 构建通过不等于厂家库支持 Linux ARM64**。FANUC 官方公开产品说明面向 Windows；部署必须先取得与操作系统、架构、机床系列相符的授权库。不能在 ARM64 进程内加载 x86/Windows 库。当前版本可显式配置远程只读网关，部署说明见 [bridge/README.md](bridge/README.md)。

## 接入范围与标识

每个接入点对应一台 CNC 的一个路径，不扫描网段、不枚举多路径。路径范围 1–10 只是配置范围，实际支持数量由机床与库决定。面向使用 `ODBST.aut/run/motion/mstb/emergency/alarm/edit` 布局的 0i、16i/18i/21i、30i 系列接口；15/15i、HSSB、机器人、PMC、轴坐标、程序读写、报警文本、控制下发均不在本次范围。

- `Discover`：`cnc_allclibhndl3 → cnc_setpath → cnc_sysinfo → cnc_freelibhndl`。
- `Collect`：同样打开与选择路径，然后 `cnc_sysinfo → cnc_statinfo → cnc_acts → cnc_actf → cnc_freelibhndl`。
- 所有调用都在桥的同一主线程执行。每次发现/采集独立打开、关闭厂家句柄，普通错误路径也会关闭；进程被超时强制结束时由操作系统回收连接。
- 设备 ID 为规范化 `host + port + path` 的稳定 SHA-256 前 128 位，发现和采集完全相同；不依赖 `remote_id` 入参。主机名转小写并去尾部点，IP 按标准形式规范化。不解析 DNS 后生成 ID，因此别名和 IP 地址会产生不同 ID；更换接入地址或路径会产生新 ID。同地址替换机床不会自动产生新 ID。
- `source_id` 由既有 runtime 加入表单并隔离平台设备编号，驱动不自行增加。平台绑定、令牌、MQTT 上报继续使用预置 SDK/runtime。

## 1. 安装厂家库与桥

从 FANUC 或机床供应方取得合法授权 SDK，以及与目标机床匹配的头文件和运行库。**本仓库不包含、下载或再分发任何 FANUC 头文件、DLL、SO、导入库，也不假定其授权允许再分发。** 厂家 SDK 版本必须在现场安装记录中登记；本次没有取得 SDK，因此没有声称验证过任何特定 SDK 版本。

桥只使用 SDK 原生结构定义，避免手写 ctypes 或 Go 结构造成 ABI 错位。测试目录的 `fwlib_test.h` 是自行编写的调用替身，不能用于连接机床，也不能替代厂家头文件。

在本目录执行，以下 Linux 路径仅为客户**已经持有匹配 Linux SDK**时的例子，不能据此假定厂家提供该架构：

```sh
cmake -S bridge -B build-native \
  -DFOCAS_INCLUDE_DIR=/opt/fanuc-sdk/include \
  -DFOCAS_HEADER=fwlib32.h \
  -DFOCAS_LIBRARY=/opt/fanuc-sdk/lib/libfwlib32.so
cmake --build build-native --config Release
```

Windows 示例，在安装 Visual Studio C 工具与 CMake 的终端中，按实际 SDK 名称与位数调整，64 位桥必须使用 64 位导入库和 DLL：

```powershell
cmake -S bridge -B build-native -A x64 `
  -DFOCAS_INCLUDE_DIR=C:/fanuc-sdk/include `
  -DFOCAS_HEADER=fwlib64.h `
  -DFOCAS_LIBRARY=C:/fanuc-sdk/lib/fwlib64.lib
cmake --build build-native --config Release
$env:FOCAS_BRIDGE_PATH = (Resolve-Path build-native/Release/focas-read.exe).Path
# 按 SDK 安装说明放置所有配套 DLL；随后在同一主机运行 Go 插件。
```

头文件名由 `FOCAS_HEADER` 决定，若所持 64 位 SDK 仍使用 `fwlib32.h`，应填写真实名称。Windows/授权库实际编译均待现场验证。

安装后可直接检查桥。下面示例地址来自 RFC 5737，不是真实设备；实际执行需要操作方先授权访问真实机床：

```sh
# 示例：按 SDK 说明配置运行库查找路径。
export LD_LIBRARY_PATH=/opt/fanuc-sdk/lib
./build-native/focas-read discover 192.0.2.10 8193 1 1
./build-native/focas-read collect 192.0.2.10 8193 1 1
```

桥的固定 CLI 为 `focas-read discover|collect HOST PORT TIMEOUT_SECONDS PATH`。成功 stdout 输出一个 `focas-read/1` JSON 快照；失败 stderr 输出具体函数和厂家返回码并返回非零状态，不输出部分采集结果。此 JSON 是本地桥的固定内部格式，数据来源是上述厂家 API 调用。

## 2. 构建和启动 ThingsPanel 插件

```sh
go mod download
CGO_ENABLED=0 go build -o focas-connector .
export FOCAS_BRIDGE_PATH="$PWD/build-native/focas-read"
export CONNECTOR_SERVICE_IDENTIFIER=focas
export CONNECTOR_INSTANCE_ID=focas-1
export CONNECTOR_LISTEN_ADDR=:9001
export THINGSPANEL_BACKEND_URL=http://127.0.0.1:9999
export TP_MQTT_BROKER=tcp://127.0.0.1:1883
export TP_PLUGIN_RUNTIME_TOKEN_FILE=/run/secrets/focas-runtime-token
./focas-connector
```

运行令牌文件由平台或运维提供。`FOCAS_BRIDGE_PATH` 是管理员配置的本地可执行文件绝对路径，接入点表单不能指定命令。省略时使用 `/opt/focas/focas-read`。

接入点配置见 [`config/access-point.json`](config/access-point.json)。字段：

| 字段 | 默认值 | 含义 |
| --- | --- | --- |
| `host` | 必填 | CNC IP 或 DNS 主机名，不接受 URL/命令 |
| `port` | 8193 | CNC 已启用的 FOCAS Ethernet TCP 端口 |
| `path` | 1 | 指定一个 CNC 路径；不自动发现其他路径 |
| `timeout_seconds` | 1 | 厂家单调用超时，1–10 秒 |
| `source_id` | runtime 提供表单字段 | 接入点唯一编号，绑定后保持固定 |

Go 为一次调用设置最长 14 秒总时限，遵守调用者更短的 context；默认厂家超时为 1 秒，总预算为 10 秒。厂家超时是每个调用的限制，总时限可能先结束。任何必需读取失败、输出缺字段、版本/路径不符、非 JSON、超量输出都会拒绝本轮采集。stdout 保留上限 64 KiB，stderr 为 4 KiB。

HTTP 健康检查 `GET /health` 只证明 Go 服务存活，不证明厂家库可加载或机床可连接。配置服务接入点并执行发现后，才能验证厂家链路。预置 runtime 每 10 秒采集一次并按绑定 `remote_id` 匹配数据；本次没有修改平台接口契约。

## 遥测字段

| 字段 | 来源 / 含义 |
| --- | --- |
| `cnc_type`, `mt_type`, `series`, `version`, `axes` | `cnc_sysinfo` 的定长字段，去首尾空格/NUL；`axes` 保留原字符串 |
| `path` | 配置选定的 CNC 路径 |
| `mode_code`, `run_code`, `motion_code`, `mstb_code`, `emergency_code`, `alarm_code`, `edit_code` | `cnc_statinfo` 原始码，按具体系列的 FANUC 手册解释 |
| `spindle_speed_raw` | `cnc_acts` 的 `ODBACT.data` 原始值 |
| `feedrate_raw` | `cnc_actf` 的 `ODBACT.data` 原始值 |

没有把状态码擅自转换成“生产中/停机”等业务状态。实际进给单位及小数设置受机床参数影响，因此输出 raw，不推断毫米/英寸或倍率。零值是有效读数，缺失值不能补零。

## 3. 容器安装材料

`Dockerfile` 构建无 CGO 的 Go 主程序；运行镜像使用含 glibc 的 distroless base，便于加载另行安装的 C 桥。厂家库不进入公共镜像。只有已持有兼容目标 Linux 架构与 glibc 的授权库时，才能以卷挂载方式运行：

```sh
docker build -t focas-connector:local .
# /srv/focas-licensed 由客户准备，包含 focas-read 和 lib/ 下的全套匹配运行库。
docker run --rm -p 9001:9001 --env-file connector.env \
  -v /srv/focas-licensed:/opt/focas:ro \
  -v /srv/focas-secrets:/run/secrets:ro focas-connector:local
```

运行 UID 为 10001，挂载的桥需允许该用户执行，库需可读。`connector.env` 填写上节 SDK 环境变量。镜像的本地桥默认 `/opt/focas/focas-read`，库目录 `/opt/focas/lib`。现有 `device-connector.yaml`、`plugin-catalog-entry.example.json` 保留作资源中心安装草案；示例镜像地址及全零摘要必须在实际打包时替换。本次未构建/发布容器、未部署或操作外部设备。

## 4. 完全离线重现

已有 Go 依赖缓存时，以下测试不需要网络、不需要厂家库，也不接触机床。需要 C99 编译器 `cc`（本次 Apple clang 21.0.0）；缺编译器时原生桥测试会明确 skip，不能据此宣称桥测试通过。

```sh
GOPROXY=off GOSUMDB=off GOMAXPROCS=2 go test -count=1 -p 2 ./...
GOMAXPROCS=2 go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
```

单独生成和运行离线桥样本（输出应与 `testdata/collect.json` 一致）：

```sh
mkdir -p build-offline
cc -std=c99 -Wall -Wextra -Werror \
  '-DFOCAS_HEADER="fwlib_test.h"' -Itestdata/native \
  bridge/focas_read.c testdata/native/mock_focas.c -o build-offline/focas-read
./build-offline/focas-read collect cnc.example 8193 1 1
# 负例：应 stderr 显示 cnc_statinfo returned -16，退出非零。
FOCAS_TEST_SCENARIO=cnc_statinfo ./build-offline/focas-read collect cnc.example 8193 1 1
```

测试实际编译生产 `bridge/focas_read.c`，只把厂家函数替换成确定性调用替身，再经真实子进程进入 `Discover` 与 `Collect`。覆盖调用顺序、路径/主机/超时参数传递、句柄释放、每个厂家调用错误、取消、JSON 转义、稳定 ID、配置错误、缺失字段、协议/路径错配、超量输出和真实零值；另保留预置绑定生命周期测试。

**离线替身验证调用行为与驱动转换，不证明 FANUC ABI、厂家 SDK 兼容性或真实网络通讯成功。** 现场还需记录 SDK 版本、平台/位数、机床系列/选项/参数、路径数，对照操作面板校核速度和进给值，并验证断线重连。依赖版本、许可和官方链接见 [`DEPENDENCIES.md`](DEPENDENCIES.md)。
