# SBBS · 静态博客工作台

Windows 桌面端博客工具。选中本地 Markdown 文章，预览 Hugo 站点，确认后发布到 GitHub Pages。

**[查看五个界面和交互设计](docs/UI-UX.md)　·　[下载 Windows 版本](https://github.com/joyongzhu/static-blog-build-system/releases)　·　[产品需求](docs/PRD.md)　·　[路线图](docs/ROADMAP.md)**

![文章管理：按文章或路径搜索、筛选和勾选，右上角统一构建、预览和发布](docs/ui/library.png)

| 编辑 Markdown 并实时预览 | 切换博客主题 |
| --- | --- |
| ![分屏编辑](docs/ui/editor.png) | ![网站外观](docs/ui/themes.png) |

截图来自实际 Vue 前端，使用示例目录和虚构文章，未连接个人笔记或真实发布仓库。

## 开始使用

1. 登录具有本仓库访问权限的 GitHub 账号，在 Releases 的 Assets 中选择 **0.2.0 的 win-x64.zip**，完整解压后运行 SBBS.exe。也可以只下载 win-x64.exe。程序未签名，需要 Windows 10/11 x64 及 Microsoft Edge WebView2 Runtime。无需安装 Go、Node 或 .NET。首次启动将内置的 Hugo Extended 0.147.9 校验并解压到应用数据目录。
2. 选择 ZIP 内的 sample 文件夹。勾选「开始.md」和「随笔/散步.md」。新文件默认不勾选。草稿不能加入正式站点。
3. 点击标题进入编辑器。Ctrl+S 将写回源文件。通过行末菜单用 Windows 默认应用打开，或在资源管理器定位。外部编辑后点击搜索框旁的刷新按钮重新扫描。
4. 在「网站外观」切换松间或夜航。点击「本地预览」启动仅监听 127.0.0.1 的只读服务。修改后重新预览，或点击「停止预览」。编辑器的快速分屏仅显示 Markdown 排版，最终样式和本地图片请看「网站预览」。
5. 「构建网站」生成独立的 public 目录。点击「打开构建目录」复制全部静态产物即可导出。使用 HTTP 预览，直接双击 HTML 无法正确解析部分根路径。

## 发布自己的博客

- 另装 Git for Windows，确保 git 位于 PATH，使用 Git Credential Manager 登录。在「发布设置」输入自己的博客仓库，首次使用需有写权限且尚无 gh-pages 分支。请勿填入令牌。选择专用网站仓库，避免与软件源码混用。
- `alice/alice.github.io` 对应用户主页，`alice/blog` 对应 `https://alice.github.io/blog/`。填写后重新预览，核对路径和文章清单。
- 「发布网站」会重新构建，确认后只推送本次静态文件到 gh-pages。附件、元数据、站外资源和正文可能包含个人信息，请自行核对。未选择的旧文章会下线，Git 历史和网络缓存仍可能保留旧内容。
- 首次推送后，在目标仓库 Settings → Pages 中选择 Deploy from a branch → gh-pages → / (root)。客户端只报告 Git 同步状态，实际部署结果以 GitHub 为准。
- 上次提交与远程不一致时自动停止。不要删除 receipts，也不要让其他客户端改写此分支。当前不支持自动接管、自定义域名文件保留和回滚。

## 内容、数据与迁移

- Go 版沿用 `%LOCALAPPDATA%\SBBS` 的 project.json、receipts 和以相对路径生成的文章 URL。首次升级前建议备份配置。旧 WPF 版可在 [v0.1.0](https://github.com/joyongzhu/static-blog-build-system/releases/tag/v0.1.0) 获取。
- 当前只保存最近一个目录。勾选会自动保存。切换目录会清空勾选与发布目标。修改标题、仓库和主题后请保存设置。正常构建快照保存在 builds 下，确认无需保留后可退出程序并手动清理。异常退出可能留下草稿快照。
- 使用可信的 UTF-8 Markdown 目录。识别 YAML 的 title、draft 和 private。草稿或私密标记存在且不为 false 时不可发布。其他隐私语法不会自动生效。按 YAML 标题、开头一级标题和文件名顺序取标题，移动或重命名会改变网址。
- 使用相对路径引用已选择的 .md 和根目录内的 PNG、JPEG、WebP、GIF、AVIF、PDF，空格可写作 %20。隐藏路径、符号链接及越界资源受限。缺失引用会中断构建。外链不检查可用性。
- 暂不支持原始 HTML、Wiki 链接、公式、Mermaid、Hexo 或第三方主题。Goldmark 与旧解析器在少数语法上存在差异，迁移后请先预览。

## 开发与验证

后端使用 Go 1.26、Wails v2、Goldmark、net/http 和 Git CLI。Vue 3 + TypeScript + CodeMirror 6 界面通过 Wails 调用本地方法。前端不持有 Git 凭据，管理功能不监听网络端口。

安装 Go 1.26、Node.js 24、Python 3.10+ 和 Git。将 Hugo Extended 0.147.9 加入 PATH 后在仓库根目录运行：

```sh
go test ./internal/blog
npm ci --prefix frontend
npm run build --prefix frontend
python package.py
```

打包脚本下载并校验官方 Windows Hugo 压缩包，也接受第一个参数传入已下载的 ZIP。Go 通过 embed 打包前端和 Hugo。产物在 artifacts 下，PowerShell 可用 `Get-FileHash 文件路径 -Algorithm SHA256` 与 SHA256SUMS.txt 核对。

- `main_windows.go` 负责 Windows 窗口、文件对话框、原生发布确认及应用生命周期。
- `internal/blog` 负责扫描、编辑、配置、文章转换、Hugo、预览和 Git，测试使用临时仓库，无需联系 GitHub。
- `frontend/src` 包含桌面界面，[截图生成与测试说明](docs/UI-UX.md#界面验证)。
- `.github/workflows/windows.yml` 在 Windows 上验证 UI、两种包的启动及真实构建。维护者更新 frontend/package.json 中版本后，推送匹配的 v 标签会重新验证并发布带校验和的 Release。
