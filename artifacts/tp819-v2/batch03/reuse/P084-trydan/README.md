# P084 V2C Trydan Local 免费基础只读复用
厂商开放本地 HTTP 接口（/RealTimeData，自固件2.1.16），现有 P001 JSON GET 足够，不新增独立插件仓库、市场收费或镜像。不使用其他 URL，尤其 /write/... 即使 HTTP GET 也会更改设备；部署网络/只读网关必须强制仅精确 /RealTimeData GET、无 query、授权设备单 IP 和端口，不允许通用共享网络任意端点。P001 CIDR 不能代替路径控制。无认证本地接口仅限经设备所有者授权的隔离网络。无需更换现有 OCPP 后台，不改变控制/限流/锁定等设置。
核心点位：厂商原始数字充电状态、功率W、充电会话kWh、充电秒数、原始错误码；设备 ID 来自响应。原始状态码不虚构转换，不报告未知字段。示例默认15秒；实际上线需要核验机型版本与采样频率。模板接入点用文档保留的192.0.2.10，不是实际设备。真实配置须检查≤999字符。
官方合成平台验收 https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52193873181，平台合成验收通过（发现、绑定、当前值、历史值、在线、解绑）。本地 Go test/race/vet 通过，真机与正式发布未做；收费高级能力保留冻结。权利来源见 ../../rights-preflight/P084-trydan-rights.md。
