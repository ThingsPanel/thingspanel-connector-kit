# P081 Pulsatrix Local 免费基础只读复用
厂商公开的 REST JSON API 由设备管理员/厂商支持启用。保留已有 CSMS 与现场控制配置，不由插件改变。复用 P001，不新增插件仓库、市场收费项或镜像。读取 /api/v1/charging、/api/v1/transaction；必须在部署网络或只读网关限定 GET 和精确路径、无 query、授权设备单 IP 及端口，禁止 /limits、PUT/POST、任意写路径与重定向。P001 进程允许 CIDR 不等于路径控制；运维必须配置仅可读路径的网络/代理策略。使用 TLS 或隔离本地网络。示例显示无认证占位以避免保存密钥，正式配置由租户替换 auth_type/basic 或 bearer 与真实秘密字段。使用实际管理授权，不能把用户密码公开。
两个 REST 响应的数据按两个独立接入/只读设备记录，手动指定稳定不同 static_device_id；不宣称跨端点融合。核心字段选择：瞬时功率、电表读数、频率、L1电压/电流，以及独立交易状态、车状态、控制器状态。单位依厂家文档；非关键拓展点位/控制未做。轮询频率和字段真实性需设备管理员确认，当前示例为15秒。每个 voucher ≤999字符（前述固件/平台已知上限），真实 URL 和凭据填入后重新检查。
官方模拟验收运行 https://github.com/ThingsPanel/thingspanel-connector-http-poll/actions/runs/52193873181，当前待结果。本地 Go test/race/vet 通过；fixtures 为原创合成，不是真机。真机、正式发布及高级收费均未完成。权利来源及限制见 ../../rights-preflight/P081-pulsatrix-rights.md。
