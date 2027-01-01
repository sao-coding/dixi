[English](README.md) · [繁體中文](README.zh-TW.md) · **简体中文**

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/hero-zh-Hans-dark.png">
  <img src="docs/images/hero-zh-Hans-light.png" alt="歪头眨眼的 Dixi 标志，旁边是程序的“说话习惯”页面">
</picture>

# Dixi

Dixi 读取你自己的聊天记录，算出你实际是怎么说话的，生成一份 `SKILL.md`，让 AI 用你的语气写东西。

它是 Windows 和 Linux 上的桌面程序。聊天记录的读取、保存和分析都在你自己的电脑上完成。向 AI 发送内容之前会先征求同意，而且只发送挑选出的材料，通过你自己安装并登录的 AI 命令行工具发出。

界面有简体中文、繁体中文和英文，分析以中文聊天为主。

**[⬇ 下载最新版](https://github.com/sao-coding/dixi/releases/latest)**：Windows 选 `windows-amd64-portable.zip`，Linux 选 `linux-amd64-portable.tar.gz`。免安装，步骤见[下载与使用](#下载与使用)。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/habits-zh-Hans-dark.png">
  <img src="docs/images/habits-zh-Hans-light.png" alt="说话习惯的“用词”标签页，比较你和别人每种习惯各有多常出现">
</picture>

## 能做什么

### 看清自己怎么说话

- **说话习惯**页分为总览、用词、节奏、变化、联系人五个标签页。
- 每条消息多长、句尾怎么收、开口第一个词、常用 emoji、怎么笑、多常连发、多久回复，每一项都和你的聊天对象对比。
- 最近才常说的词、越来越少说的词，以及打字习惯和聊天时段这几年的变化。
- 你对不同的人说话有什么不同。图表上每个点都能点开，看到原句和前后对话。
- 在“联系人”标签页看谁打字像你：哪里像、哪里不像。

### 生成你的语气文件

- Dixi 挑出真实对话，连同你的统计数据交给 AI，得到一份 `SKILL.md`。里面的规则都能对应到具体的数字或对话。
- 生成后会用 AI 没见过的对话做检验，不像就继续修改。
- 在 **AI 版的我**页面可以和它聊天、纠正它的回复。**猜猜哪句是我**是猜题：哪一句才是你真正回的。
- **成品文件**页保留每个版本，可以切换回去。
- 可以导出 `SKILL.md`、Claude 技能文件夹、能粘贴到任意聊天机器人的纯文本版，或用于微调的数据集。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/chat-zh-Hans-dark.png">
  <img src="docs/images/chat-zh-Hans-light.png" alt="和 AI 版的自己聊天，其中一条已改成你的说法，右边列出你教过它的">
</picture>

### 用你的语气代写

- 在 **AI 版的我**页面切到**代笔**。说明想写什么、要发在哪里：Threads、Instagram、Facebook、博客、Medium、README 或其他。可以附加文本文件，或粘贴公开网页的链接。
- 素材太少时会先问你两三个问题。写完会检查有没有“AI 腔”，只修改查出的句子。
- 盲测：同一个题目，通用 AI 和 Dixi 各写一篇，你选哪一篇更像自己。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/write-zh-Hans-dark.png">
  <img src="docs/images/write-zh-Hans-light.png" alt="代笔页面，动笔之前先问你几个问题">
</picture>

### 回顾

- **回顾**页：哪天话最多、最晚聊到几点、和谁聊得最多、哪些词是那段时间才开始说的。可以在**年**和**月**之间切换，月份在月历格子里选。
- 回顾可以只看某个范围：**所有对话**、某个平台、某个群聊或频道，或某段一对一。
- **保存为图片**会把正在看的那一年或那一个月做成一张长图。
- **找消息**：搜索全部消息、跳到某一天、查看完整对话。
- 你和某个人的历程：第一句话、最热闹的月份、最长多久没聊、谁更常先开口。
- 群聊和 Discord 服务器有单独的页面：谁话最多、谁最爱熬夜、谁发起的话题有人接、哪些话题没人理。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/year-zh-Hans-dark.png">
  <img src="docs/images/year-zh-Hans-light.png" alt="年度回顾页面，用日历格子标出每天发了几条">
</picture>

## 支持的聊天记录

| 来源 | 导入什么 | 说明 |
| --- | --- | --- |
| Instagram | JSON 导出文件（zip 或文件夹） | |
| Messenger | JSON 导出文件（zip 或文件夹） | 只包含端到端加密之前的消息 |
| Messenger 加密聊天 | 单独下载的 zip | |
| Discord | DiscordChatExporter 导出的 JSON | 包含对方说的话。请看下面的警告 |
| Discord | 官方数据包（`package.zip`） | 只有你自己说的话 |
| LINE | 聊天记录 `.txt`，一个聊天一个文件 | |
| 其他平台 | [`dixi-chat`](docs/format.md) 或 ChatLab 文件 | 微信、QQ 等先用其他工具转换再导入 |

把文件或文件夹拖进窗口即可。Dixi 也会在“下载”文件夹里查找能识别的导出文件。重复导入同一批文件不会产生重复消息。程序里的**怎么下载记录？**按钮提供各平台的步骤，并能直接打开相应网页。

### Instagram 和 Messenger

1. 打开 Meta 的账号中心，两者都在这里管理。
2. 进入“你的信息和权限”，再选“导出你的信息”。
3. 只勾选“消息”，格式选 **JSON**，日期范围选“所有时间”。
4. 收到准备完成的通知后下载。

### Messenger 加密聊天

需要单独下载。打开 `https://www.facebook.com/secure_storage/dyi`，点击下载，等它自动保存为 zip，期间不要关闭网页。

### Discord

**官方数据包（账号没有风险）。** 在 Discord 打开“用户设置”→“数据与隐私”→“请求你的数据”，只勾选“账号”和“消息”。最长需要等 30 天。`package.zip` 不用解压，直接导入。里面没有对方的话，所以只用来分析你的用词和消息数量，看不出你怎么回复。

**DiscordChatExporter（包含对方的话）。** [DiscordChatExporter](https://github.com/Tyrrrz/DiscordChatExporter) 不是 Discord 官方工具。**用个人账号运行它违反 Discord 的服务条款，账号可能被封禁，是否使用请自行决定。** 格式选 JSON，不要设置日期，全部导出到同一个文件夹。登录令牌（token）等同于密码，Dixi 不会向你索要。

### LINE

在手机上打开一个聊天，从菜单进入“设置”→“发送聊天记录”，把得到的 `.txt` 存到电脑上，文件名不用改。每个聊天分别操作。电脑版的“保存聊天”只会保存当时已加载的消息；LINE 的“备份聊天记录”无法读取。

## 下载与使用

Dixi 免安装，也不用注册账号。

1. 打开[最新版下载页](https://github.com/sao-coding/dixi/releases/latest)，往下滚到 **Assets**，点文件名下载：
   - Windows：`dixi-版本-windows-amd64-portable.zip`
   - Linux：`dixi-版本-linux-amd64-portable.tar.gz`
   - `SHA256SUMS` 开头的文件用来核对下载是否损坏，一般不用下载。
2. 在下载的文件上右键 →「全部解压缩」，放到桌面或 U 盘这类有写入权限的地方。不要放进 `Program Files`。
3. 运行文件夹里的 `Dixi.exe`（Windows）或 `dixi`（Linux）。
4. Windows 如果弹出蓝色的“Windows 已保护你的电脑”，点“更多信息”→“仍要运行”。这是因为程序还没有付费的代码签名，不是病毒。

Dixi 保存的所有内容（数据库、设置、语气文件、日志）都在程序旁边的 `Dixi-data` 文件夹里。换电脑时把整个文件夹带走；不用了就整个删除。AI 工具的登录状态属于那些工具本身，不会跟着文件夹走。

Dixi 在 Windows 10 上开发和测试。Linux 版还没有在真机上测试过。

## AI 后端

Dixi 本身不附带模型，也不需要 API key。它调用下面任一命令行工具，使用你自己的账号和额度：

| 工具 | 命令 | 内容发送给 |
| --- | --- | --- |
| Antigravity CLI | `agy` | Google |
| Claude Code CLI | `claude` | Anthropic |

先安装并登录其中一个，再到 Dixi 的**设置**页选择。统计、搜索消息和回顾功能不依赖它们。启动 Claude Code 时会关闭所有工具，也不读取你的 Claude 配置和插件。

## 隐私

**保留在本机的内容。** 导入、统计、搜索和回顾全部在本机完成。数据库没有加密，请像保管原始聊天导出文件一样保管 `Dixi-data`。

**什么时候向 AI 发送什么。**

- 生成语气文件时，发送你的统计数据、挑选出的对话、几段你自己讲事情的长内容，以及你纠正过的回复。发送前会先询问，也可以先查看一字不差的原文。
- 检验成品和猜题会再发送一些对话。
- 聊天和代写会发送语气文件，以及你输入和附加的内容。
- **设置**里的**聊天时参考以前的回复**会额外发送几段对话，默认关闭。

**如何过滤。**

- 从记录中挑选对话时，包含电话号码或长串数字、链接、邮箱、@账号、地址等联系方式的会被跳过；不会自动判断人名或敏感话题，不想发给 AI 的可以自己标。
- 不发送对方的名字，群成员用代号表示。你标记过的关系（朋友、家人等）会一并发送。
- 可以自行添加要屏蔽的词，发给 AI 的内容和导出的语气文件里都会替换为代号。
- 标记为私密的人完全不分析、不发送。

**拦不住的部分。** 过滤基于规则匹配，昵称和其他能认出人的细节可能漏掉。你自己输入的文字和附加的文件，只会屏蔽你指定的那些词。如果在意，请先查看预览。

**其他联网行为。** 代写时粘贴链接，Dixi 会自己读取那个公开网页。每天会去 GitHub 看一次有没有新版，只读取版本号和更新说明，不发送你的任何数据；有新版会问你要不要打开下载页。

**导出。** 导出聊天记录（`dixi-chat` 或 ChatLab）写出的是完整原文，不屏蔽也不加密。个人、群聊、服务器的分享长图默认显示真名，可以勾选**隐藏名字**；年度和月度回顾长图默认隐藏别人和群聊的名字，要显示就勾选**显示别人和群聊的名字**。

为别人生成语气文件之前，需要先征得对方同意；成品会注明是谁的语气。

## 局限

- 分析主要针对中文聊天设计，其他语言效果会差一些。
- 界面有简体中文、繁体中文和英文（默认跟随系统，可在设置里切换）。分析规则、给 AI 的提示和 SKILL.md 仍是中文。
- 至少需要 10 段可用对话才能生成语气文件；消息很少时，统计结果仅供参考。
- 不能直接导入 Telegram、WhatsApp 或 HTML 导出文件，请使用 `dixi-chat` 或 ChatLab 文件。
- 不做语音转文字，也不识别图片内容。
- 只支持 Windows 和 Linux，没有 macOS、网页版和手机版。

## 命令行版

`dixi-cli` 和主程序放在一起，使用同一个 `Dixi-data`（`--data <文件夹>` 可换一个）。执行会修改数据的命令前，请先关闭窗口。它的输出是繁体中文。

```
dixi-cli import <导出文件> --dry-run    先看里面有什么
dixi-cli import <导出文件>
dixi-cli me                             查看或指定你在各平台上是谁
dixi-cli skill --preview                查看会发送什么
dixi-cli skill --out ./out
dixi-cli help                           全部命令
```

认不出某个平台上哪个账号是你时，那个平台不会计入分析。用 `dixi-cli me <来源> <名字或编号>` 指定（例如 `dixi-cli me discord 王小明`），或在 `import`、`analyze`、`skill`、`ghost` 等命令后加 `--me <名字或编号>`。`--me` 也可以写 `来源=名字`，多个用逗号分开。指定会保存下来；只有 `import --dry-run` 是预览，不写入。

## 从源码构建

需要 Go 1.27。界面使用 [MyGo](https://github.com/egoist/mygo)，版本记录在 `go.mod` 中。

```
go test ./...
go run .                                                  设置 TONE_DATA 可换用另一个数据文件夹
go tool mygo build -platform windows/amd64,linux/amd64    产物在 build/
```

其他文档（均为繁体中文）：[聊天格式](docs/format.md)、[发布新版本](docs/release.md)。

## 字体

- Noto Sans TC（`assets/NotoSansTC.ttf`）：SIL Open Font License，见 `assets/OFL.txt`。
- `assets/emoji/DixiEmoji.ttf`（仅 Windows 版附带，用于补齐 Windows 10 显示不出的新 emoji）：图案来自 [Twemoji](https://github.com/jdecked/twemoji)（CC-BY 4.0），字体取自 [reupen/colour-fonts](https://github.com/reupen/colour-fonts) 并做过裁剪，许可见 `assets/emoji/LICENSE.txt`。

许可文件另存一份在 `resources/licenses/`，随程序一起分发。

## 许可

Dixi 采用 [GNU Affero 通用公共许可证 第 3 版](LICENSE)（AGPL-3.0）。
