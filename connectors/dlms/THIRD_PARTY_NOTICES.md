# DLMS 外部依赖与授权记录

本目录新增的 `bridge/gurux_bridge.py` 与 `examples/replay_meter.py` 按 GPL-2.0-only 提供，许可全文见 `bridge/LICENSE.GPL-2.0`。Go 平台运行代码沿用仓库现有许可约定；本次没有为整个仓库重新指定许可证。外置进程用于隔离运行依赖，不代表免除 GPL 义务或已经获得商业许可。

| 依赖 | 固定版本 | 许可或记录 | 用途 |
| --- | --- | --- | --- |
| gurux-dlms（Gurux Ltd） | 1.0.191 | PyPI 标识 GPLv2；本次按 GPL-2.0-only 使用 | 生成 AARQ/GET/RLRQ、解析 AARE/A-XDR/分块结果、Register 倍率换算 |
| Python | 容器 3.12；本地要求 3.10+ | PSF License，随解释器发行版保留 | 外置桥接进程与 TCP socket |
| device-connector-sdk-go | v1.1.0 | 实际下载模块未附 LICENSE 文件，具体再分发许可待 SDK 维护方确认 | ThingsPanel 服务、表单、设备发现和运行身份 |
| eclipse/paho.mqtt.golang | v1.5.0 | EPL-2.0 / EDL-1.0，随现有运行层 | MQTT 上报 |
| gorilla/websocket | v1.5.3 | BSD-2-Clause | 间接 Go 依赖 |
| golang.org/x/net | v0.27.0 | BSD-3-Clause | 间接 Go 依赖 |
| golang.org/x/sync | v0.7.0 | BSD-3-Clause | 间接 Go 依赖 |

固定版本不是对“最新版”的声明。Python 桥接有意核对运行版本，升级 Gurux 前应更新 requirements 的哈希并重新跑协议测试。1.0.191 的 wheel 为纯 Python，PyPI 元数据没有额外运行依赖，本实现不依赖 gurux-net、gurux-serial 或上游示例程序。

Gurux 的[官方授权说明](https://www.gurux.fi/OpenSource)要求遵守 GPLv2 的相应源代码和再分发义务，并提供商业双重授权渠道。需要闭源集成或交付时，由发布方先向 Gurux 取得覆盖所用版本与交付方式的书面商业许可；本次没有替用户购买、接受或申请任何授权。新桥接脚本本身按本文件说明的 GPL 发布，第三方商业许可不能自动更改本脚本许可。Gurux 软件许可与电表访问授权是两件事：电表所有者还需提供读权限、正确的 Client/Server SAP、表号 OBIS 与必要的 Low 密码。

如按 GPL 路径分发，请随交付物保留版权、许可、实际对应源代码及构建安装材料。Dockerfile 会额外保留固定版本 Gurux sdist 到 `/opt/dlms/upstream-source/`，以及本桥接源代码和 GPL 正文；这不是对整个产品所有依赖合规状态的替代确认。

官方资料与版本证据（2026-12-26 核对）：

- [Gurux 1.0.191 发布页、GPLv2 元数据、示例 API](https://pypi.org/project/gurux-dlms/1.0.191/)
- [1.0.191 JSON 元数据及文件 SHA-256](https://pypi.org/pypi/gurux-dlms/1.0.191/json)
- [Gurux Python 官方源码](https://github.com/Gurux/Gurux.DLMS.Python)
- [Gurux Python 客户端说明](https://github.com/Gurux/Gurux.DLMS.Python/blob/master/Gurux.DLMS.python/README.md)
- [Gurux 组件说明：可自选 TCP/串口传输库](https://www.gurux.fi/Gurux.DLMS)
- [Gurux 读取会话流程](https://www.gurux.fi/DLMSIntro)（官方已标记旧文档；这里只用于解释 AARQ/AARE、GET、关闭会话，代码以固定安装包为准）
- [Gurux 常见问题：地址、LN/SN、表计差异](https://www.gurux.fi/DLMSCOSEMFAQ)
- [Gurux GPL 与商业授权说明](https://www.gurux.fi/OpenSource)

测试样本 `testdata/obis_session.json` 是本地构造数据，AARE 使用固定版 Gurux 的 `_GXAPDU.generateAARE` 生成，GET 结果以公开协议的 A-XDR 类型编码构造，没有电表私有数据，也不是对任一厂商兼容性的证明。
