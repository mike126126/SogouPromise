# fnOS Native 适配开发约束

状态：开发分支，尚非可安装 FPK。保留主线 HTTPS 安全策略，不将预览模式当作正式部署。

- 原生 FPK，独立端口，应用原有账号；不使用 Docker、飞牛统一网关、飞牛 SSO，不管理域名或证书。
- 通用前端根据 secure context 显示安装提示；普通服务器原有部署方式不变。
- 现有 web-install 只接受回环地址的可信 HTTPS 代理，固定 HTTPS origin；登录 cookie 使用 __Host- 前缀及 Secure，设备协议亦依赖 HTTPS。必须新增明确的 NAS 模式和隔离的 HTTP 会话，不能通过伪造 TLS 状态或删除全局检查来实现。
- LAN HTTP 使用 IP 与端口；不自动暴露公网。反代 HTTPS 使用可信代理来源和受验证的 host/origin，不信任任意客户端提交的 X-Forwarded-Proto。HTTPS 会话不可降级到 HTTP。初始管理员创建需要防止局域网其他用户抢先初始化；HTTPS 域名切换不能破坏数据库及已有设备绑定。
- NAS 本地数据需要用户选择授权目录。fnOS 授权根目录由 TRIM_DATA_ACCESSIBLE_PATHS 提供（冒号分隔），授权变更由配置回调处理；仅浏览已授权目录，不扫描系统全盘。包用户非 root，保存前检查真实读写能力；拒绝越界、符号链接跳转及无授权路径。
- 现有 localAudioStore 使用私有 audio 子目录和存储身份 marker，继续复用。NAS 主副本机存储需独立目录、独立持久化身份；已有单本机存储 ID 算法及普通服务器路径保持兼容。变更主存储用已有副本校验、切换流程，禁止静默重定位。挂载缺失、空间不足、权限撤销不得回退系统盘；临时上传/转码占用也需要明确限制和验证。
- 程序与持久数据分离，TRIM_APPDEST 只读，TRIM_PKGVAR 负责私有配置与数据库；不硬编码 /vol1。用户授权目录中的录音默认保留，升级/卸载行为以真机验收为准。
- fnpack 从 Native 模板开始，使用已有 Logo、按 CPU 架构编译；检查 FFmpeg/ffprobe 运行依赖与许可证。测试包不提交应用商店，正式签名由开发者证书完成，私钥不得入库。

参考：
- https://developer.fnnas.com/docs/
- https://github.com/FNOSP/fnos-developer-skill
- https://github.com/ckcoding/fnnas-docs/blob/main/docs/core-concepts/privilege.md
- https://github.com/ckcoding/fnnas-docs/blob/main/docs/core-concepts/environment-variables.md

验收门槛：HTTP/HTTPS 身份边界、授权目录与主副存储、安装启停/重启/升级、磁盘异常、原服务器回归、E1 同步、HTTPS PWA、反代上传/播放。未通过不得标记正式版。


## 独立端口开发实现（待 CI 和真机验证）

- NAS 模式显式由 `SOGOU_FNOS=1` 启用；默认普通服务器仍保持原有 HTTPS 限制。
- Native 启动器计划使用 `--web-install --listen 0.0.0.0:18888 --data-dir <私有数据目录>`。18888 为暂定测试端口。
- 首次初始化与普通服务器一样只创建管理员，不需要额外凭据。NAS 首次初始化支持直接局域网 IP 访问及可信 HTTPS 反向代理域名访问，完成后关闭初始化接口。无需先通过 IP 初始化；建议及时创建管理员，避免未初始化服务被其他人访问。
- HTTP 仅允许私有来源和匹配实际本机监听 IP/端口的 Host；使用隔离的 12 小时会话，不能改名重放至 HTTPS。HTTP 仍不加密，不直接暴露公网。
- HTTPS 反代目标为同机 `127.0.0.1:18888`，由用户自行配置第三方代理，须保留原 Host 并覆盖 X-Forwarded-Proto 为 https。程序不自动管理域名或证书。代理容器等非回环网络来源暂不支持。
- 设备绑定、上传、实时转写和外部音频回调仍需要 HTTPS，不能通过降低原设备协议安全性实现 LAN HTTP。腾讯云识别的 HTTPS 回调地址在 HTTPS 访问下保存 AI 配置时确定。
- HTTP/HTTPS 使用同一数据库和录音存储，但浏览器分别登录；不自动迁移会话。


## Native FPK 测试包构建

