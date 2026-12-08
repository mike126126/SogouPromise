# Stage C1 · E1 双向文件管理（第一批：安全状态同步）

## 当前版本与范围

Agent 0.11.0-dev-library-observer，服务端兼容既有 Stage A/B API。本批只启用只读 OEM 录音索引、设备状态和录音状态上报，以及云端删除防重传；不启用原厂 SQLite/录音文件的写入指令。代码开发分支 develop/backend，main 和 develop/pwa 保持不变。尚未进行真机部署。

## 协议与调度

- 复用已经验收的 HTTPS 设备绑定、单线程 liveWorker、录音状态 heartbeat、6 秒空闲稳定检查、procfs 写入检查以及分片上传机制。不新增后台并发音频任务。
- POST /v3/device/library/status 约每分钟一次：当前绑定 device_id、protocol=1、capabilities=[]、录音卷 storage_used_percent（不可读取时 -1）。服务端现有 80%/90% 警告/严重状态可供 PWA 查询。
- GET /v3/device/library/record 按当前绑定队列的 record_id 轮转，约每 5 秒至多查询一条。校验设备 ID、录音 ID、类型、创建时间和版本。不会上传历史录音标题、路径或内容，不扫描/上报未获历史同步授权的录音。旧局域网测试服务没有新接口时，404 后退避 5 分钟，不影响上传。
- POST /v3/device/library/report 只在观察结果变化时上报，使用 expected_revision；409 冲突等待下一轮读取，不覆盖未完成的指令。present 仅表示索引、格式和原文件路径/大小/mtime 匹配且稳定，不代表重新计算 SHA256 或新的云端完整性证明。absent 要求原索引行消失、全部原始路径均不存在、父目录仍可访问，并通过相隔至少 6 秒的两次观察；部分缺失、索引未映射、路径异常、文件变化则为 unknown 或暂缓上报。读索引、卷、录音状态不可靠时不报告缺失。
- 网络请求使用原鉴权与 guard，单次元数据请求最多 4 秒，失败不阻断原上传流程。尚无任何可执行的写入指令能力，服务器不能通过新 Agent 声称支持本地改名、删除或恢复。录音过程中暂停状态同步与上传。

## 云端删除墓碑

服务端 /v3/sync/record 重新登记已删除录音返回 410，现有上传接口仍返回 410。Agent 收到匹配身份的云端墓碑或当前录音上传/登记的 410 时，在当前绑定代际的原子持久队列中设置 cloud_deleted。该录音不再参与上传计划、待上传/已同步计数；原文件、原厂数据库和既有回执不改动，其他录音继续上传。持久化失败停止该轮同步并重新读取队列。服务器是最终权威，重新绑定后仍会拒绝该设备的旧录音重新登记。云端删除并不等于设备删除；设备仍能正常录音/回放。

## 后续写入执行器的安全门槛

已确认原厂 readRows 读取 record_table 的 id、recordType、createTime、filekey、playbackPath、waveFormPath。既有静态分析提到 titleName/updateTitleName，但不等于已验证的设备写入入口或完整 schema。不能从字段名推断 OEM 改名、删除、恢复事务，不直接执行 UPDATE/DELETE/INSERT 或 unlink 原始录音。下一批需核对精确固件的原厂接口与完整 schema（表约束、触发器、关联表、缓存刷新），建立可回滚的操作协议，真实设备验收前不声明写入能力。

集中验收时可在设备上执行以下只读元数据检查（不会输出录音正文、路径、标题或凭据），先确认设备原厂 sqlite3 支持 -readonly：

```sh
/usr/bin/sqlite3 -readonly -batch /userdata/databases/E1-DATA.db 'PRAGMA query_only=ON; PRAGMA table_info(record_table); PRAGMA foreign_key_list(record_table); PRAGMA index_list(record_table); SELECT type,name,tbl_name FROM sqlite_master WHERE type IN ("table","trigger","index") ORDER BY type,name;'
```

进一步检查精确固件的原厂操作实现及 schema 必须针对实际设备备份或只读副本，禁止向生产录音库试写。后续执行器要验证原始文件 identity/SHA、云端远端 verified（不能将本地服务器回执当作远端证据）、录音状态与绑定代际，持久化命令、处理幂等重试和断电恢复，完成后才能启用对应 capabilities。恢复必须有原厂索引的安全重建方式，不能只把音频拷到目录便称恢复成功。

