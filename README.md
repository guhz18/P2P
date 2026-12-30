# 星触 · MobileInput WiFi

把 Android 手机接到 Windows 或 Linux 电脑上。手机可以用来输入文字、操控指针、玩赛车、观察磁场、传输相机画面，也能和另一部手机一起播放左右声道。

## 直接下载

| 平台 | 便携文件 | 启动方式 |
| --- | --- | --- |
| Windows 10 / 11 x64 | [MobileInputWiFi.exe](https://github.com/guhz18/P2P/raw/refs/heads/main/downloads/MobileInputWiFi.exe) | 双击运行，控制台在默认浏览器里打开 |
| Linux x86-64 | [MobileInputWiFi-linux-x64.tar.gz](https://github.com/guhz18/P2P/raw/refs/heads/main/downloads/MobileInputWiFi-linux-x64.tar.gz) | 解压，运行 `./MobileInputWiFi` |
| Android 8.0+ | [MobileInputWiFi.apk](https://github.com/guhz18/P2P/raw/refs/heads/main/downloads/MobileInputWiFi.apk) | 安装已签名的 APK，打开「星触」 |

[SHA-256 校验清单](downloads/SHA256SUMS.txt) · [详细使用说明](使用说明.md) · [许可证](LICENSE) · [第三方声明](desktop/NOTICE.txt)

1. 手机与电脑接入同一可信 WiFi。先启动电脑端，再打开手机端。
2. 点击手机的「扫码连接」，扫描电脑控制台上的一次性二维码。
3. 在手机选择功能。继续扫描新码即可接入更多手机，最多同时 8 台。

![星触电脑控制台，示例二维码无法配对](docs/desktop.png)

图中地址、二维码、延迟与传感器数据为演示用例。操作时请扫描自己电脑上实时生成的二维码。

## 可以怎样组合

| 模式 | 能做什么 |
| --- | --- |
| 文字输入 | 手机输入法打字、听写、增量改词，手动发送失败时尝试写入电脑剪贴板 |
| 触控板 | 移动指针、轻点、左右键、按住拖拽、双指滚动 |
| 体感手柄 | 横屏摇杆、多点按键、倾斜控制、振动反馈 |
| 赛车方向盘 | 加速度计与陀螺仪融合转向、回正校准、油门、刹车、手刹 |
| 物理场探测 | 观察三轴加速度、角速度和磁场，读取设备公开的霍尔原始值 |
| 立体扬声器 | 电脑播放本地文件或分享浏览器支持的音源，多机分配声道、音量与同步补偿 |
| 无线摄像头 | 切换镜头、电脑全屏预览、限本机的 MJPEG 流，可接入 OBS |
| 振动反馈 | 触感测试、音频峰值联动，支持可选虚拟手柄的游戏振动回传 |

<p><img src="docs/phone.png" width="30%" alt="手机功能主页"> <img src="docs/field.png" width="30%" alt="磁场观察示例"></p>
<p><img src="docs/pad.png" width="48%" alt="横屏游戏手柄"> <img src="docs/wheel.png" width="48%" alt="赛车方向盘"></p>

### 运行边界

- 基础功能不安装驱动。游戏默认映射到键盘，按键布局见[使用说明](使用说明.md)。需要连续模拟轴、独立玩家或游戏振动时，Windows 可选本机已配置的 ViGEmBus 与同目录 ViGEmClient.dll，Linux 可选有访问权限的 /dev/uinput。
- Linux 键鼠依赖 X11 与 XTest，文字依赖 AT-SPI，Wayland 有输入限制。桌面端推荐现代 Edge 或 Chrome。Android 需要可用的系统 WebView 和相机。
- 会议软件使用摄像头需要 OBS 虚拟摄像机等桥接。手机只有磁力计时，霍尔一项会保留为未收到读数。音频文件模式支持时间戳缓冲与延迟微调。共享电脑原声时可能有回声。
- 前台切换和传感器能力因机型而异。当前自动化验证覆盖通信、页面和打包。仍需在真机上核对摄像头、马达、传感器、多机听感和游戏驱动兼容性。

## 通信与本地数据

延续 [VoiceBridge](https://github.com/guhz18/VoiceBridge) 的局域网扫码与临时证书方案。多机双向通信使用新的帧格式，需要使用本项目的两端程序。每部手机独立建立 TLS 连接。被授权的手机可以操作电脑，请勿公开二维码或控制台链接。无需注册，程序不记录文字历史或保存媒体文件。

- 配对格式为 `mobileinput://IPv4:port/token#pin`，码有效期 5 分钟，一次使用后轮换。手机检查服务器证书的 SHA-256 指纹。电脑控制页面仅在回环地址提供。
- 帧头为 1 字节类型和 4 字节大端长度。T 为 UTF-8 命令，J 为相机 JPEG，A 为大端播放时刻（Unix 毫秒）和 48 kHz 双声道有符号 16 位小端 PCM。移动端不接收远程脚本。
- 模式切换、暂停、断线与按键超时均释放输入。多个设备使用同一键时按接入设备合并状态。相机只保留最新画面，慢速音频接收端会丢掉过时数据。

## 构建与测试

项目包含 Go 桌面端、内嵌的离线网页资源和 Android Java 客户端。构建需要 PowerShell 7、Go 1.24.6 或更高版本、JDK 17 或 19、Android SDK Platform 34、Build Tools 34.0.0 和 Python 3.10+。配置 ANDROID_HOME、JAVA_HOME，确保 Go 在 PATH 或 .tools/go 下。首次构建需要下载 Go 模块和通过摘要校验的 ZXing 3.5.3。

```powershell
./build.ps1
```

`dist` 包含三端独立程序和合并压缩包，`downloads` 仅包含发布文件与校验清单。首次构建在 .tools 中生成 mobileinput.p12 和 mobileinput.pass。请私下备份两者，后续更新同包名的 APK 时需要相同签名。请勿提交签名材料。

- 桌面单测和静态检查可在 desktop 中执行 `go test ./...` 与 `go vet ./...`。Windows 上额外设置 TEST_NATIVE=1 可在测试自建的临时编辑框里检查中文和表情上屏。
- 构建 APK 后设置 TEST_JDK 为 JDK 根目录，在 desktop 中执行 `go test -count=1 -run TestAndroid -v`。测试从配对图读取二维码，使用实际编译的 Android Link 类进行 TLS 联调，并使用模拟输入端。
- 界面测试在已安装 Edge 的 Windows 上运行。使用 Python 安装 playwright、qrcode、Pillow，在 desktop 中执行 `go build -o ../.tools/host.exe .`，然后在项目根目录执行 `python tests/ui.py`。测试使用模拟的手机原生接口，不要求连接手机。生成的配对测试文件保存在 .tools，公开图片只用演示二维码。
- 运行发布包测试时设置 TEST_JDK 并执行 `python tests/release_smoke.py`。脚本启动发布版 EXE，使用两个 Java 客户端扫描窗口中实际渲染的二维码，验证左右声道指令、PCM 分发、传感器读数、JPEG 预览与退出。音频和视频输入为测试数据。

本项目原创代码采用 MIT 许可证。
