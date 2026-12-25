# SBBS · 静态博客工作台 0.1.0

Windows 10/11 x64 便携试用版。使用 Hugo Extended 0.147.9 和两套内置主题，将勾选的 Markdown 及其引用资源生成静态网站。原文始终留在自己的目录。

## 获取程序

登录有仓库访问权限的 GitHub 账号，进入 [Releases](https://github.com/joyongzhu/static-blog-build-system/releases) 并展开 Assets。

- 推荐下载名称以 win-x64.zip 结尾的便携版，包含示例、说明和依赖。
- 也可直接运行以 win-x64.exe 结尾的单文件版。它在首次运行时解包，需自行选择笔记目录。
- GitHub 生成的 Source code 压缩包供开发使用。可用 PowerShell 的 `Get-FileHash 文件路径 -Algorithm SHA256` 与 SHA256SUMS.txt 对照核验程序文件。

[产品需求](docs/PRD.md) · [开发路线图](docs/ROADMAP.md) · [Windows 自动化检查](https://github.com/joyongzhu/static-blog-build-system/actions)

## 五分钟试用

1. 把整个 ZIP 解压到可写目录，进入 SBBS，双击 SBBS.exe。请保留同目录的 DLL、子目录和 hugo.exe。包内有 .NET 10 运行时，无需安装开发工具。试用包未做代码签名。
2. 选择文件夹，指向随包提供的 sample。勾选「开始.md」和「随笔/散步.md」，不要勾选草稿。设置网站标题，暂时留空 GitHub 仓库。
3. 点击「本地预览」，在默认浏览器检查首页、两篇文章及互链。切换到「夜航」再预览，对比深色卡片和「松间」列表。预览只监听 127.0.0.1 的随机端口，重新预览会替换上次服务。可点击「停止预览」。
4. 双击文件名，直接编辑 Markdown。点击「浏览器预览当前内容」可查看未保存的内容，Ctrl+S 写回原文。若外部已改动，软件会拒绝覆盖。请复制自己的修改后重新打开并合并。也可在 Windows 设置中将 .md 默认应用设为 Typora 或 VS Code，再用「用默认应用打开」。
5. 切换到自己的笔记目录，手动勾选要发布的文章。筛选只影响显示，隐藏的勾选依然有效。新增或移动文件后需「重新扫描」。构建和预览每次重新读取磁盘。点击「构建网站」后用「打开上次构建」找到 public，复制其全部内容即可导出。请用 HTTP 预览，直接打开 index.html 无法解析站点根路径。

## 公开发布

- 额外安装 Git for Windows（含 Git Credential Manager），确保 git 在 PATH 中。重启 SBBS。准备一个自己有写权限、尚无 gh-pages 分支的 GitHub 仓库，建议使用空的公开测试仓库。首次访问可按 Git 的登录提示授权。不要在仓库框输入网址、密码或令牌。
- 用户主页填 alice/alice.github.io，对应 https://alice.github.io/ 。项目网站填 alice/blog，对应 https://alice.github.io/blog/ 。填写后重新预览，确保使用正确的子路径。
- 点击「发布到 GitHub」会重新构建，再请求确认。只推送本次静态产物和 .nojekyll，不上传原始笔记目录或项目设置。请自行核查文章正文、图片、PDF、外链和文件元数据是否适合公开。远程图片可能向第三方发出请求。
- 首次推送后，在仓库 Settings → Pages → Build and deployment 选择 Deploy from a branch → gh-pages → / (root)，保存。等待 GitHub 部署并自行检查实际网址。客户端只报告 Git 同步结果。
- 后续更新只允许在本机记录的上一次提交上继续。没有本地记录、远程分支被修改或删除时会停止，不能自动接管其他站点。请保留 receipts 目录。若遇到分支冲突，先检查 Git 历史，必要时换新仓库。没有强推、自动建仓、自动配置 Pages 或线上回滚。请勿对接带自定义域名等额外文件的站点。
- 已取消勾选的文章在下次发布时下线。Git 历史和网络缓存仍可能保留旧版本。请勿上传秘密。

## 格式与边界

- 使用可信的 UTF-8 .md 文件夹。跳过隐藏路径、系统文件和符号链接。仅显式保存编辑会写入原文。编辑器是纯文本编辑器，预览在外部浏览器中打开。建议备份笔记后试用。
- 支持 YAML 头部的 title、draft、private。草稿或私密标记存在且值不为 false 时阻止整次正式构建，可单独在编辑器中预览。其他字段、TOML 头部和第三方私密语法不会用作隐私判定。未勾选的文件不会自动加入。
- 标题依次取 YAML 标题、开头的一级标题和文件名。URL 按相对路径生成，重命名或移动会改变地址。暂不支持自动重定向。
- 使用标准相对链接，路径大小写需与磁盘一致。支持引用已勾选的 .md、PNG、JPEG、WebP、GIF、AVIF、PDF。请将附件放在所选根目录内，空格可写成 %20。缺失链接、未勾选的文章目标及不支持的本地附件会阻止构建。外部链接不检查可用性。
- Markdig 处理 Markdown 和表格，禁用原始 HTML；Hugo 负责模板和站点生成。暂不解析 Wiki 链接、Mermaid、数学公式或第三方主题。仅支持 Hugo，Hexo 尚未实现。
- 当前仅记住最近一个目录和配置。设置、发布记录、独立构建快照在 %LOCALAPPDATA%\SBBS 下。成功的普通构建保留之前的输出，编辑预览停止时清理临时站点。异常退出可能留下草稿。退出程序并导出所需文件后，可手动清理 builds 目录。不要在该目录里存放笔记。

## 开发和测试

使用 .NET 10 SDK、Git、Hugo Extended 0.147.9，在仓库根目录执行：

    dotnet build SBBS.slnx
    dotnet run --project Checks
    dotnet run --project Desktop

Checks 可在 Linux 或 Windows 运行，也可通过 dotnet run --project Checks -- <Hugo绝对路径> 指定程序。测试使用临时笔记、真实本地 HTTP 请求和临时裸 Git 仓库，不会发布到外网。Desktop 仅可在 Windows 运行，优先选择程序目录中的 hugo.exe，否则通过 PATH 查找。

打包使用 Python 3.10+ 和 .NET 10 SDK：

    python package.py

脚本下载并校验官方 Hugo Windows 压缩包，或通过第一个参数指定已下载的同版 ZIP。输出位于 artifacts 目录，包含便携 ZIP、独立 EXE 和 SHA256SUMS.txt。

## 维护者发布流程

推送到 main 或打开拉取请求会触发 Windows 构建、真实 Hugo 与本地 Git 集成检查、两个版本的窗口启动检查。新版本先更新 Directory.Build.props 中的 Version、说明和测试，通过后推送与版本一致的 v 标签（例如 v0.1.0）。标签工作流会重新验证两个包，核对校验和并创建 GitHub Release。只有发布任务需要仓库内容写权限。

- Core/Project.cs 管理目录扫描、设置和编辑冲突。
- Core/Article.cs、Hugo.cs、Templates 负责内容转换及生成器实现。
- Core/Preview.cs 通过 Kestrel 提供只读静态预览。
- Core/Pages.cs 通过 Git CLI 发布，使用系统 Git 身份验证。
- Desktop 为 WPF 客户端，Checks 为集成验证程序。
