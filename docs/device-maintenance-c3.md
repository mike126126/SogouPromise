# 搜狗 E1 录音笔安装教程｜搜狗之约

<p align="center"><strong>从原厂录音笔开始，一步一步安装、连接和使用搜狗之约。</strong></p>

本教程面向第一次接触搜狗 E1 改造、没有编程经验的用户。即使你从未使用过 ADB 或电脑终端，也可以按下面的步骤操作。

搜狗之约是在用户自有 E1 上安装自主开发的软件及界面适配组件，**不是刷机，不是恢复出厂设置，也不是替换整套原厂系统。** 安装工具会读取并校验你自己的设备资源，在独立的运行目录生成所需程序，保留原厂系统文件和录音功能，并提供恢复原厂启动的路径。

> [!IMPORTANT]
> 本教程只适用于搜狗 E1 的兼容固件，不适用于其他型号。不同批次的 E1 也可能存在差异，最终以安装工具的兼容性检查和对应版本的发布说明为准。正式安装包请从 [GitHub Releases](https://github.com/mike126126/SogouPromise/releases) 下载；如果尚未发布适用版本，请先等待，不要将源码压缩包、开发测试脚本或第三方固件当作正式安装包。安装前请完整备份录音，阅读[项目使用授权及免责声明](https://github.com/mike126126/SogouPromise#license)。

## 快速导航

- [一、安装前准备](#prepare)
- [二、在录音笔上开启 ADB 权限](#enable-adb)
- [三、在电脑上准备安装工具（Mac / Linux）](#computer)
- [Windows 10 / 11 专用安装与维护流程](#windows)
- [四、连接 E1 并检查兼容性](#connect)
- [五、首次安装搜狗之约](#first-install)
- [六、连接自己的服务器和 APP](#pair)
- [七、已经安装过的设备如何升级](#upgrade)
- [八、恢复原厂界面、软卸载及版本回退](#restore)
- [九、常见问题与排查](#faq)

**首次安装的完整顺序：** 备份录音 → 开启 ADB → 下载工具及安装包 → USB 连接电脑 → 检查兼容性 → 安装 → 正常重启 → 联网并绑定 APP。

<a name="prepare"></a>

## 一、安装前准备

| 需要准备 | 具体要求 |
| --- | --- |
| 搜狗 E1 录音笔 | 能正常开机、录音和保存文件；设备归本人合法使用。 |
| 一台电脑 | **macOS（Mac 电脑）、Linux、Windows 10 / 11**。Windows 使用支持 Windows 的新版完整预构建安装包与 Python 3.13 或更新版本；先完成第一、二部分，再直接进入 [Windows 专用安装流程](#windows)。Windows 真机兼容性以对应发布说明为准。手机不能直接安装录音笔程序。 |
| USB 数据线 | 必须支持数据传输，有些线只能充电。连接电脑的 USB 接口时尽量不用不稳定的扩展坞。 |
| 安装包 | 从项目 [Releases](https://github.com/mike126126/SogouPromise/releases) 下载对应版本的 E1 设备端**预构建安装包**，不是服务端 Linux 程序，也不是 GitHub 自动提供的 Source code ZIP。 |
| 电脑上的工具 | Python 3（Windows 必须为 3.13 或更新版本）和 Google 官方 ADB（Platform-Tools）。使用完整预构建包时无需安装 Go、Android Studio，也不需要自己编译程序。 |
| 电量及空间 | 建议电量充足、连接稳定电源；设备存储需有足够剩余空间。安装器会检查所需空间并额外保留至少 64 MiB。 |

### 1. 先把原有录音备份到电脑

1. 在录音笔上按停止键，结束正在进行的录音，等待保存完成。
2. 用平时可以正常导出录音的 USB 文件传输方式，将所有重要录音（包括 MP3、WAV 和语音备忘录中需要保留的文件）复制到电脑的一个独立备份文件夹。
3. 在电脑上打开备份目录，随机播放几段音频，核对文件数量与大小，确认备份不是空文件、不只是快捷方式。
4. 如果电脑无法正常导出已有录音，请先解决备份问题，再继续安装。

> [!WARNING]
> 请勿在录音中、暂停中、正在保存文件时安装、升级、拔线或强制重启。不要为安装腾空间而删除尚未备份的原始录音，也不要选择「恢复出厂设置」。

<a name="enable-adb"></a>

## 二、在录音笔上开启 ADB 权限（首次安装必做）

ADB 是电脑通过 USB 与录音笔进行维护通信的工具。原厂 E1 的这个入口比较隐蔽，普通用户在设置里直接找不到是正常的。**没有开启 ADB，安装工具就无法识别录音笔。**

### 第 1 步：打开原厂录音笔的设置

1. 将 E1 正常开机，停留在待录音的主界面。
2. 在录音笔触摸屏上滑动，进入功能菜单。
3. 点击「本机设置」（部分界面可能称为设备设置）。
4. 点击「通用设置」。
5. 点击「关于本机」。

### 第 2 步：连续点击 MAC 地址

在「关于本机」页面，找到显示 **MAC 地址** 的那一栏，在这一栏的文字或地址上连续快速点击多次，进入隐藏的调试状态。

**注意：点的是 MAC 地址，不是固件版本号，也不是录音笔的 SN 号。** MAC 地址是设备网络标识，不是稍后电脑命令中使用的 ADB 序列号。

原厂设置的关键路径是：

> 本机设置 → 通用设置 → 关于本机 → 连续点击 MAC 地址

不同固件的提示和点击次数可能不同，因此不规定必须点几次。部分固件在触发后即可连接 ADB；若触发后显示调试选项或增加了「基本设置」入口，请找到 ADB（或 USB 调试）开关并打开。没有看到开关时，先按第四部分实际检测电脑能否识别设备，不要反复修改其他系统选项。

此隐藏入口也有 [E1 使用者的实际操作记录](https://whycan.com/t_12087.html) 可供参考。若你的机器找不到对应入口或无法开启，请停止并反馈固件信息，不要使用来路不明的解锁工具、刷机包或短接方法。

### 第 3 步：连接 USB

保持录音笔开机、空闲，使用支持数据传输的 USB 线将 E1 与可信任的电脑连接。如设备出现 USB 调试授权提示，只允许自己的电脑。是否开启成功，以电脑上 ADB 实际识别结果为准，而不是只看是否出现充电图标。

> [!NOTE]
> ADB 是维护权限；只在自己的可信电脑上使用。完成安装及检查后，如设备提供关闭 ADB 的选项，可在不影响当前操作时关闭；以后升级再按需开启。不要将 ADB 调试端口暴露到公网。

<a name="computer"></a>

## 三、在电脑上准备安装工具（Mac / Linux）

下面以 Mac 为主要示例。Linux 电脑采用相同的安装命令，只是下载工具和打开终端的方式略有不同。**Windows 用户不要照抄本节及后面的 macOS/Linux 命令，请直接进入 [Windows 专用流程](#windows)**，完成硬件安装后再返回[第六部分](#pair)连接服务器和 APP。

### 第 1 步：下载 ADB 工具

1. 在电脑浏览器打开 [Google 官方 Platform-Tools 下载页面](https://developer.android.com/tools/releases/platform-tools)。
2. Mac 用户选择「Download SDK Platform-Tools for Mac」；Linux 用户选择 Linux 版。
3. 阅读并同意下载协议，下载 ZIP 压缩包。
4. 打开电脑的「下载」（Downloads）文件夹，双击或右键解压 ZIP。
5. 找到解压出来的 `platform-tools` 文件夹，打开后应能看到名为 `adb` 的程序文件。

为了后续可以直接复制命令，本教程约定文件夹位于个人目录下的 Downloads，即 `~/Downloads/platform-tools`。如果你的下载文件夹在别处，可以将解压后的文件夹移到这里，或者自行替换下面的路径。Linux 用户若没有 Downloads 文件夹，可在文件管理器的个人主目录中创建它。

### 第 2 步：打开电脑终端

- **Mac：** 按键盘上的 Command + 空格键，搜索「终端」或 Terminal，按回车打开。也可以进入「访达 → 应用程序 → 实用工具 → 终端」。
- **Linux：** 从应用菜单打开「终端」；很多桌面环境也支持 Ctrl + Alt + T。

终端是一个可以输入命令的窗口。不用懂编程，只需要按照教程复制代码、粘贴，并按回车。每个代码框执行完成再进行下一步。**不要复制代码框之外的说明文字，不要把示例输出当成命令。** 后面尽量保持使用同一个终端窗口。

先执行：

```sh
ADB="$HOME/Downloads/platform-tools/adb"
"$ADB" version
```

如果看到 `Android Debug Bridge version ...` 等版本信息，就表示电脑上的 ADB 工具可以正常运行。ADB 虽然名称中有 Android，但 E1 也提供了对应的调试通信接口，并不表示需要安装 Android 系统。

如果显示 `No such file or directory`，请返回文件管理器，核对 ADB 的真实位置；如果下载工具无法正常启动，请到官方页面重新下载与电脑系统匹配的版本，不要从不明网站下载或关闭整机安全防护。

### 第 3 步：检查 Python 3

继续在终端执行：

```sh
python3 --version
```

如果看到 `Python 3.x.x` 的版本号，说明已经安装 Python 3，可以直接进行下一步。

- **Mac：** 如果没有 Python 3，可打开 [Python 官方下载页](https://www.python.org/downloads/macos/)，下载适合当前 macOS 的 Python 3 安装程序，双击 PKG，按向导完成安装。关闭并重新打开终端，再执行上一条命令；如重新打开终端，也请重新执行定义 `ADB` 的命令。
- **Linux：** 多数发行版已有 Python 3。如没有，可通过本系统的软件管理工具安装 Python 3。例如 Ubuntu / Debian 可执行：

```sh
sudo apt update
sudo apt install python3
```

这两条命令仅用于上述 Linux 发行版的软件安装，Mac 用户不需要执行，也不需要 Homebrew。安装 E1 程序本身不需要给电脑上的 Python 命令加 `sudo`。

### 第 4 步：下载并解压搜狗之约 E1 安装包

1. 打开项目的 [GitHub Releases](https://github.com/mike126126/SogouPromise/releases) 页面。
2. 点击准备安装的版本，在发布页下方展开 **Assets（资源）**。
3. 在发布说明中确认设备型号、适用固件和安装包名称，下载完整 E1 设备端预构建 ZIP 及对应的 SHA256 校验文件（如发布页另有说明，以该说明为准）。
4. 如果发布页提供校验值，建议在解压前核对 ZIP 文件。Mac 使用 `shasum -a 256`，Linux 使用 `sha256sum`；输入命令和一个空格后，将 ZIP 文件拖入终端（或输入其完整路径），按回车，将输出的 64 位校验值与官方发布的该文件校验值逐一核对。校验不一致时不要安装。
5. 解压 ZIP。请勿只取出其中的一个 Python 文件运行，工具依赖包内的其他文件。
6. 找到内含 `device` 文件夹的目录。为了方便照着本教程执行，可把这一层文件夹改名为 `SogouPromise-E1` 并移到「下载」目录。

正确的完整预构建包目录中应当包含以下文件（其余文件也须保留）：

```text
SogouPromise-E1/
└── device/
    ├── installer/
    │   ├── maintain_e1.py
    │   └── transaction.sh
    ├── prebuilt/
    │   ├── e1-agent
    │   ├── e1-time-helper
    │   └── SHA256SUMS
    ├── boot/
    └── ui/
```

> 如果找不到 `device/prebuilt` 文件夹，说明你手上的文件可能是源码归档而不是完整预构建包。本教程不要求普通用户编译 Go 程序。请重新下载对应的设备安装包，或等待正式发布；不要从其他版本拼凑二进制文件。

### 第 5 步：让终端进入安装包目录

在终端执行：

```sh
cd "$HOME/Downloads/SogouPromise-E1"
ls device/installer/maintain_e1.py device/prebuilt/SHA256SUMS
python3 device/installer/maintain_e1.py --help
```

如果能看到文件路径以及包含 `install`、`upgrade`、`status` 等选项的帮助信息，说明安装包目录正确。否则，检查是否多解压了一层文件夹。

Mac 用户也可以直接在终端输入 `cd` 加一个空格，随后从访达把**包含 device 文件夹的外层目录**拖到终端中，再按回车。Linux 文件管理器通常也可以在相应目录右键选择「在终端中打开」。新开的终端要重新定义 `ADB` 和稍后使用的 `SERIAL`。

<a name="connect"></a>

## 四、连接 E1 并检查兼容性

### 第 1 步：确认电脑已经识别录音笔

确认录音笔已打开 ADB，保持开机、空闲，并用 USB 数据线接入电脑。在终端执行：

```sh
"$ADB" devices -l
```

正常情况下会出现类似以下内容：

```text
List of devices attached
<你的设备序列号>    device
```

第一列是 ADB 设备序列号，第二列为 `device` 时表示连接可用。实际输出可能还附带 product、model 等信息；某些 E1 的 ADB 甚至会显示与实际型号不同的标识，这是原厂调试接口的表现，不能用该显示名称代替兼容性检查。

- 只有 `List of devices attached`，没有下一行：电脑尚未识别 E1。请先看[常见问题](#faq)。
- 显示 `offline`、`unauthorized`：连接还未就绪，先解决连接或授权问题。
- 显示多台设备：建议拔掉其他安卓设备或录音笔，只保留要安装的 E1。

### 第 2 步：选中自己的设备

复制刚才输出第一列的真实 ADB 序列号，在下列命令中替换引号内的示例文字，然后执行：

```sh
SERIAL="在这里填入你自己的ADB序列号"
"$ADB" -s "$SERIAL" get-state
```

注意不要照抄示例文字，不要填写「关于本机」页面上的 MAC 地址或其他编号。只要输出 `device`，即表示已经成功选中目标设备。后续命令中使用的 `"$SERIAL"` 会自动引用刚才填写的序列号，无需每次重新输入。

如果关闭终端、切换电脑或更换录音笔，需要重新执行这两条设置命令，并按第三部分第 5 步的方式进入当前安装包目录：

```sh
ADB="$HOME/Downloads/platform-tools/adb"
SERIAL="在这里填入你自己的ADB序列号"
```

### 第 3 步：运行安装前检查（仅检查，不安装）

保持终端位于完整安装包目录，执行：

```sh
python3 device/installer/maintain_e1.py status --adb "$ADB" --serial "$SERIAL"
```

这一步只检查设备，不会安装、刷写或更换启动入口。它会检查目标架构、原厂程序的准确指纹、原厂启动链及当前启动状态。

首次安装、原厂 UI 正常运行时，预期输出包含：

```json
{
  "next_boot": "OEM",
  "running": "oem"
}
```

实际输出还会包含其他字段。重点看下面两项：

| 字段或值 | 含义 |
| --- | --- |
| `running: oem` | 录音笔目前运行的是原厂界面。 |
| `running: patched` | 录音笔目前运行的是搜狗之约适配界面。 |
| `next_boot: OEM` | 下一次正常开机将进入原厂界面。 |
| `next_boot: SogouPromise` | 下一次正常开机将进入搜狗之约。 |

只有状态检查通过、确认这是首次安装且设备当前运行原厂界面时，才继续第五部分。如果之前安装过搜狗之约（即使暂时恢复了原厂界面），请前往[升级](#upgrade)或[恢复](#restore)部分，不要把旧安装误当成首次安装。

如果出现 `ERROR`、`Unsupported OEM executable`、`Unsupported OEM boot chain` 或 `Unknown startup override`，说明兼容性或启动配置检查未通过。**请到此停止，不能通过改哈希、删原厂文件或跳过校验来强行安装。** 在 [Issues](https://github.com/mike126126/SogouPromise/issues) 说明设备型号、固件版本和已脱敏的报错。

<a name="first-install"></a>

## 五、首次安装搜狗之约

### 第 1 步：再次确认安装条件

- [ ] 已备份并验证重要录音。
- [ ] 已停止录音、等待文件保存完成，电量充足。
- [ ] ADB 连接稳定，已选中自己的 E1。
- [ ] 使用完整且来源可信的 E1 预构建安装包。
- [ ] 上一步状态检查成功，设备是首次安装且处于原厂运行状态。

### 第 2 步：执行安装命令

在同一个终端窗口复制并执行：

```sh
REAL_TMP="$(cd "${TMPDIR:-/tmp}" && pwd -P)"
TMPDIR="$REAL_TMP" python3 device/installer/maintain_e1.py install --adb "$ADB" --serial "$SERIAL" --yes
```

第一行用于规范电脑上的临时目录路径；第二行才是安装命令。`--yes` 表示你已确认停止录音、完成备份并同意本次安装，并不是跳过安全校验。

安装程序会自动：

1. 校验 E1 原厂程序、启动链及独立运行目录条件。
2. 从你自己的 E1 读取需要的原厂资源，在电脑临时目录应用项目的界面差量补丁。
3. 校验包内预编译 Agent 和时间助手的 SHA256 与架构，无需自行编译 Go。
4. 检查录音笔剩余空间，并通过 USB 传输新程序、核验完整性。
5. 在独立的运行目录完成事务式安装，设置下一次正常开机的启动目标。

等待命令运行结束。不要在过程中关闭终端、拔掉 USB 线、关机或开始录音。设备原厂系统文件保留；工具不包含原厂完整固件，不会将其上传到任何服务器。

正常完成后，终端应出现类似：

```text
PASS: install; reboot normally; previous runtime and data retained
```

只有确认看到正确的完成提示、命令结束后才继续。出现错误或意外断线时先重新连接、运行 `status` 查看状态，不要直接重复安装或强行重启。

### 第 3 步：正常重启录音笔

1. 安装结束后，在录音笔上按正常方式关机，等待完全关机，再正常开机。
2. 不要选择「恢复出厂设置」，也不要使用强制重启或当作刷机处理。
3. 正常开机后，查看是否进入搜狗之约的新界面，检查功能菜单、待录音页面和文件列表。

如果 USB 连接因正常重启中断，等待设备启动完成后重新接入电脑。如需再次打开 ADB，参考第二部分。

### 第 4 步：确认安装真正成功

重新执行设备状态检查：

```sh
python3 device/installer/maintain_e1.py status --adb "$ADB" --serial "$SERIAL"
```

应当看到 `next_boot` 为 `SogouPromise`，`running` 为 `patched`。然后在录音笔上做最基础的测试：

- 查看原有录音是否仍在。
- 新录一小段测试音频，暂停、继续、停止并等待保存。
- 打开录音文件，播放并确认声音正常。
- 检查录音设置、Wi-Fi 和新功能菜单。

如果仍进入原厂界面，或无法正常录音、播放，请不要进行后续同步操作，先查看[常见问题](#faq)和[恢复原厂界面](#restore)的说明。

<a name="pair"></a>

## 六、连接自己的服务器和 APP

安装录音笔程序和连接云服务是两件事。设备安装成功后，即使暂时没有服务器，也可以使用兼容的本地录音能力；要启用云同步、AI 整理、智能标题和跨端录音库，需要完成自托管服务部署与绑定。

### 第 1 步：准备自己的搜狗之约 APP

1. 按 [服务端安装教程（宝塔面板）](web-install.md) 部署自己的服务器，完成网页安装向导。
2. 在手机或电脑浏览器打开自己的 HTTPS 网站地址，使用安装时创建的管理员账号登录。
3. 如果希望像普通 APP 一样使用，参考 [APP 安装教程](app-install.md)，将网页应用安装到手机或电脑。

### 第 2 步：在录音笔上连接 Wi-Fi

进入新界面的功能菜单，打开「设备设置 → 网络和连接」，进入 Wi-Fi 相关设置，选择可访问你的服务器的无线网络，完成连接。绑定或同步前请确认录音笔能正常联网。

### 第 3 步：设置服务器地址

1. 打开录音笔新界面的「设备设置 → 服务器设置」。
2. 点击「更换服务器」或当前版本显示的地址配置入口。
3. 填入自己部署的服务域名，例如 `record.example.com`（这里仅为示例，请替换成你的真实域名）。
4. 如果输入框已经固定显示 `https://`，只填后面的域名；如果要求完整地址，则填写以 `https://` 开头的网址。不要重复填写协议，不要添加 APP 页面后的路径、密码或 API Key。
5. 确认保存；更换既有服务器会解除本机原有绑定，但不会自动删除旧服务器中的录音，请谨慎操作。

### 第 4 步：扫码绑定

1. 在录音笔功能菜单中打开「绑定 APP」页面。未绑定时，设备与服务器通信成功后会显示二维码；如有需要，点击「刷新二维码」。
2. 打开手机上的搜狗之约 APP，确认已经登录同一个自托管服务。
3. 点击底部「设备」，进入设备管理页，点击「+ 绑定设备」。
4. 允许自己使用的 APP / 浏览器访问相机，将录音笔屏幕上的二维码置于扫描框内。若扫码不便，也可按 APP 的提示选择本地照片识别或手动输入配对码。
5. 等待设备和服务器完成真实绑定确认。录音笔显示「已绑定 · 在线」，APP 设备管理页也出现这台 E1 后，即表示绑定成功且当前在线。

已绑定和在线是不同状态。已绑定但离线时，先检查 Wi-Fi、HTTPS 证书和服务器状态，不需要马上解绑或重新安装。

### 第 5 步：验证自动同步

录制一小段没有隐私敏感内容的测试音频，停止并保存，等待录音笔自动上传。在 APP 的「录音库」中查看新录音，再检查转写、校对、总结等配置是否正常（具体 AI 功能取决于已配置的服务及额度）。

默认优先同步新录音；历史录音需在录音笔的「同步状态 → 历史录音同步」中按界面提示明确确认后才会批量同步。不要为了测试重新传输全部历史录音；需要启用时请考虑存储空间及 AI 服务可能产生的费用。

<a name="upgrade"></a>

## 七、已经安装过的设备如何升级

如果你的 E1 已在运行搜狗之约，不需要重新执行首次安装。先查看对应版本的 Releases 说明：有些更新只涉及服务器和 APP，**根本不需要升级 E1。**

当前完整设备安装器采用保守的安全流程：先让录音笔正常重启进入原厂界面，待旧版进程全部退出后才切换完整运行目录。不要擅自省略这一步；后续如果正式发布包提供经过验证的不同升级方式，以该版本说明为准。

1. 下载新版完整 E1 安装包并解压，进入新版安装包内含 `device` 的目录。重新设置 ADB 路径和正确设备序列号。
2. 结束录音并完整保存、备份重要文件，然后运行 `status` 确认连接与兼容性。
3. 执行新版安装包的升级命令：

```sh
REAL_TMP="$(cd "${TMPDIR:-/tmp}" && pwd -P)"
TMPDIR="$REAL_TMP" python3 device/installer/maintain_e1.py upgrade --adb "$ADB" --serial "$SERIAL" --yes
```

4. 如果终端出现 `Restart the E1 normally into OEM, then repeat the SAME command.`，意思是：**请先正常关机再开机，进入原厂界面，然后重新执行刚才同一条升级命令。** 这不是安装失败，不是恢复出厂设置，也不会主动清空录音或绑定。重启之后确认 ADB 重新连上，并运行 `status` 查看是否已进入 `oem`。
5. 再执行上面同一个 `upgrade` 命令，等待 `PASS: upgrade` 等正常完成提示后，再正常重启进入新版。如果开始时已运行原厂 UI，并且命令直接完成升级，则无需人为重复第一阶段。
6. 重启后运行 `status`，检查本机文件、录音播放、绑定状态及同步是否正常。

安装器会尽量保留原来的录音、绑定配置和上传队列，不要因为升级去恢复出厂设置、重新绑定所有设备或全部重新同步。保留终端输出中的 `Transaction:` 事务编号，以备出现问题时判断是否能安全回退。

<a name="restore"></a>

## 八、恢复原厂界面、软卸载及版本回退

以下操作也必须在设备空闲、录音保存完成且已经备份的前提下进行。请使用与当前设备安装兼容的完整安装包，在同一个终端正确设置 `ADB`、`SERIAL` 后执行命令。

### 1. 临时恢复原厂界面（优先选择）

如果只是想重新使用原厂界面，执行：

```sh
python3 device/installer/maintain_e1.py restore --adb "$ADB" --serial "$SERIAL" --yes
```

成功后按正常方式关机再开机，就会进入原厂界面。这个操作解除自定义启动入口，保留搜狗之约程序目录、配置和录音；**它不是恢复出厂设置，不会重新刷写固件。** 如果以后需要重新启用搜狗之约，请用兼容包的升级流程，不要将其视为全新安装。

### 2. 软卸载搜狗之约

如果暂时不想保留正在使用的搜狗之约运行目录，执行：

```sh
python3 device/installer/maintain_e1.py uninstall --adb "$ADB" --serial "$SERIAL" --yes
```

如果提示先重启进入 OEM，请正常重启，确认原厂界面正在运行且 ADB 已连接后，重复执行同一条命令。成功后会把原运行目录移动到私有事务备份中，而不是直接永久删除。原始录音及设备管理状态保留。不要为了释放空间手动删除这些备份或不认识的系统文件。

### 3. 回退到先前的版本（高级操作）

如果新版本有问题并且设备上仍有安装器生成的有效旧版本备份，可在明确事务编号后使用 `rollback`。先保存报错和 `status` 状态；普通用户建议先在 Issues 请维护者帮助核对正确的事务编号，不要猜测。

```sh
TX="替换为包含有效旧版本备份的事务编号"
python3 device/installer/maintain_e1.py rollback --adb "$ADB" --serial "$SERIAL" --transaction "$TX" --yes
```

只有在该事务存在完整、经过校验的旧版本文件和校验清单时才允许切换。如果提示重启进入 OEM，同样需要正常重启并再次执行同一命令。回退只针对设备端运行版本，不会把服务端数据库或用户录音回退到过去的某个时间。


<a name="windows"></a>

## Windows 10 / 11 专用安装与维护流程

> [!IMPORTANT]
> 请使用明确包含 Windows 支持的新版 **E1 设备端完整预构建安装包**。旧版安装器会拒绝在 Windows 运行，不能仅靠改命令或跳过系统检查解决。Windows 宿主代码已适配，实际真机适用范围与 USB 驱动仍以对应版本的验收和发布说明为准。无需 WSL、虚拟机、Android Studio 或 Go。先完成[第一部分备份录音](#prepare)及[第二部分开启 ADB](#enable-adb)。

### Windows 第 1 步：准备 Python 3.13 或更新版本

1. 打开 [Python 官方 Windows 下载页面](https://www.python.org/downloads/windows/)，安装 Python 3.13 或更新的正式稳定版本（建议 64 位，与自己的电脑架构匹配）。
2. 如果安装程序提供将 Python 加入 PATH 的选项，按向导启用。安装完成后，从 Windows 开始菜单搜索 **PowerShell**，点击打开，无需以管理员身份运行。
3. 输入：

```powershell
python --version
```

结果应为 Python 3.13.x 或更高版本。如果找不到 `python`，检查是否已安装、终端是否重新打开、PATH 是否正确。使用 Python Launcher 的用户也可以用 `py -3.13 --version` 检查已安装的 3.13，后文的每条 `python` 命令对应换为 `py -3.13`（其他 Python 版本请替换成实际版本）。

Windows 对 Python 版本有明确要求，是因为安装器需要在电脑上创建只允许本用户及管理员访问的临时目录，用于保护从自己录音笔读取的原厂资源。不要使用旧版 Python 或修改脚本绕过检查。

### Windows 第 2 步：下载并解压 ADB

1. 打开 [Google 官方 Platform-Tools 下载页面](https://developer.android.com/tools/releases/platform-tools)，选择 **Download SDK Platform-Tools for Windows**。
2. 在资源管理器打开「下载」文件夹，右键 ZIP 选择「全部解压缩」。
3. 找到内部包含 `adb.exe` 和相关 DLL 的 `platform-tools` 文件夹，将整个文件夹放入个人 Downloads 文件夹。不要只复制 `adb.exe` 一个文件。

返回 PowerShell，执行：

```powershell
$ADB = "$HOME\Downloads\platform-tools\adb.exe"
& $ADB version
```

应该看到 Android Debug Bridge 的版本信息。若你的下载目录在其他位置，按实际位置修改变量（路径含空格时保留引号）。

### Windows 第 3 步：下载完整安装包

1. 打开 [Releases](https://github.com/mike126126/SogouPromise/releases)，下载对应 E1 版本、明确支持 Windows 的完整设备端预构建 ZIP。
2. 如果发布页提供 SHA256 校验值，用 PowerShell 核对下载的 ZIP（将示例路径换为真实文件路径）：

```powershell
Get-FileHash -Algorithm SHA256 -LiteralPath "$HOME\Downloads\实际安装包名称.zip"
```

输出的 SHA256 必须与发布说明一致。不一致时停止，不要安装。

3. 右键 ZIP →「全部解压缩」，找到包含 `device` 文件夹的那一级目录，将其放到个人 Downloads 下并命名为 `SogouPromise-E1`。保留包内所有文件。
4. 返回 PowerShell，在同一窗口执行：

```powershell
Set-Location "$HOME\Downloads\SogouPromise-E1"
Get-Item .\device\installer\maintain_e1.py, .\device\prebuilt\SHA256SUMS
python .\device\installer\maintain_e1.py --help
```

必须看到两个文件及安装器帮助信息。如果路径不同或多解压一层，请在资源管理器找到真实目录后修改命令；不要使用缺少 `device/prebuilt` 的源码包。

### Windows 第 4 步：USB 连接及只读检查

确保 E1 已开启 ADB，结束录音并保存完成，使用数据线连接电脑。

```powershell
& $ADB devices -l
```

看到设备序列号与 `device` 状态后才继续。如果没有显示设备，请先更换 USB 数据线及电脑 USB 接口，再检查 Windows「设备管理器」中是否有黄色警告图标或未识别的 ADB 接口。Windows 能识别存储盘、能充电，并不代表 ADB 已连接。必要时通过 Windows Update 或设备适用的可信签名驱动解决识别问题，不要随意安装未知驱动、关闭驱动签名验证或修改录音笔原厂文件；尚未识别时不能继续安装。若显示 `offline` 或 `unauthorized`，请先解决连接或授权问题。

复制实际序列号，替换下面的示例文字：

```powershell
$SERIAL = "在这里填入你自己的ADB序列号"
& $ADB -s $SERIAL get-state
python .\device\installer\maintain_e1.py status --adb "$ADB" --serial "$SERIAL"
```

仅当 `get-state` 输出 `device` 且安装器状态检查通过后，才能执行写入操作。首次安装应显示 `running: oem`、`next_boot: OEM`；已安装过的设备请使用升级流程。固件或启动链不兼容、未知启动覆盖、报错时请立即停止，不要改哈希或跳过检查。

### Windows 第 5 步：首次安装

在确认重要录音已完整备份、设备空闲、电量充足并完成只读检查后，运行：

```powershell
python .\device\installer\maintain_e1.py install --adb "$ADB" --serial "$SERIAL" --yes
```

安装工具在电脑本地重建适配程序、检查文件完整性、将自主开发组件与本地适配产物传入 E1，并安全切换启动入口。请等待命令完成，不要拔线、录音或关机。

正常完成应看到 `PASS: install; reboot normally; previous runtime and data retained`。之后按[第五部分第 3、4 步](#first-install)正常关机、开机，重新连接 ADB，再运行：

```powershell
python .\device\installer\maintain_e1.py status --adb "$ADB" --serial "$SERIAL"
```

预期应为 `running: patched`、`next_boot: SogouPromise`。确认原录音仍在、录音保存与播放正常，再按[第六部分](#pair)绑定服务器和 APP。若出现错误、压缩槽哈希不一致或 USB 断线，先恢复连接并运行只读状态检查，然后反馈完整脱敏报错，不要强行重试。

### Windows 第 6 步：后续维护（升级、恢复、软卸载与回退）

这些操作与 Mac/Linux 使用同一套安全事务逻辑，须满足停止录音、备份与兼容检查要求。换新版安装包或重新打开 PowerShell 后，需要重新定义 `$ADB`、`$SERIAL`，进入新版安装包的外层目录，并运行 `status`。

- 升级（先使用新版完整安装包）：

```powershell
python .\device\installer\maintain_e1.py upgrade --adb "$ADB" --serial "$SERIAL" --yes
```

- 恢复原厂界面（保留程序及录音，不是恢复出厂设置）：

```powershell
python .\device\installer\maintain_e1.py restore --adb "$ADB" --serial "$SERIAL" --yes
```

- 软卸载：

```powershell
python .\device\installer\maintain_e1.py uninstall --adb "$ADB" --serial "$SERIAL" --yes
```

- 明确存在有效事务备份时的版本回退（高级操作，不要猜测编号）：

```powershell
$TX = "替换为有效事务编号"
python .\device\installer\maintain_e1.py rollback --adb "$ADB" --serial "$SERIAL" --transaction "$TX" --yes
```

若看到 `Restart the E1 normally into OEM, then repeat the SAME command.`，表示先让 E1 正常重启进入原厂界面，再确认 ADB、运行 `status` 并重复同一条维护命令；不是安装失败。请阅读[第七部分](#upgrade)和[第八部分](#restore)的具体安全提示。遇到未知状态、错误或连接中断时，先执行只读检查，不要强行重启或删除设备文件。


<a name="faq"></a>

## 九、常见问题与排查

| 遇到的问题 | 应该怎么做 |
| --- | --- |
| 录音笔连接电脑只充电，ADB 找不到设备 | 检查是否在「通用设置 → 关于本机」连续点击 MAC 地址并打开可能出现的 ADB 开关；更换支持数据传输的线、直接连接另一 USB 接口，保持设备开机。 |
| `adb: command not found` / 找不到 ADB | 按第三部分从 Google 官网下载并解压 Platform-Tools；核对 `ADB` 变量的路径，用 `"$ADB" version` 检查。 |
| ADB 显示 offline / unauthorized | 确认设备已开机、连接稳定，处理可信电脑的调试授权；若没有进行安装或升级，可重新插拔 USB 后再检测。 |
| Linux 显示 USB 权限不足 | 按发行版说明配置本机 USB/ADB 权限（例如适用的 udev 规则），再重新登录或连接；不要为了绕过问题以 root 执行所有安装操作。 |
| `python3` 找不到 | 先安装 Python 3，再重新打开终端。 |
| `can't open file ... maintain_e1.py` | 当前终端所在目录不对；检查解压目录，进入包含 device 文件夹的那一级。 |
| 提示安装 Go 或缺少 prebuilt | 当前下载的可能是源码包或不完整的 ZIP，请下载对应版本完整的预构建 E1 包。 |
| 提示 Unsupported OEM / Unknown startup override | 固件或启动链不在已确认范围内。立即停止，不要跳过校验、改启动文件或刷其他固件。 |
| 提示空间不足 | 先备份重要录音，再通过原厂正常文件管理安全腾出空间；不要擅自删除运行时、事务备份、系统文件。 |
| 安装过程中 USB 断开、报错或回执丢失 | 不要盲目重试、强制重启或删除文件。先恢复稳定连接，执行只读的 status，记录完整脱敏错误，必要时向维护者反馈。 |
| 重启进入原厂界面，没有出现新界面 | 检查 status 的 running / next_boot；可能是安全回退。不要直接强制覆盖安装，先反馈状态再决定是否恢复或重新维护。 |
| APP 无法扫码、显示已绑定但离线 | 核对录音笔和 APP 是否连接同一个 HTTPS 服务、服务器是否正常、证书是否有效以及 Wi-Fi 是否可达。二维码失效时重新生成。 |
| 可以使用 Windows 电脑直接安装吗？ | 可以使用集成 Windows 支持的新版完整 E1 安装包。请按 [Windows 专用流程](#windows) 在原生 PowerShell 安装，并使用 Python 3.13 或更新版本。旧版安装器不支持 Windows；实际 USB 驱动及真机兼容性以发布说明为准。 |

### 反馈问题时，请提供以下信息

前往 [GitHub Issues](https://github.com/mike126126/SogouPromise/issues) 新建问题，可附：

- 录音笔型号、原厂固件显示版本、电脑系统版本；
- 使用的 E1 安装包版本、当前操作到哪一步；
- ADB 是否识别设备、`status` 输出中的 `running` 和 `next_boot`；
- 完整报错及必要的现场截图。

请先遮挡真实设备序列号、MAC 地址、绑定二维码、服务器地址（如不愿公开）、密码、API Key 和私密录音信息。**不要上传原厂完整固件、原厂可执行文件、包含账户凭据的配置或真实录音作为排查附件。**

---

<details>
<summary>开发者参考：安装事务、兼容性与安全边界</summary>

- 安装器入口为 `device/installer/maintain_e1.py`，仅接受明确的目标 ADB 序列号，要求设备提供可用的 ARM64 root ADB shell，并精确验证 OEM 程序、launcher/probe、启动路径、挂载边界。未知固件、未知启动覆盖、符号链接或状态不明时拒绝处理，不要求用户自行修改 root 权限。
- 用户自有 OEM 资源在电脑本地临时目录按精确 SHA256 和压缩槽重建；发布包不包含完整的 OEM 文件或重建后的完整适配可执行文件。预构建 Agent 与时间助手核对 SHA256 和 ELF 架构。源码工作区的 Go 本地构建流程仅面向开发者。
- 当前运行目录为 `/userdata/e1-ui-preview-v11`，启动入口位于 `/userdata/system/SogouE1`。完整暂存、校验、切换均在独立用户数据目录中完成。运行中的程序不能被逐个覆盖；升级、卸载、回退在改造版运行时先解除入口、正常重启回 OEM，再重复命令。
- 私有事务保存于 `/userdata/sogoupromise-maintenance/txn.<32位hex>`。工具核对 boot_id、hook digest、原厂启动链、文件类型及至少 64 MiB 安全余量，使用 /run 私有锁；不自动强制解锁运行中进程。
- 提交顺序为解除旧入口、移动旧完整目录并保存 old.sha256、校验并就位新目录、原子设置新入口。正常中途失败会尝试还原；掉电无法保证执行清理逻辑，未确认完成时应先以 status 检查。保留事务备份和暂存，启动异常走原厂回退路径。只有保存了 old-ui 与有效 old.sha256 的明确事务才可用于回退。
- 用户录音、原厂数据库、绑定、管理状态、凭据、同步及上传队列不应随版本替换而重置；既有状态无法读取时拒绝重新初始化。软卸载不会直接永久清理事务备份。回退设备程序并不等于回退服务器数据。
- CI 对模拟设备文件、安装事务、错误回退、坏文件、陌生 hook、旧版本切换以及活跃程序拒绝等路径有回归检查，并增加 Windows/macOS/Linux 宿主机兼容性测试；预构建包也有完整性检查。Windows 使用 Python 3.13+ 的私有临时目录权限，写入设备校验清单时固定 LF 换行，设备端的事务脚本与安全校验保持不变。模拟测试不能代替 USB 驱动与所有批次的真实硬件验收。当前不声称全部设备兼容，也不声称单次重启升级已在所有设备验收。最终兼容范围、安装器版本及正式包名称以实际 Releases 为准。

</details>

[返回项目首页](https://github.com/mike126126/SogouPromise) · [服务端安装教程](web-install.md) · [APP 安装教程](app-install.md)
