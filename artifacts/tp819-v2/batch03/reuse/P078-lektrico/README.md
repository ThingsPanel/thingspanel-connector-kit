# P078 Lektrico Local — 免费基础只读复用
厂商局域网公开 RPC 对 1P7K/3P22K 均支持 charger_info.get；厂商 MIT 开源 SDK 固定提交 a687d9472a5a35a8da55a14161c513ccc33008f2，证明 GET /rpc/charger_info.get 返回 JSON 根对象、无 RPC POST。仅参照网络接口事实、独立编写映射及合成模拟，不拷贝厂商 SDK 或 evcc 限制资助代码；为溯源保留厂家 SDK 原 LICENSE。免费基础功能复用 P001 HTTP Poll，禁止新插件仓库、付费、控制或配置变更。
只读采集仅允许授权专用网络内的固定设备 IP/端口及精确 GET /rpc/charger_info.get，禁止 query、POST /rpc、其他任何端点、重定向、控制或更换 OCPP。P001 CIDR 限制不是路径限制，须由运维按此规则配置只读隔离网关/网络和租户授权；原厂局域网络 SDK 无凭据，不得绕过任何额外认证。真实配置由设备管理员确认固件适用性与授权；两个模板用不同稳定静态设备标识（例中为文档占位）。每个服务绑定 voucher≤999字符。
点位为瞬时功率 W、充电会话 Wh、秒数、原始充电状态、原始板温（原厂公共RPC文档未明确单位，保留未知单位；正式真机前核实）。不推算或配置其他点位、不转换状态。默认15s间隔依厂商与部署能力确认。
本地 Go test/race/vet通过；原厂版本模拟实际平台 CI https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52194181394 已通过合成验收（发现、绑定、当前值、历史值、在线、解绑）。真机、正式发布、收费均未执行。
