# 依赖、许可与参考资料

## 构建依赖

未新增 Go 第三方库，独立 `go.mod` / `go.sum` 保留原有锁定版本。

| 依赖 | 版本 | 许可 / 状态 |
| --- | --- | --- |
| `github.com/thingspanel/device-connector-sdk-go` | v1.1.0 | 已检查本地模块发布包：没有 LICENSE 文件；未据仓库归属推断许可，分发许可待主项目确认 |
| `github.com/eclipse/paho.mqtt.golang` | v1.5.0 | 模块 LICENSE 声明 EPL-2.0 / EDL-1.0 双许可，附 NOTICE.md |
| `github.com/gorilla/websocket` | v1.5.3（间接） | BSD-2-Clause |
| `golang.org/x/net` | v0.27.0（间接） | BSD-3-Clause |
| `golang.org/x/sync` | v0.7.0（间接） | BSD-3-Clause |
| FANUC FOCAS SDK 头文件与运行库 | 外部授权版本，由客户安装时登记；本次未提供 | FANUC 专有授权，未随本项目分发，不提供下载、不授权再分发 |
| C 编译器 / CMake | C99 / CMake ≥3.16；本次 clang 21.0.0、CMake 4.4.3 | 构建工具，不随插件打包；C 桥无额外开源运行库 |
| Go | go.mod 语言版本 1.22；本次 Go 1.26.2 | Go 工具链 BSD-3-Clause；Paho v1.5.0 要求 Go ≥1.20 |

C 桥与调用替身是本次编写的代码，未复制或引入第三方 FOCAS 包。`testdata/native/fwlib_test.h` 仅为离线测试模型，不是厂家头文件，不提供实际 ABI 保证。桥的兼容性由安装时的真实厂家头文件和库共同决定。

## 官方依据

- [FANUC America：FOCAS2 Library](https://www.fanucamerica.com/products/software/cnc/focas2-library)：官方将其描述为 Windows 应用开发库，通过 Ethernet 或 HSSB 访问 CNC。该页面不保证 Linux/ARM64 可用。
- [FANUC Europe：CNC Options & Customisation](https://www.fanuc.eu/eu-en/cnc-options-customisation)：FOCAS Library 的 Ethernet 接入能力。
- FANUC 随授权 SDK 提供的原厂函数手册、头文件和平台发行说明为现场 ABI、兼容性与状态码解释的最终依据，本次未获得这些授权文件。

## 函数参考（第三方公开转载，不冒充官方站点）

本实现仅使用下列具体厂家 API。参考页面用于核对公开函数语义；生产构建仍直接使用客户 SDK 定义，不从这些网页生成或再分发厂家头文件。

- [cnc_allclibhndl3](https://www.inventcom.net/fanuc-focas-library/handle/cnc_allclibhndl3)：连接与秒级超时（0 为无限等待，本驱动禁止 0）。
- [cnc_freelibhndl](https://www.inventcom.net/fanuc-focas-library/handle/cnc_freelibhndl)：释放句柄。
- [cnc_setpath](https://www.inventcom.net/fanuc-focas-library/misc/cnc_setpath)：为句柄选择 CNC 路径。
- [cnc_sysinfo](https://www.inventcom.net/fanuc-focas-library/misc/cnc_sysinfo)：CNC 类型、系列、版本和轴数等系统信息。
- [cnc_statinfo](https://www.inventcom.net/fanuc-focas-library/misc/cnc_statinfo)：注意 15/15i 与其他系列的结构和状态语义差异，本次排除 15/15i。
- [cnc_acts](https://www.inventcom.net/fanuc-focas-library/position/cnc_acts)：实际主轴速度。
- [cnc_actf](https://www.inventcom.net/fanuc-focas-library/position/cnc_actf)：实际进给率，单位与小数设置须按具体机床参数解释。
- [Library handle 说明](https://www.inventcom.net/fanuc-focas-library/general/handle)：句柄与线程关系，桥在同一主线程完成全部调用。

## 范围与待验项

- 厂家库/桥/宿主 OS 和位数匹配是运行前提；Linux ARM64 Go 交叉编译仅证明 Go 部分可编译。
- 不承诺任意机床系列支持上述全部函数；任何必需函数返回非零，本轮失败，不将数据缺失转成零。
- 每次采集重建句柄，未作连接复用或高频优化；当前预置 runtime 周期为 10 秒。
- 未连接外部设备、未部署、未发布镜像、未取得厂家授权材料，也未验证真实 FOCAS 网络报文。
- 现场 SDK 版本、Windows/CMake 构建、Linux 授权库的可用性、实机速度单位/倍率、路径支持与断线行为均待验。

## 远程只读网关补充

新增 `bridge/server.py` 使用 Python 3 标准库（Python Software Foundation License），无新增 Go 模块或 Python 第三方依赖。生产网关调用既有 C 桥与客户授权厂家库。外部模拟器只位于 live/sim.py，测试令牌只在测试运行时配置。远程部署方式见 bridge/README.md。
