# 标准、实现选择与依赖

## 标准与公开参考

1. [国家标准全文公开系统：GB/T 32960.3-2016](https://openstd.samr.gov.cn/bzgk/std/newGbInfo?hcno=674DE45C0AD3DE2CD75B9C4CD8ED57C1)：官方页面标记为废止。代码面向既有 2016 车载终端，不声称满足现行标准。
2. [国家标准全文公开系统：GB/T 32960.3-2025](https://openstd.samr.gov.cn/bzgk/std/newGbInfo?hcno=868AD22C1502F9494A36019BB7B89737)：版本识别依据；[官方标准信息页](https://std.samr.gov.cn/gb/search/gbDetailed?id=33D40F1160B75D92E06397BE0A0A5B93)列明替代关系。
3. [SAE-HK 提供的 2016 标准 PDF](https://www.sae-hk.org/wp-content/uploads/2020/12/020-GBT-32960.3-2016-%E7%94%B5%E5%8A%A8%E6%B1%BD%E8%BD%A6%E8%BF%9C%E7%A8%8B%E6%9C%8D%E5%8A%A1%E4%B8%8E%E7%AE%A1%E7%90%86%E7%B3%BB%E7%BB%9F%E6%8A%80%E6%9C%AF%E8%A7%84%E8%8C%83-%E7%AC%AC3%E9%83%A8%E5%88%86%EF%BC%9A%E9%80%9A%E8%AE%AF%E5%8D%8F%E8%AE%AE%E5%8F%8A%E6%95%B0%E6%8D%AE%E6%A0%BC%E5%BC%8F.pdf)：实际查阅第 6/7 章、附录 A/B；包括表 B.1/B.2/B.4/B.5、表 10/12/13/14/16/17，指导帧校验、块边界和物理量转换。未复制或分发标准 PDF。
4. [EMQX 官方协议格式说明](https://docs.emqx.com/zh/emqx/latest/develop/gateway/gbt32960_data_exchange.html)：交叉核对 2016/2025 帧头和数据结构。[固定版本 v5.8.8 的帧解析实现](https://github.com/emqx/emqx/blob/v5.8.8/apps/emqx_gateway_gbt32960/src/emqx_gbt32960_frame.erl)、[连接处理实现](https://github.com/emqx/emqx/blob/v5.8.8/apps/emqx_gateway_gbt32960/src/emqx_gbt32960_channel.erl)用于交叉核对命令、长度及应答；未复制其代码，不作为运行依赖。

评估开源网关/SDK 后采用本目录自包含 Go TCP 桥接程序：所需接入是已有 2016 终端的单向状态采集，且必须明确拒绝不支持的加密和新版。无需部署完整消息平台，也无需给 SDK 增加通用 JSON 服务接口。实现读取真实 GB32960 二进制，离线样本仅用于复现。不会通过 JSON 自报字段冒充已完成协议接入。

## 锁定依赖

沿用初始化独立 go.mod/go.sum，未引入新协议库或复制第三方实现。

| 模块 | 版本 | 许可核查 |
|---|---|---|
| `github.com/thingspanel/device-connector-sdk-go` | v1.1.0 | 本机该版本模块包未提供 LICENSE 文件；不能据名称推断许可证，发布前由主流程核实授权。技术链路沿用已通过前置验收的版本。 |
| `github.com/eclipse/paho.mqtt.golang` | v1.5.0 | 分发 LICENSE 声明 EPL-2.0 与 EDL-1.0；原文均保存在 third_party_licenses。 |
| `github.com/gorilla/websocket` | v1.5.3（间接） | BSD-2-Clause，保存原文。 |
| `golang.org/x/net` | v0.27.0（间接） | BSD-3-Clause，保存原文。 |
| `golang.org/x/sync` | v0.7.0（间接） | BSD-3-Clause，保存原文。 |
| Go 标准库 | 构建环境 Go 1.26.2，模块 go 1.22 | Go BSD 类许可；协议桥接程序只依赖标准库。 |

[third_party_licenses/](third_party_licenses/) 保留已核查的依赖许可证原文。EMQX 是阅读参考而非依赖，其仓库按目录区分许可；没有把仓库默认许可泛化为全部子目录许可。