## 回归验收

合成 MP3/WAV 路径测试存在/部分缺失/双路径缺失与连续观察；TLS 模拟服务测试设备认证、正确作用域、状态上报、旧 LAN 兼容、错误设备 ID 拒绝和持久墓碑；服务端测试已删除记录重复登记 410。既有录音、暂停、时钟回拨、MP3/WAV 顺序、绑定和设备启动回退测试继续执行。实际 E1 数据及 OEM 文件不入库。

## 第二批：命令预检、持久日志和恢复暂存（仍禁用 OEM 写入）

- 服务端新增 GET /v3/device/library/command?device_id=...&request_id=...，仅设备自身有效 Bearer token 可以查询。返回 operation 与 record 快照。pending 时再次校验设备已声明对应能力、录音版本为 expected_revision+1、非改名任务的完整云端资产。已完成操作可查询用于丢失 ACK 的恢复。本接口不是分布式锁；解除绑定与并发原厂操作仍须在原厂适配层安全处理。
- Agent 新增 nativeCommand 校验、nativeJournal（绑定代际和 request_id 隔离，原子写入）、executeNativeCommand 调度基础。prepared → applying → applied → acknowledged；执行之前落库并重新预检；写入结果不确定时保留日志，不确认成功。重启时通过适配器独立检查完整原厂前/后置条件，只有确认完全未执行才可重试，确认已完整生效才可发送 ACK。已确认的本地结果在重试 ACK 前再次检查。服务器取消、状态或资产快照变更、身份错误均停止，不静默覆盖。此阶段未连接到 liveWorker，也没有实际 nativeAdapter，生产端仍声明 capabilities=[]，delete_local 保持锁定。
- 恢复下载基础：固定后端 API，256 KiB Range、完整长度和 Content-Range、X-Content-SHA256 检查；私有目录 0600 文件，拒绝符号链接和多硬链接；按绑定代际、请求 ID、格式及内容摘要隔离暂存。每段写入后 fsync，重新打开按已落盘大小续传，最终重算完整 SHA256；损坏只清空私有暂存副本。要求预留 64 MiB 剩余空间。服务器仍有原鉴权和录音 guard，暂存未接入真实设备；不导入原厂录音目录、不创建数据库行、不自动宣布恢复成功。正式适配器必须验证源身份、暂存文件和索引事务，补齐整体配对空间预检、过期暂存清理及回滚。
- 测试采用模拟 nativeAdapter 和 HTTPS 模拟 Range 响应，不代表真实 E1 已支持本地改名、删除、恢复。现有命令 ACK API 与旧 Agent 上传协议未更改。

### 原厂证据收集（仅离线备份）

从维护者此前保存的、完整一致的离线备份中选取原厂 SogouE1 可执行文件与 E1-DATA.db（不是正在运行的数据库）。执行：

```sh
python3 -B device/ui/audit_oem.py --oem /path/to/backup/SogouE1.original --db /path/to/backup/E1-DATA.db > e1-oem-audit.json
```

两参数也可分开执行。程序核验精确 OEM SHA256；仅解析与录音管理相关的原厂 QML 资源中的调用名称、行号、哈希及候选符号子串，不输出完整原厂 QML/固件。数据库只读取 sqlite_master 和结构 PRAGMA，不查询录音表行；要求一致的离线副本，发现 WAL、SHM 或 journal 文件即拒绝，绝不能为了绕过检查删除 WAL。JSON 报告留在维护者本地，审查后再提供必要结构/调用线索，禁止将固件、实际数据库、凭据或录音加入 GitHub。静态线索仍须与实机调用验证区分。

原厂完整 schema、真实调用签名、索引一致性和原厂恢复机制在当前仓库均无足够证据。下一次实际写入开发必须先取得上述离线证据；在其之前可以继续 C2 暂存磁盘安全保护、C3 安装维护工具、C4 部署工具及 C5 模拟或真实服务联调。不可将模拟执行器视为已完成双向文件管理。
