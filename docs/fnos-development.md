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
