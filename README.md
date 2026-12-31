# 时记 · Shiji

时记是一款 Linux 桌面待办清单。输入「10 分钟后喝水」并按回车，就能看到逐秒更新的倒计时。关闭主窗口后，时记继续在后台提醒。任务和设置保存在本机，无需注册账号。

[下载安装包（Ubuntu x86-64）](https://github.com/EJCrystal/shiji/releases/latest/download/shiji-linux-amd64.deb) · [免安装压缩包](https://github.com/EJCrystal/shiji/releases/latest/download/shiji-linux-amd64.tar.gz) · [所有版本](https://github.com/EJCrystal/shiji/releases)

![时记主窗口、悬浮清单和到时提醒的示例截图](docs/preview.png)

## 安装与启动

### Ubuntu 24.04 和 26.04 桌面版

在 Intel 或 AMD 的 64 位电脑上下载 `shiji-linux-amd64.deb`，在下载目录打开终端，运行以下命令。

```bash
sudo apt install ./shiji-linux-amd64.deb
```

安装后，从应用菜单搜索「时记」或运行 `shiji`。右键点击应用图标可以新建待办。升级前请从托盘退出时记，再安装新版。卸载可运行 `sudo apt remove shiji`，个人待办仍保存在用户目录中。

### 在应用内更新

打开「设置」查看当前运行的版本，点击「检查更新」查询 GitHub 上的最新正式版。发现新版后，点击「立即更新」，时记会下载对应的更新包并核对 GitHub 提供的 SHA-256 校验值。更新完成后点击「重启时记」切换到新版。

Ubuntu x86-64 安装版会通过系统授权窗口调用 APT 升级。免安装版会替换原目录中的可执行文件，需要该目录的写入权限。也可点击「发布页」手动下载。

### 免安装运行

解压 `shiji-linux-amd64.tar.gz`，进入 `shiji` 目录，运行 `./shiji`。界面资源已嵌入可执行文件。若缺少运行库或中文字体，可在 Ubuntu 上运行以下命令。

```bash
sudo apt install libgtk-3-0t64 libwebkit2gtk-4.1-0 libayatana-appindicator3-1 libnotify4 fonts-noto-cjk
```

提示音优先使用 `canberra-gtk-play`，失败后尝试用 `paplay` 播放系统声音。需要声音时可安装以下软件包。

```bash
sudo apt install gnome-session-canberra pulseaudio-utils sound-theme-freedesktop
```

在「设置」中可以启用登录时后台启动、调整悬浮窗置顶和不透明度。免安装版还可以手动添加应用菜单快捷方式。快捷方式和自启动项使用绝对路径，移动程序或改用安装版后请重新设置。系统托盘的显示取决于桌面环境对 AppIndicator 的支持。

## 添加待办

在快速输入框或「新建待办」的标题栏里，可以把提醒时间写在开头，也可以在事项后描述还剩几天到期、需要提前多久提醒。保存前可以预览提醒时间。未识别的内容会完整保留为普通待办。

| 输入示例 | 提醒规则 |
| --- | --- |
| `30秒后关火` | 从保存时开始倒计时 30 秒 |
| `1个半小时后取快递` | 从保存时开始倒计时 90 分钟 |
| `明天八点十五出发` | 明天 08:15 |
| `每周五下午四点一刻整理工位` | 每周五 16:15 |
| `工作日09:00早会` | 工作日 09:00，跳过放假日，周末补班照常提醒 |
| `每天9点打卡，跳过法定节假日` | 放假日跳过，普通周末照常提醒 |
| `每周五下午三点交周报，节假日除外` | 周五遇假期跳过该次，下一次仍在周五 |
| `每隔45分钟休息` | 每 45 分钟重复 |
| `出口代理还剩下14天到期，提前1天提醒我` | 含今天共 14 天，在到期前一天提醒 |
| `出口代理还剩下14天到期，提前5h提醒我` | 含今天的第 14 天，按保存时刻往前推 5 小时 |
| `域名14天后到期，提前1d提醒我` | 从明天数 14 天，在到期前一天提醒 |

例如，在 2026 年 12 月 31 日 15:00 保存上表中的出口代理提醒，时记按 2027 年 1 月 13 日 15:00 计算到期时间。「提前1天」会在 1 月 12 日 15:00 提醒，「提前5h」会在 1 月 13 日 10:00 提醒。

提前量可以写成 `1天`、`1d`、`1天/1d`、`5小时`、`半小时`、`30min`，也可以组合成 `1天5小时` 或 `1h30m`。

点击计时器可选 5、15、30 或 60 分钟，也可自定义时分秒或指定日期和时间。在「详细设置」中可填写备注、清单、优先级和重复规则。支持每小时、每天、工作日、每周和自定义分钟间隔。搜索会匹配当前视图中的标题、备注和清单名称。

| 快捷键 | 操作 |
| --- | --- |
| Ctrl+N | 新建待办 |
| Ctrl+F | 搜索当前清单 |
| Ctrl+Enter | 保存编辑 |
| Ctrl+W | 隐藏当前主窗口或悬浮窗 |
| Esc | 收起菜单、取消编辑或结束搜索。在提醒弹窗中忽略本次提醒 |

### 节假日与调休

在「详细设置」中选择「工作日」即可按中国大陆放假及调休安排提醒。已有的工作日待办也适用。选择「每天」或「每周」时，可勾选「跳过法定节假日」。跳过范围包含国务院公布的整个放假时段。一次性到期提醒按原定时间触发。

时记按设备本地日期查询内置日历，离线可用。当前覆盖 2026 和 2027 年。其他年份按周一至周五计算工作日，待更新年度日历后才能识别放假和补班日期。[2026 年安排](https://www.gov.cn/zhengce/content/202511/content_7047090.htm) · [2027 年安排](https://www.gov.cn/zhengce/content/202611/content_7085101.htm)

### 优先使用 AI 解析

打开「设置 → 配置 AI」，填写兼容 OpenAI Chat Completions 的接口地址、模型名称和服务所需的 API 密钥，开启「优先使用 AI 解析」并保存。接口地址可填 `https://api.openai.com/v1` 或完整的 `/chat/completions` 地址。使用免密的本地服务时，密钥可留空。

快速输入框和「新建待办」的标题栏只在本机预览提醒时间。启用 AI 后，点击「添加」「添加待办」或用回车、Ctrl+Enter 提交新待办时，时记才会发送标题，优先使用 AI 的解析结果。服务出错、超过 15 秒未响应或未识别出提醒时间时，时记自动尝试本地规则。已手动设置提醒、编辑已有待办或关闭 AI 时，全部在本机处理。

时记向所选服务发送当前标题和本地时间，备注与其他待办仅保存在本机。发送前，时记会尝试用占位符替换 `主机:端口:用户名:密码` 格式的代理信息和常见密钥，并在本机还原。AI 设置和密钥以明文单独存放在 `$XDG_CONFIG_HOME/shiji/ai.json`（默认 `~/.config/shiji/ai.json`），文件权限为 `0600`。更换接口地址后需按新服务的要求填写密钥。

## 处理提醒

到时会弹出提醒窗口。系统通知和声音可以分别关闭。多条提醒同时到期时，弹窗逐条处理。

- **稍后提醒**可延后 5、10 或 30 分钟。后续重复提醒仍沿用原计划。
- **忽略本次**或关闭提醒弹窗会保留一次性待办。重复待办会跳到下一个计划时间。
- **标记完成**会把本次记录归入已完成，并为重复待办生成下一条。恢复旧记录只恢复这一次，后续计划仍由新记录负责。可以为恢复的记录另设重复规则。
- **退出时记**会停止后台提醒。重新启动或电脑从睡眠中恢复后，已到期且尚未处理的提醒会再次出现。重复任务跳过已经错过的间隔。

## 命令行

再次启动会把打开窗口的请求转交给现有进程。托盘不可见时也可以运行 `./shiji` 重新打开主窗口。

```text
./shiji               打开主窗口
./shiji --add         打开新建待办窗口
./shiji --widget      显示悬浮清单
./shiji --background  后台启动，沿用悬浮窗设置
./shiji --version     显示版本
./shiji --help        显示帮助
```

## 本地数据与恢复

任务存放在 `$XDG_DATA_HOME/shiji/tasks.json`，默认路径为 `~/.local/share/shiji/tasks.json`。同目录的 `tasks.json.bak` 保存上一次写入的快照。主文件损坏且备份可用时，时记保留一份 `tasks.json.damaged-*` 并恢复备份。此时最近一次变更可能丢失。若两份文件均无法读取，应用会停止启动并保留原文件。

迁移到另一台电脑前请从托盘或主窗口退出时记，再复制数据文件和备份。快捷方式与自启动项可在新电脑上重新创建。

## 项目结构

| 目录 | 职责 |
| --- | --- |
| `cmd/shiji` | 命令行入口、参数解析和版本显示 |
| `internal/ai` | AI 解析请求、标题脱敏和返回结果校验 |
| `internal/app` | 启动流程、窗口状态、消息分发和到期提醒 |
| `internal/todo` | 任务校验、重复计划、增删改查、设置和 JSON 备份恢复 |
| `internal/update` | GitHub 正式版检查、更新包校验和安装 |
| `internal/workcalendar` | 提醒调度和输入预览共用的放假、补班日历 |
| `internal/desktop` | GTK、WebKitGTK、托盘、系统通知和声音，集中管理 CGO 调用 |
| `internal/instance` | 单实例锁和 Unix 套接字请求转发 |
| `internal/xdg` | 用户目录、应用菜单和登录自启动 |
| `internal/atomicfile` | 以临时文件和原子替换写入本地数据 |
| `ui` | 组装内嵌页面，按窗口加载 `scripts/` 和 `styles/` 下的资源 |
| `tests` | JavaScript、隔离桌面与安装包测试，Go 单元测试随包存放 |
| `packaging` | Debian 包元数据、桌面入口和打包脚本 |
| `.github/workflows` | 自动构建、安装验证和发布 |

## 开发与验证

源码构建需要 Go 1.22 或更高版本、Make、C 编译器和上文列出的运行库。桌面程序使用 CGO，直接链接 GTK 3、WebKitGTK 4.1、Ayatana AppIndicator 和 libnotify 的运行库。运行完整测试和构建安装包还需以下工具。

```bash
sudo apt install build-essential nodejs dpkg-dev desktop-file-utils python3-gi python3-xlib \
  gir1.2-atspi-2.0 at-spi2-core xvfb xauth dbus-daemon xclip
```

```bash
make all           # 从 ./cmd/shiji 构建 ./shiji
make vet           # Go 静态检查和 C 语法检查
make test          # Go 竞态检测、中文时间解析、倒计时和列表筛选
make test-desktop  # 隔离桌面、托盘、弹窗、系统通知和声音调用
make deb           # 生成 dist/shiji_<版本>_<架构>.deb
make test-package  # 构建并检查软件包元数据、依赖、图标和菜单入口
make archives      # 生成免安装运行包和源码包
make package       # 在 dist/ 下生成上述三份文件
```

桌面测试使用临时用户目录、独立 X 显示和 D-Bus 会话，模拟通知服务和声音播放器。测试不会修改日常待办，也不会向当前桌面发送通知或播放声音。

## GitHub 自动构建与发布

每次推送到 `main`、提交拉取请求或手动运行 [Linux packages](https://github.com/EJCrystal/shiji/actions/workflows/linux.yml) 时，GitHub Actions 都会在 Ubuntu 24.04 上构建 amd64 软件包，运行测试并实际安装和卸载。成功后可在运行页面的 **Artifacts** 中下载 `shiji-linux-amd64`，保留 14 天。

发布正式版时，先把 [VERSION](VERSION) 更新为新版本号（如 `1.0.1`），提交到 `main` 并确认构建通过。在同一提交上推送对应标签。

```bash
git tag "v$(cat VERSION)"
git push origin "v$(cat VERSION)"
```

标签和版本文件一致且测试通过后，工作流会创建 [GitHub Release](https://github.com/EJCrystal/shiji/releases/latest)，附上安装包、免安装压缩包和 `SHA256SUMS`。下载这三个文件后，在同一目录执行 `sha256sum --check SHA256SUMS` 即可校验。

## 许可

时记采用 [MIT 许可证](LICENSE)。
