# Stage C4 · Linux 自托管部署（开发候选 v0.10.4-dev）

适用于 Linux amd64/arm64、systemd、Python 3，宝塔 Nginx 或自行管理的 Nginx HTTPS 站点。程序仍只有后端 API；最终 PWA 尚未集成，根路径返回 503 是预期行为。不要把本开发版当成正式公开发行。真实 E1/云服务/宝塔仍待集中联调。

## 1. 本地构建与部署

从可信的已检出源码构建；Go 版本以 server/go.mod 为准。使用普通用户（非 root）运行：

```sh
bash scripts/build-server.sh "$HOME/sogoupromise-c4"
sudo python3 deploy/manage.py install --binary "$HOME/sogoupromise-c4" --origin https://record.example.com --port 18080 --admin admin --yes
```

将域名换成自己的独立子域名，DNS 指向自有服务器。管理员密码通过不回显终端输入，不进入命令行、配置或 GitHub。程序先校验本机 ELF/架构、目标目录与端口；不会覆盖既有部署、用户、服务或其他站点。默认本机端口 18080，可以选其他空闲非特权端口。不安装数据库服务器或 Node.js。需要系统自带 useradd、runuser、systemctl。

目录：
- /opt/sogoupromise/releases/<binary SHA256>/sogoupromise：不可变版本；current 为原子符号链接。
- /var/lib/sogoupromise：专用服务账户 0700，SQLite/WAL、objects、未完成上传。
- /etc/sogoupromise/runtime.env：root 0600，域名与本机监听地址。
- /etc/sogoupromise/providers.env：root 0600，云存储与 AI 凭据、暂存配置。
- /etc/systemd/system/sogoupromise.service：独立非 root 服务；只允许应用数据目录持久写入，系统与 home 受保护。
- /var/backups/sogoupromise：root 0700 的离线备份（含敏感信息）。

首次 install 可能在配置、密码初始化或启动失败后留下专用目录与账号；再次 install 会拒绝覆盖。先查 systemctl status/journal 与文件所有权，保留数据；不提供自动清空失败安装的命令。服务仅在 127.0.0.1 监听，不改防火墙或安装宝塔。

## 2. 宝塔 / Nginx HTTPS

在宝塔创建专用站点、绑定域名、申请并启用 SSL/TLS 证书，开启 HTTP 到 HTTPS 跳转。然后：

```sh
sudo python3 deploy/manage.py nginx
```

将输出的 location / 段整合进该域名的 HTTPS server 配置；若已有 location /，替换或合并而不是再添加一个。宝塔若自动生成反向代理配置，调整生成的 location 即可。不要将该段用于 HTTP server：HTTPS 终止后才能固定传递 X-Forwarded-Proto https。保留 Host、Range 与鉴权头；关闭缓存、响应和请求缓冲，允许 25 MiB JSON 请求，流式播放不经代理缓存。证书、80/443、防火墙、域名绑定仍由站点管理员处理。先 nginx -t，再用宝塔重载 Nginx。不要把后端端口开放到互联网。

```sh
curl --fail https://record.example.com/healthz
sudo python3 deploy/manage.py status
```

预期 healthz 为 {"status":"ok"}，只代表本地服务及 SQLite 可用，不代表供应商联调或 PWA 已通过。根路径现在仍为 503；不得把旧 LAN 预览页面暴露到公网。

## 3. 云服务配置

用 root 编辑 /etc/sogoupromise/providers.env，例如 sudoedit。按 Stage B 文档配置多吉云私有桶与独立前缀、硅基流动显式选择模型和 API Key；不要提交真实配置，不使用 shell source。环境文件遵循 systemd EnvironmentFile 语法，普通值可直接写，含特殊字符按其规则引用；不使用命令替换。没有凭据时仅为本地开发模式，未启用 AI；已经配置远端的实例不得直接移除配置或更换桶/前缀。服务重启生效，拒绝无效配置。默认暂存上限 16 GiB，磁盘最低预留 512 MiB，具体限制见 storage-safety-c2.md。

```sh
sudo systemctl restart sogoupromise
sudo systemctl status sogoupromise
sudo journalctl -u sogoupromise -n 50 --no-pager
```

