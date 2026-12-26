# daliserver v2 离线帧样本

传输为 TCP，每次请求/响应各 4 字节。字段为 `version, type/status, address/response, command/padding`。以下内容依据 daliserver 上游 README 的 v2 协议定义，并由 `driver_test.go` 的本地 TCP 测试复现。

## 对短地址 3 查询状态

- DALI 齿轮地址字节：`(3 << 1) | 1 = 0x07`
- 请求帧：`02 00 07 90`（协议 v2、发送 DALI 命令、短地址 3、Query Status）
- 有响应帧：`02 01 C1 00`（传输成功且收到响应，状态值 `0xC1`）
- `0xC1` 解码：gear failure、lamp failure、power failure 为真，其余此处监测的状态位为假。

## 查询实际亮度

- 请求帧：`02 00 07 A0`（Query Actual Level）
- 响应帧：`02 01 7F 00`（原始值 127）
- 驱动映射为 `actual_level_raw=127`、`actual_level_percent=127*100/254`。

## 无应答与错误

- `02 00 07 90` 请求对应 `02 00 00 00` 响应表示成功传输但没有 DALI backward response，驱动据此将该地址视为未发现。
- `02 FF 00 00` 表示 daliserver 报告传输错误，驱动返回错误，不会伪造空遥测。
- 协议版本错误或非零 padding 会被拒绝。
