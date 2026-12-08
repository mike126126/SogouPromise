# 搜狗之约 PWA 前端

`prototype-v4.0.8/` 是 Sites 项目 V4.0.8 原始 Git 源码快照，包含托管配置、资源来源与 dist 全部文件；来源提交 735c16f725685c60b7b2e416dbe6e80b3f8242fd。`app/` 是同一版本 dist 文件的原样副本，作为后续正式前端开发基线。

原型使用原生 HTML、CSS、JavaScript，无需前端构建。可用任意静态 HTTP 服务将 app 作为根目录查看，例如 python3 -m http.server 8000 --directory frontend/app。Service Worker 和安装需要浏览器支持的安全上下文（HTTPS 或 localhost）。生产目标是由 Go embed 提供这些静态文件；本次尚未接入 Go。

本版本是交互原型：部分录音、设备、同步及 AI 内容和操作是演示，用户导入的录音保存在浏览器本地；不代表已连接服务端。后续集成见 INTEGRATION.md。
