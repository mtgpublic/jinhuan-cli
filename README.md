# 尽欢 CLI

在终端里看尽欢群聊、回复消息和收发图片。独立社区客户端，默认站点为 `https://52dmeme.com`。

**[下载 Windows x64 免安装版](https://github.com/radish40/jinhuan-cli/releases/latest/download/jinhuan-windows-amd64.exe)** · [所有平台与 SHA256 校验文件](https://github.com/radish40/jinhuan-cli/releases/latest)

![终端离线演示画面，群聊列表、消息流和彩色图片](assets/preview.png)

## 第一次用

Windows 用户直接运行下载的 exe。推荐使用 Windows Terminal，窗口放大到 100 列、32 行以上可以同时看见群聊列表和消息流。程序未签名。请核对下载来源和发布页校验值。

| 启动菜单 | 用法 |
| --- | --- |
| 1 登录名和密码 | 使用在尽欢设置过的登录名和密码。密码输入时显示星号，聊天过程无需浏览器。 |
| 2 离线体验 | 先看终端效果。消息和图片只在当前程序中显示，不访问网站。 |
| 3 独立网页登录 | 在新开的临时窗口里自行完成网站登录。使用系统已有的 Chrome、Chromium 或 Windows Edge。登录后窗口可最小化，聊天时请保持开启。 |

程序不读取日常浏览器的 Cookie。密码登录的会话只在内存中使用，独立网页登录使用新的临时浏览器目录。每次重新启动都要重新登录。退出程序会丢弃客户端会话，服务端会话按网站规则过期。

## 看图和发图

消息流自动显示彩色缩略图。按 **F2** 或 **Ctrl+G** 放大当前或最近一张图，按左右方向键切换同一条消息中的图片。按 **O** 用系统看图程序或独立窗口打开原图。按 **Esc** 返回。请求失败自动重试一次，也可在看图界面按 **R** 重试。

终端通过真彩色半块字符绘制图片，清晰度受终端行列数影响。放大窗口、调小字号可以看见更多细节。动图只预览静态帧，视频只显示封面。已过期或设置了模糊的附件不会自动展示。密码登录时打开原图会写入临时目录，程序正常退出时尝试清理。

按 **Ctrl+U** 填入 `/img `，在后面粘贴本地图片路径，按 Enter 发送。路径可以带空格和引号。支持 PNG、JPEG、GIF 和静态 WebP，单张最多 20 MB、5000 万像素。

    /img "C:\Users\Me\Pictures\夕阳.png"

## 键盘操作

| 按键 | 操作 |
| --- | --- |
| Tab | 选择群聊，用上下键选择，Enter 进入 |
| ↑ / ↓ | 选择消息，到最早一条再按 ↑ 加载更早的消息 |
| PgUp / PgDn | 滚动长消息 |
| Ctrl+R | 回复选中消息 |
| Enter | 发送当前输入 |
| Esc | 取消回复或回到最新消息 |
| F1 | 查看帮助 |
| Ctrl+C | 退出 |

切换群聊会保留本次运行的文字草稿。实时群通过 WebSocket 接收通知并拉取增量，断开后改为轮询并尝试重连。群列表和未读数是登录时的快照，本版不会主动更新已读位置。发送失败会保留输入，请先核对是否送达。

## macOS 和 Linux

从发布页选择系统对应的文件。Apple 芯片和 ARM64 用 arm64，Intel / AMD 的 64 位处理器用 amd64。用终端进入下载目录，例如 Apple 芯片 Mac 可运行

```sh
chmod +x jinhuan-darwin-arm64
./jinhuan-darwin-arm64
```

macOS 包未经公证。可选命令行参数为 `demo`、`login`、`web` 和 `--version`。只有在自建站点测试时才需要设置环境变量 `JINHUAN_URL`，它会改变登录凭据和消息的发送目标，请仅使用信任的 HTTPS 站点或本机服务。

## 从源码构建

预编译程序无需安装 Go。从源码构建使用 go.mod 指定的 Go 工具链。

```sh
go test ./...
go vet ./...
go build -o jinhuan .
./jinhuan demo
```

Linux 上执行 `./build.sh` 可生成六个单文件版本和校验值。默认测试使用离线数据和本地 HTTP 模拟服务。两个可选集成测试只接受本机临时站点，在测试群 8 写入图文和回复。设置 `JH_TEST_NATIVE_SITE` 测试本机密码登录，设置 `JH_TEST_LOCAL_SITE` 测试预置测试用户的独立浏览器窗口。

第三方依赖许可见 [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt)。