- 应用包名 sogoupromise，测试版本 0.15.1，默认端口 18888，可在安装向导修改；使用 fnOS 1.2.1200 起的向导端口变量。最低版本待真机验证。
- 桌面以独立浏览器窗口打开 HTTP 端口，不接入网关。首次网页初始化直接创建管理员。
- 包用户运行，依赖系统已有 curl、flock、ffmpeg、ffprobe，不自动安装系统软件；启动时检查。
- 应用配置存于 TRIM_PKGETC，数据库在 TRIM_PKGVAR/instance，录音保存在用户指定授权目录内的 audio 子目录。
- 配置授权变更触发服务重启，升级保留配置和数据库。卸载脚本不删除数据；但 fnOS 自己可能清理包私有目录，因此正式版须完成备份/恢复与卸载行为验收。
- 本地构建：安装官方 fnpack 1.3.4、Go（版本见 server/go.mod）、Python Pillow，执行 bash deploy/fnos/build.sh amd64 /absolute/output。arm64 同理。默认无签名，仅限测试。正式签名使用已在本机导入的证书，追加 --signed；私钥不能入库。
- GitHub Actions 构建采用官方 CDN 下载固定版本 fnpack；当前未获取独立官方 SHA256，构建日志记录下载文件 SHA256。正式发布前需补充可信固定哈希校验。
- 无签名 FPK 不提交应用商店；验收前不合并 main。


## 开发者证书签名构建

开发者中心已注册包名 `sogoupromise`，保持 Manifest 和桌面入口不变。GitHub 仓库配置 `FNOS_SIGN_KEY` 与 `FNOS_SIGN_CERT` 两个 Secrets（PEM 原文）。仅在本仓库 develop/fnos 分支更新 Manifest、签名工作流，或显式运行该工作流时生成签名候选包。普通开发构建仍为无签名。签名步骤单独注入 Secrets，校验证书与私钥匹配及有效期，使用 fnpack 显式指定临时文件，检查包内签名元数据及嵌入证书，清除临时私钥，只上传 FPK 与 SHA256 文件。fnpack SHA256 固定为两次既有成功构建实际观测的相同值，非独立官方公布校验值。证书在线状态、账号归属与最终签名校验由飞牛开发者中心验证。不会自动提交审核或发布应用。

## 应用商店元数据（0.15.3）

- 注册包名：sogoupromise（不变）
- 开发者：林浩楠，https://linhaonan.com
- 发布者：SogouPromise，https://github.com/mike126126/SogouPromise

搜狗之约是一个由录音笔爱好者发起的免费开源项目。它为失去官方云服务的搜狗智能录音笔重新提供录音同步、跨设备管理、语音转写、AI 校对、智能总结和私人云存档能力。

它不是简单地修复一个已经失效的 APP，也不是重新搭建搜狗原来的云服务，而是保留搜狗录音笔的原厂录音能力，为它构建一套可以由用户自己部署、自己控制、持续使用的现代化录音生态。

**有搜狗录音笔，它是一整套全新的智能录音生态；没有搜狗录音笔，它也是一款独立、专业的自托管 AI 语音笔记应用。**

## 0.15.5 卸载与重装

- 卸载向导使用标准 wizard_data_action，默认 keep。保留时不删除任何业务数据；明确选择 delete 时只删除本应用私有 instance 子目录，绝不删除云端或独立授权目录中的录音，也不删除其他备份。飞牛系统本身的保留应用文件选项如出现也必须选择保留。
- 重装选择原存储空间，安装回调支持已有私有数据库与端口配置，不重新初始化数据库；端口按本次向导设置，原有授权可能需要重新授予。
- 模拟测试覆盖保留数据及配置、仅保留数据、重装重新打开数据库、明确删除私有数据及外部文件保留。fnOS 框架本身是否回收目录需要实际 Beta 卸载/重装验证，旧版本不具备新增向导，首次升级前须先停止服务并在应用目录之外备份私有数据。优先尝试应用中心手动安装同包名更高版本 FPK，不必先卸载。
- Manifest 已声明 maintainer=林浩楠、maintainer_url=https://linhaonan.com、distributor=SogouPromise、distributor_url=https://github.com/mike126126/SogouPromise；开发者中心的发布者身份可能由认证账号独立决定，需在平台核实，不能通过改签名证书伪造发布者。

## 0.15.6 本地存储安全重新初始化

- 仅飞牛模式下、新增本地存储目标的私有 audio 目录内只有一个有效但不匹配的旧标识时提示安全重新初始化。用户须确认旧服务停止。后端再次验证授权、目录身份、内容及数据库存储引用，已有主副配置不可重置。
- 原 audio 目录完整移动到同一授权目录内的随机私有隐藏备份目录，绝不删除文件或覆盖旧标识。重新测试及保存才初始化新目录。存在任何业务文件、未知文件、符号链接、当前实例标识或已有存储引用均拒绝。现有 S3 及数据库配置不变。
- 中文错误提示区分授权、旧标识、目录非空、空间与读写问题。真实飞牛安装及界面仍须验收。