日志不要直接公开。真实云服务的权限、私有性、上传/转写需 C5 联调。

## 4. 升级、版本回退、改域名及密码

在可信新源码检出目录先普通用户构建新文件，使用同一部署管理器（当前管理器只接受本版 unit 内容，unit 变更须人工确认）。以下操作会停止服务一段时间，E1 保留本机未确认录音并重试。

```sh
sudo python3 deploy/manage.py upgrade --binary /absolute/path/to/new-sogoupromise --yes
sudo python3 deploy/manage.py rollback --release OLD_BINARY_SHA256 --yes
sudo python3 deploy/manage.py configure-domain --origin https://new.example.com --yes
sudo python3 deploy/manage.py reset-password --admin admin --yes
```

升级前验证二进制声明的 schema 版本相同，停止服务、独占 store lock、生成一致备份并核对实际 schema，再原子切换 current。健康检查失败尝试恢复旧程序并启动原服务；只回退兼容 schema 的二进制，不覆盖新数据，不反向执行已经发生的云端操作。数据库迁移不自动执行，需单独计划。突然断电、kill -9、systemd 或文件系统故障无法承诺自动恢复；先 status、查看日志与版本/备份，再选择明确回退，不盲目重复运行。当前保留所有版本与备份，不自动清理。

域名修改只在服务器管理器修改 runtime.env（失败尝试恢复原设置）；同时必须在宝塔修改站点域名、DNS、证书和代理端口。设备上的服务器地址可能需要重新配置、重新绑定，既有会话需重新登录。PWA 设置页仍只读展示当前服务地址，无编辑入口。密码重置仅影响原管理员，通过终端 stdin，原 Go 逻辑负责会话处理。

## 5. 私有一致备份

```sh
sudo python3 deploy/manage.py backup --yes
sudo python3 deploy/manage.py verify-backup --backup-id YYYYMMDDTHHMMSSZ-HEX
```

备份必须停止服务并取得与 Go 同一独占 flock；不直接复制在线 WAL 数据库。复制 app.sqlite、已有 WAL/SHM、全部本地音频及配置至私有暂存目录，只在副本执行 SQLite integrity_check / foreign_key_check 和 WAL checkpoint。完成后生成每个文件大小与 SHA256 清单，核验并原子发布备份目录。副本包括未上传音频、逐字稿、登录/绑定及云服务配置，含敏感信息。不要上传到 GitHub、网站目录或公共桶；离站备份自行加密。备份占用磁盘且保留至少 512 MiB 空间；不足时拒绝，不自动删旧文件。失败的 .incomplete 目录留待人工审查。遇到未知目录、链接或不安全权限时停止。verify-backup 验证文件集合、哈希、大小，不能证明远端数据仍存在；校验不是密码学签名。

备份不包含已经回收的多吉云音频内容，只保存其元数据。多吉云桶需要由维护者独立备份并与数据库备份时间一致；远端已删除的文件无法仅靠 SQLite 恢复。记录删除/设备撤销等状态回退可能复活过期权限、导致重复 AI 调用或远端清理；不自动执行数据恢复。在离线恢复演练中，先确保没有任何旧实例或 worker 在运行，核验备份，将数据库和 objects 复制至新的隔离私有目录并调整专用账号所有权，保留当前完整目录作为独立备份；核对对应版本和远端存储状态、撤销旧会话/设备凭据及任务状态后，才由维护者决定是否切换正式数据目录。不要把旧备份直接覆盖正在运行的数据。当前不提供一键数据还原或自动定时备份，遵循自托管者自行管理备份的既定方案。

## 6. 验收范围

CI 的 Python 测试仅覆盖配置/端口验证、WAL 副本完整性、原子配置与符号链接保护、模拟 systemd 健康失败回退、不兼容 schema 拒绝、代理配置契约。Go 全量回归继续执行。真实 systemd、宝塔站点、证书、外部供应商、长时间运行及全链路还未验收；不能据此宣布已部署生产。C1 原厂写入仍禁用，PWA 分支与 main 保持不变。


C6 集成候选在 schema 7 上内嵌 PWA，根路径显示登录页。以上关于 C4 根路径 503 的说明仅适用 C4。管理工具仍拒绝自动跨 schema 升级；不要强制覆盖旧数据库。
