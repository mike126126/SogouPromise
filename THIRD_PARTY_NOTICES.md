# 第三方组件和资源声明

本文件记录首发候选的第三方来源；不会将搜狗之约非商业条款延伸到第三方组件原有许可证授予的权利。完整许可证文本及依赖版本须随最终安装包一并提供。

- Go 服务端依赖以 `server/go.mod`、`server/go.sum` 及构建时实际解析模块列表为准；设备 Agent 以 `device/agent/go.mod`、`device/agent/go.sum` 为准。
- 主要直接依赖：github.com/makiuchi-d/gozxing、github.com/skip2/go-qrcode、modernc.org/sqlite；间接依赖同样需要保留其许可证和声明。实际构建依赖许可证由发布工具汇集，不以本表代替原始许可证。
- Go 工具链/标准库保留对应 LICENSE、PATENTS。
- Mozilla 公共根证书包：`device/agent/public_roots.pem`；原许可证 `device/agent/public_roots.LICENSE` 与来源 `device/agent/public_roots.md`。
- ADB（Android Platform-Tools）、Python、FFmpeg、Nginx 等由使用者通过各自可信发行渠道准备，不在本项目设备安装包中直接分发。
- 录音笔产品名称、原厂系统、标识及硬件外观分别属于相关权利人。设备 UI 差量补丁仅用于合法自有设备本地构建；不提供完整 OEM 源码、固件、原厂可执行程序或本地重建产物。发布前仍须对补丁内新增文本及项目标识进行权属审查。
- PWA 产品图来源见 `frontend/prototype-v4.0.8/ASSET-SOURCES.md`。项目展示照片、视频、截图须经权属及隐私审查方可公开。

软件实际调用的第三方 AI/存储服务不因项目免费而免除其服务条款、隐私义务或费用。