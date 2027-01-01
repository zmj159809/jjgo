(() => {
  const THEMES = {
    system: {
      name: "System",
      descZh: "跟随 Windows 深浅色模式，在 JetBrains Dark / Light 之间自动切换。",
      descEn: "Follows the Windows light or dark appearance and switches between JetBrains Light and Dark.",
      bg: "#1e1f22",
      surface: "#2b2d30",
      accent: "#3574f0",
      text: "#dfe1e5",
      lanes: ["#4C9EFF", "#59C173", "#E5A93C", "#C778DD", "#45B8AC", "#F07178", "#82AAFF", "#FFCB6B"]
    },
    "liquid-glass": {
      name: "Liquid Glass Auto",
      descZh: "跟随系统深浅色切换。背景选「自动」时，优先使用 Windows 的 Mica Alt 或 Linux 桌面模糊，系统材质不可用时切换到窗口内玻璃。",
      descEn: "Follows the system appearance. Auto uses Mica Alt on Windows or desktop blur on Linux, falling back to In-Window Glass when unavailable.",
      bg: "#1c1c1e",
      surface: "#2c2c2e",
      accent: "#0068d0",
      text: "#f5f5f7",
      lanes: ["#64B5FF", "#30D158", "#FFB340", "#DA8FFF", "#64D2FF", "#FF6961", "#7D7AFF", "#FFD426"]
    },
    "liquid-glass-light": {
      name: "Liquid Glass Light",
      descZh: "浅色工具栏搭配不透明内容卡片。云母减弱壁纸颜色，毛玻璃更通透。部分 Linux 桌面需要配置模糊规则。",
      descEn: "A light toolbar with opaque content cards. Mica softens wallpaper colors. Acrylic lets more of the background through and may require a compositor rule on Linux.",
      bg: "#f5f5f7",
      surface: "#ffffff",
      accent: "#0066d4",
      text: "#1d1d1f",
      lanes: ["#0071EC", "#1E7B34", "#AD5600", "#8944AB", "#0071A4", "#D70015", "#3634A3", "#A05A00"]
    },
    "liquid-glass-dark": {
      name: "Liquid Glass Dark",
      descZh: "深色液态玻璃工具栏与分层深灰工作面，兼顾透光质感与代码阅读清晰度。",
      descEn: "Dark Liquid Glass toolbar and layered charcoal surfaces balancing translucency with code clarity.",
      bg: "#1c1c1e",
      surface: "#2c2c2e",
      accent: "#0068d0",
      text: "#f5f5f7",
      lanes: ["#64B5FF", "#30D158", "#FFB340", "#DA8FFF", "#64D2FF", "#FF6961", "#7D7AFF", "#FFD426"]
    },
    "jetbrains-dark": {
      name: "JetBrains Dark",
      descZh: "高对比的深灰工作台，适合长时间浏览 DAG、Diff 和操作历史。",
      descEn: "A high-contrast charcoal workbench tuned for long DAG, diff, and operation-history sessions.",
      bg: "#1e1f22",
      surface: "#2b2d30",
      accent: "#3574f0",
      text: "#dfe1e5",
      lanes: ["#4C9EFF", "#59C173", "#E5A93C", "#C778DD", "#45B8AC", "#F07178", "#82AAFF", "#FFCB6B"]
    },
    "jetbrains-light": {
      name: "JetBrains Light",
      descZh: "明亮的 IDE 风格配色，保留清晰的图谱泳道与状态色。",
      descEn: "A bright IDE-style palette with clear graph lanes and semantic status colors.",
      bg: "#f7f8fa",
      surface: "#ffffff",
      accent: "#3574f0",
      text: "#1e2025",
      lanes: ["#2864D8", "#258540", "#B86B00", "#8B3FC4", "#0D8A7E", "#C73848", "#3B5BDB", "#9C6F19"]
    },
    "catppuccin-mocha": {
      name: "Catppuccin Mocha",
      descZh: "柔和低对比的暖色暗主题，适合夜间阅读代码与评审记录。",
      descEn: "A soft, warm low-contrast dark theme for night-time code and review reading.",
      bg: "#1e1e2e",
      surface: "#313244",
      accent: "#89b4fa",
      text: "#cdd6f4",
      lanes: ["#89B4FA", "#A6E3A1", "#F9E2AF", "#CBA6F7", "#94E2D5", "#F38BA8", "#FAB387", "#74C7EC"]
    },
    "tokyo-night": {
      name: "Tokyo Night",
      descZh: "蓝紫色夜间调色板，强调色和 DAG 泳道都很醒目。",
      descEn: "A blue-violet night palette with vivid accents and graph lanes.",
      bg: "#1a1b26",
      surface: "#24283b",
      accent: "#7aa2f7",
      text: "#c0caf5",
      lanes: ["#7AA2F7", "#9ECE6A", "#E0AF68", "#BB9AF7", "#73DACA", "#F7768E", "#2AC3DE", "#FF9E64"]
    },
    nord: {
      name: "Nord",
      descZh: "冷静的蓝灰色极地风格，适合希望降低视觉刺激的用户。",
      descEn: "A calm blue-gray polar palette for users who prefer lower visual intensity.",
      bg: "#2e3440",
      surface: "#3b4252",
      accent: "#88c0d0",
      text: "#eceff4",
      lanes: ["#88C0D0", "#A3BE8C", "#EBCB8B", "#B48EAD", "#8FBCBB", "#BF616A", "#81A1C1", "#D08770"]
    }
  };

  const I18N = {
    zh: {
      "nav.capabilities": "功能全景",
      "nav.demos": "操作动图",
      "nav.workflows": "工作流",
      "nav.themes": "主题",
      "nav.quickstart": "构建",
      "hero.eyebrow": "Native Jujutsu desktop client · Go + MyGo",
      "hero.title.a": "把 Jujutsu 的",
      "hero.title.b": "安全变更模型",
      "hero.title.c": "变成可操作的桌面工作台",
      "hero.description": "从 DAG 与 Change ID 到工作区、书签、标签、任意版本对比、代码评审、GitHub PR 和操作时间旅行，jjgo 把分散的 jj 命令组织成清晰、可回滚的桌面流程。",
      "hero.cta.demo": "查看操作动图",
      "hero.cta.build": "构建与运行",
      "hero.cta.github": "GitHub",
      "hero.fact.1": "真实 jj CLI",
      "hero.fact.2": "6 个主视图",
      "hero.fact.3": "9 项主题预设",
      "hero.fact.4": "中 / 英双语",
      "hero.frame.caption": "真实应用截图",
      "hero.capture.note": "截图与动图均由 ui.Tester 从真实 MyGo 界面录制，不使用概念稿。",
      "hero.image.caption": "提交图、工作区、书签、标签与差异预览集中在同一工作台。",
      "current.kicker": "CURRENT BUILD",
      "current.title": "这一版真正变了什么",
      "current.description": "除了长期能力，文档同步覆盖最近加入的交互与安全边界，不再只展示早期功能。",
      "demos.kicker": "REAL UI DEMOS",
      "demos.title": "用动图理解完整操作路径",
      "demos.description": "每个演示都从当前应用构建中录制，并保留调试指针标记。点击画面可放大查看。",
      "cap.kicker": "COMPLETE FEATURE MAP",
      "cap.title": "当前全部功能，按工作流重新组织",
      "cap.description": "不再罗列零散按钮，而是按照提交图、变更整理、工作区与引用、对比、评审、GitHub、文件与诊断分组。",
      "gallery.kicker": "VIEW GALLERY",
      "gallery.title": "每个主视图都值得单独看",
      "gallery.description": "工作副本、Diff、操作时间旅行、文件编辑与冲突处理都使用同一套原生界面语言。",
      "workflow.kicker": "COMMON RECIPES",
      "workflow.title": "从日常操作直接开始",
      "workflow.description": "每个流程都保留 jj 命令预览、冲突保护和可撤销边界，适合真实仓库使用。",
      "themes.kicker": "DESKTOP APPEARANCE",
      "themes.title": "跟随系统、液态玻璃或 5 套经典配色",
      "themes.description": "Windows 和 Linux 共用五档窗口背景材质。材质、字体、字号、缩放和行高均可实时预览，取消即可还原。",
      "themes.live": "LIVE ON THIS SITE",
      "themes.opt.system": "系统跟随",
      "themes.opt.backdrop": "窗口背景材质",
      "themes.opt.fonts": "UI / Mono 独立字体",
      "themes.opt.zoom": "80%–150% 缩放",
      "themes.opt.density": "紧凑 / 标准 / 宽松",
      "shortcuts.kicker": "KEYBOARD FIRST",
      "shortcuts.title": "快捷键与命令面板",
      "shortcuts.description": "按 Ctrl+Shift+A 或 Ctrl+P 打开命令面板。macOS 上用 Cmd 代替 Ctrl、Option 代替 Alt，创建合并用 Cmd+Shift+M。",
      "shortcuts.title.table": "完整快捷键索引",
      "architecture.kicker": "NATIVE ARCHITECTURE",
      "architecture.title": "Go 逻辑、原生 GPU 界面与清晰的模块边界",
      "architecture.description": "所有仓库操作最终落到 jj CLI；UI 只持有状态与交互，不做隐式 Git 写入。应用按项目隔离刷新、后台任务和窗口状态。",
      "architecture.link": "查看完整 ARCHITECTURE.md →",
      "quickstart.kicker": "BUILD & TEST",
      "quickstart.title": "源码运行、桌面打包与无头回归测试",
      "quickstart.description": "公测支持 Linux x86-64（GTK 4.14+）、Windows x64 和 macOS 13+ Apple Silicon。便携版使用程序旁的 data/，安装版使用系统用户目录。重装前请备份旧版 ~/.local/jjgo.app/data/，新版启动时会从这里补齐缺失的配置和评审。",
      "data.kicker": "DATA & SAFETY",
      "data.title": "评审记录零工作区污染",
      "data.description": "评审数据存储在 refs/jjgo/review 的 Git 对象中，不会检出到工作区，也不会产生代码改动。",
      "data.warning": "不要在 JJ 工作副本中执行 git checkout refs/jjgo/review。",
      "footer.tagline": "原生 Jujutsu 桌面客户端",
      "action.zoom": "放大查看",
      "action.prev": "上一项",
      "action.next": "下一项",
      "action.copy": "复制",
      "action.copied": "已复制",
      "shortcuts.search": "筛选快捷键或功能，例如 Alt+4、undo、compare…"
    },
    en: {
      "nav.capabilities": "Capabilities",
      "nav.demos": "UI Demos",
      "nav.workflows": "Workflows",
      "nav.themes": "Themes",
      "nav.quickstart": "Build",
      "hero.eyebrow": "Native Jujutsu desktop client · Go + MyGo",
      "hero.title.a": "Turn Jujutsu's",
      "hero.title.b": "safe change model",
      "hero.title.c": "into an operable desktop workbench",
      "hero.description": "From the DAG and Change IDs to workspaces, bookmarks, tags, arbitrary comparisons, code review, GitHub pull requests, and operation time travel, jjgo turns scattered jj commands into clear, recoverable desktop flows.",
      "hero.cta.demo": "Explore UI demos",
      "hero.cta.build": "Build & run",
      "hero.cta.github": "GitHub",
      "hero.fact.1": "Real jj CLI",
      "hero.fact.2": "6 primary views",
      "hero.fact.3": "9 theme presets",
      "hero.fact.4": "English / 中文",
      "hero.frame.caption": "real app capture",
      "hero.capture.note": "Screenshots and demos are recorded from the real MyGo interface through ui.Tester, not concept art.",
      "hero.image.caption": "Commit graph, workspaces, bookmarks, tags, and diff preview in one workbench.",
      "current.kicker": "CURRENT BUILD",
      "current.title": "What actually changed in this build",
      "current.description": "The documentation now covers recently added interactions and safety boundaries, not just the original feature set.",
      "demos.kicker": "REAL UI DEMOS",
      "demos.title": "Understand complete flows through animation",
      "demos.description": "Every demo is captured from the current app build with a debug pointer marker. Click a frame to enlarge it.",
      "cap.kicker": "COMPLETE FEATURE MAP",
      "cap.title": "Every current feature, reorganized by workflow",
      "cap.description": "Instead of scattered buttons, features are grouped around graph navigation, change grooming, workspaces and refs, comparison, review, GitHub, files, and diagnostics.",
      "gallery.kicker": "VIEW GALLERY",
      "gallery.title": "Every primary view deserves a closer look",
      "gallery.description": "Working Copy, Diff, operation time travel, file editing, and conflict handling share one native interface language.",
      "workflow.kicker": "COMMON RECIPES",
      "workflow.title": "Start from everyday tasks",
      "workflow.description": "Each flow includes jj command previews, conflict protection, and clear undo boundaries for real repositories.",
      "themes.kicker": "DESKTOP APPEARANCE",
      "themes.title": "System, Liquid Glass, or five classic palettes",
      "themes.description": "Windows and Linux share five window backdrops. Preview changes to the backdrop, fonts, sizes, zoom and row density, or cancel to revert.",
      "themes.live": "LIVE ON THIS SITE",
      "themes.opt.system": "System aware",
      "themes.opt.backdrop": "Window backdrop",
      "themes.opt.fonts": "Independent UI / Mono fonts",
      "themes.opt.zoom": "80%–150% zoom",
      "themes.opt.density": "Compact / Comfortable / Spacious",
      "shortcuts.kicker": "KEYBOARD FIRST",
      "shortcuts.title": "Shortcuts and command palette",
      "shortcuts.description": "Press Ctrl+Shift+A or Ctrl+P to open the command palette. On macOS use Cmd for Ctrl and Option for Alt. Use Cmd+Shift+M to merge.",
      "shortcuts.title.table": "Complete shortcut index",
      "architecture.kicker": "NATIVE ARCHITECTURE",
      "architecture.title": "Go logic, native GPU UI, and clear module boundaries",
      "architecture.description": "Repository operations ultimately use the jj CLI. The UI owns interaction and state without hidden Git writes, while refreshes and background jobs stay isolated per project.",
      "architecture.link": "Read the full ARCHITECTURE.md →",
      "quickstart.kicker": "BUILD & TEST",
      "quickstart.title": "Run from source, package the desktop app, and run headless regressions",
      "quickstart.description": "The beta targets Linux x86-64 (GTK 4.14+), Windows x64 and Apple silicon Macs (macOS 13+). Portable builds use data/ beside the executable. Installed builds use system user directories. Back up ~/.local/jjgo.app/data/ before reinstalling. On launch, jjgo copies missing settings and reviews from there.",
      "data.kicker": "DATA & SAFETY",
      "data.title": "Zero-pollution review storage",
      "data.description": "Review records live as Git objects under refs/jjgo/review and are never checked out into the working copy.",
      "data.warning": "Never run git checkout refs/jjgo/review inside a JJ working copy.",
      "footer.tagline": "Native Jujutsu desktop client",
      "action.zoom": "Zoom",
      "action.prev": "Previous",
      "action.next": "Next",
      "action.copy": "Copy",
      "action.copied": "Copied",
      "shortcuts.search": "Filter shortcuts or actions, e.g. Alt+4, undo, compare…"
    }
  };

  const HOTSPOTS = [
    {
      zh: ["提交图与 Revset", "最短唯一 Change ID、当前工作区高亮、不可变/分歧标记、节点拖放与多父合并都集中在主日志视图。"],
      en: ["Graph and Revsets", "Shortest unique Change IDs, Current Workspace highlight, immutable/divergent markers, drag actions, and N-parent merges live in the main Log view."]
    },
    {
      zh: ["工作区、书签与标签", "侧边栏同步展示所有工作区；书签按 / 分层并可轻量过滤祖先链；本地与远程标签合并成单行。"],
      en: ["Workspaces, Bookmarks & Tags", "The sidebar lists all workspaces, hierarchical bookmarks perform fast ancestor filtering, and local/remote tags merge into one row."]
    },
    {
      zh: ["Diff、预览与归属", "Split / Unified Diff、Markdown/结构化文本/SVG/位图渲染、逐行 Change ID/作者/时间，以及文件历史和变更演化都在这里衔接。"],
      en: ["Diff, Preview & Attribution", "Split/Unified diffs, Markdown/structured/SVG/image renderers, per-line Change ID/author/time, file history, and change evolution connect here."]
    }
  ];

  const PROOF = [
    { value: "6", zh: "日志、工作副本、对比、操作、文件、冲突", en: "Log, Working Copy, Compare, Operations, Files, Conflict" },
    { value: "25+", zh: "变更、引用、评审与远端操作能力", en: "change, ref, review, and remote workflows" },
    { value: "0", zh: "评审记录检出到工作区的副作用", en: "working-copy side effects from review storage" },
    { value: "1", zh: "真实 jj CLI，无旁路 Git 写操作", en: "real jj CLI source of truth, no hidden Git writes" }
  ];

  const CURRENT = [
    { titleZh: "液态玻璃主题与 WindowShell 壳层", titleEn: "Liquid Glass & WindowShell", descZh: "9 项预设包含 3 套液态玻璃主题。Windows 和 Linux 共用五档材质，窗口内玻璃在两端使用相同的渐变背景。", descEn: "Three of the nine presets use Liquid Glass. Windows and Linux share five backdrops, including the same built-in gradient for In-Window Glass." },
    { titleZh: "双栏平滑 Diff 与乐观单块还原", titleEn: "Smooth Split Diff & Inline Revert", descZh: "支持未修改代码折叠/展开、词级高亮、Blame 归属开关与 >> 单块还原（原地乐观更新 + FIFO jj restore 即时写入 op_log，支持逐块 Ctrl+Z 撤销与确认开关）。", descEn: "Adds unchanged-code folding, word-level highlights, Blame toggle, and >> chunk revert with optimistic UI updates, FIFO jj restore ops synced immediately to op_log for Ctrl+Z undo, and a confirm preference." },
    { titleZh: "日志只读 Diff 与工作副本跳转", titleEn: "Read-Only Log Diff & WC Jump", descZh: "日志视图差异改为只读并显示徽章；浏览 @ 时可一键跳转到工作副本操作并复用已加载 Diff。", descEn: "Log diffs stay read-only with a badge; viewing @ offers a one-click jump to Working Copy while reusing the loaded diff." },
    { titleZh: "双侧行级选择与三态文件树", titleEn: "Dual-Side Line Select & Tri-State Tree", descZh: "双栏 Diff 支持双侧逐行勾选并与左侧三态文件树双向同步，支持整文件与部分选中行混合提交。", descEn: "Split Diff supports dual-side line selection synced with a tri-state WC tree, enabling mixed full-file and partial-line commits." },
    { titleZh: "对比筛选、重命名历史与 fix/revert", titleEn: "Compare Filters, History & fix/revert", descZh: "对比视图支持路径/状态筛选；文件历史沿 R/C 追踪并分页；日志右键新增带命令预览的 jj fix 与 jj revert。", descEn: "Compare adds path/status filters; file history follows R/C renames with paging; Log adds previewed jj fix and jj revert actions." },
    { titleZh: "分栏持久化与按需操作历史", titleEn: "Split Persistence & Lazy Op Log", descZh: "9 个分栏比例按仓库防抖异步持久化；非操作视图跳过初始 op log，diff summary/stat 并发读取并缓存视图派生数据。", descEn: "Nine split ratios persist per repo asynchronously; op log loads lazily, diff summary/stat run concurrently, and view caches cut rebuild work." },
    { titleZh: "签名自更新与国内镜像测速", titleEn: "Signed Self-Updates & Mirror Probing", descZh: "公测版可升级到更新的预发布版或稳定版，稳定版只接收稳定版。支持镜像测速和直连回退，更新包强制通过 Ed25519 验签。系统包请用包管理器升级。", descEn: "Beta builds discover newer prereleases and stable versions. Stable builds follow stable releases only. Updates use mirror probing, direct fallback and Ed25519 verification. Upgrade system packages with your package manager." },
    { titleZh: "AI 提交描述与命名配置", titleEn: "AI Descriptions & Named Profiles", descZh: "为 OpenAI 兼容服务或 Anthropic 保存多份命名配置，同一地址可使用不同 Key。选中配置后自动加载模型，可搜索、刷新或手填。测试连接可临时选择或输入模型，提交描述继续使用已保存的模型。生成偏好全局共享，删除配置会清除其保存的 Key。工作副本和 Describe 支持敏感内容过滤、预览与还原。", descEn: "Save named profiles for OpenAI-compatible services or Anthropic, including separate keys at the same address. Selecting a profile loads its models automatically. Search, refresh, or enter a model ID. Test Connection accepts a temporary model choice or ID and preserves the saved model for commit descriptions. Generation preferences are shared. Deleting a profile clears its saved key. Working Copy and Describe support sensitive-content filtering, preview, and revert." }
  ];

  const DEMOS = [
    {
      id: "revset",
      image: "images/demo-revset.gif",
      shortcut: "Ctrl+F · Enter",
      kindZh: "真实动图",
      kindEn: "Real Capture",
      titleZh: "即时 Revset 与搜索",
      titleEn: "Instant Revset and Search",
      summaryZh: "从完整提交图快速收敛到 root()，保留真实 jj 解析与错误反馈，不把未提交的草稿直接用于刷新。",
      summaryEn: "Narrow the full graph down to root() while preserving real jj parsing and errors, without applying an unsubmitted draft.",
      stepsZh: ["按 Ctrl+F 聚焦日志搜索框。", "输入 root() 后按 Enter 提交表达式。", "视图立即切换为真实 jj 查询结果。"],
      stepsEn: ["Press Ctrl+F to focus the Log search field.", "Type root() and press Enter.", "The graph refreshes with the real jj query result."],
      command: "jj log -r \"root()\"  |  Alt+1 · Ctrl+F"
    },
    {
      id: "views",
      image: "images/demo-views.gif",
      shortcut: "Alt+1 … Alt+5",
      kindZh: "真实动图",
      kindEn: "Real Capture",
      titleZh: "六个主视图连续切换",
      titleEn: "Move Across Six Primary Views",
      summaryZh: "日志、工作副本、任意对比、操作历史和文件树共享项目状态，切换视图不会丢弃未保存的文件草稿。",
      summaryEn: "Log, Working Copy, Compare, Operations, and Files share project state, and switching views does not discard unsaved file drafts.",
      stepsZh: ["Alt+1 返回日志图。", "Alt+2 查看工作副本和文件级操作。", "Alt+3/4/5 进入对比、操作历史和工作区文件。"],
      stepsEn: ["Alt+1 returns to the graph.", "Alt+2 opens Working Copy and file-level actions.", "Alt+3/4/5 opens Compare, Operations, and Workspace Files."],
      command: "Alt+1 / Alt+2 / Alt+3 / Alt+4 / Alt+5"
    },
    {
      id: "favorites",
      image: "images/demo-revset-favorites.gif",
      shortcut: "Saved revsets",
      kindZh: "真实动图",
      kindEn: "Real Capture",
      titleZh: "保存与复用 Revset 收藏",
      titleEn: "Save and Reuse Revset Favorites",
      summaryZh: "按仓库保存常用表达式，菜单可一键应用；管理对话框支持新增、编辑、删除并标识已应用项。",
      summaryEn: "Store frequently used expressions per repository, apply them from the menu, and manage them in a single dialog.",
      stepsZh: ["从日志工具栏打开 Saved revsets。", "选择 Manage saved revsets…。", "编辑名称与表达式，或直接应用已有收藏。"],
      stepsEn: ["Open Saved revsets from the Log toolbar.", "Choose Manage saved revsets….", "Edit names and expressions, or apply an existing favorite."],
      command: "all() · mine() · conflicts() · ::@ · 自定义表达式"
    },
    {
      id: "palette",
      image: "images/demo-command-palette.gif",
      shortcut: "Ctrl+Shift+A · Ctrl+P",
      kindZh: "真实动图",
      kindEn: "Real Capture",
      titleZh: "全局模糊命令面板",
      titleEn: "Global Fuzzy Command Palette",
      summaryZh: "搜索视图、仓库、jj 操作、书签和主题，不必记住菜单位置。",
      summaryEn: "Search views, repositories, jj actions, bookmarks, and themes without remembering menu locations.",
      stepsZh: ["按 Ctrl+Shift+A 或 Ctrl+P。", "输入 Files、undo、compare 等关键词。", "按 Enter 直接执行结果。"],
      stepsEn: ["Press Ctrl+Shift+A or Ctrl+P.", "Type keywords such as Files, undo, or compare.", "Press Enter to execute."],
      command: "Ctrl+Shift+A / Ctrl+P  |  fuzzy search + immediate action"
    },
    {
      id: "recent",
      image: "images/demo-recent-history.gif",
      shortcut: "Welcome · Recent Repositories",
      kindZh: "真实动图",
      kindEn: "Real Capture",
      titleZh: "清理最近仓库历史",
      titleEn: "Clean Recent Repository History",
      summaryZh: "删除按钮只移除最近历史记录，保留磁盘目录和仓库内容。",
      summaryEn: "The remove action deletes only the history entry and leaves the repository directory on disk untouched.",
      stepsZh: ["在欢迎页找到最近仓库列表。", "点击目标行右侧的删除图标。", "记录立即消失，其余历史与文件保持不变。"],
      stepsEn: ["Find Recent Repositories on Welcome.", "Click the trash button to the right of a row.", "The entry disappears while other history and files remain."],
      command: "history entry removed  |  repository files preserved"
    }
  ];

  const FEATURES = [
    {
      cat: "graph",
      icon: "⌁",
      titleZh: "提交图、Change ID 与 Revset",
      titleEn: "Commit Graph, Change IDs & Revsets",
      descZh: "多泳道 DAG、当前工作区高亮、最短唯一 Change ID、不可变与分歧状态，以及搜索/预设/收藏三类筛选。",
      descEn: "Multi-lane DAG, Current Workspace highlight, shortest unique Change IDs, immutable/divergent states, and search/preset/favorite filters.",
      bulletsZh: ["all()、mine()、conflicts()、::@ 预设与 diff_contains() 内容搜索", "命名保存、编辑和复用 Revset 收藏，点击或回车触发", "节点拖放执行 rebase、插入、squash、合并", "选择至少两条提交后按 Ctrl+M 创建合并，macOS 使用 Cmd+Shift+M"],
      bulletsEn: ["all(), mine(), conflicts(), ::@ presets, and diff_contains() search", "Named, editable Revset favorites applied on click or Enter", "Drag nodes for rebase, insert, squash, or merge", "Select 2+ revisions and press Ctrl+M to merge (Cmd+Shift+M on macOS)"],
      tags: ["DAG", "Revset", "Ctrl+M"]
    },
    {
      cat: "change",
      icon: "≡",
      titleZh: "工作副本与提交整理",
      titleEn: "Working Copy and Change Grooming",
      descZh: "从说明、提交、创建、编辑到拆分、压合、吸收和放弃，所有写操作都可配合评审保护与命令预览。",
      descEn: "Describe, commit, create, edit, split, squash, absorb, and abandon with review guards and command previews.",
      bulletsZh: ["describe、commit、new、edit、duplicate（支持 -o/-A/-B 目标弹窗）、fix、revert", "三态目录/文件勾选，支持整文件与部分选中行混合提交", "双栏 Diff 双侧行级选择与 >> 块级乐观还原，Alt+Up/Down 跳转差异块", "可选 AI 描述草稿（敏感过滤、私钥检查、预览与还原），不自动写入仓库", "危险操作二次确认并显示完整 jj 命令"],
      bulletsEn: ["describe, commit, new, edit, duplicate (target dialog with -o/-A/-B), fix, and revert", "Tri-state file/folder checks supporting mixed full-file and partial-line commits", "Dual-side line selection and >> optimistic chunk revert; Alt+Up/Down steps hunks", "Optional AI description drafts (privacy filtering, key checks, preview, revert) without auto-writing", "Destructive actions confirm and preview the exact jj command"],
      tags: ["Split", "Squash", "Absorb"]
    },
    {
      cat: "refs",
      icon: "⑂",
      titleZh: "工作区、书签与合并标签",
      titleEn: "Workspaces, Bookmarks & Merged Tags",
      descZh: "完整管理 Jujutsu 工作区和引用，侧边栏、提交行徽章、顶栏切换器和底部状态栏保持同步。",
      descEn: "Manage Jujutsu workspaces and refs with synchronized sidebar, commit badges, toolbar switcher, and status bar.",
      bulletsZh: ["从书签、提交或命令面板新建工作区", "打开工作区目录；删除时保护 default/当前工作区，旧版自动回退 forget", "书签按 / 分层并轻量过滤祖先链", "本地/远程同名标签合并，支持 -t 推送与逐远端跟踪"],
      bulletsEn: ["Create workspaces from bookmarks, changes, or the palette", "Open folders; protect default/current workspaces with legacy forget fallback", "Hierarchical bookmark filtering through cached snapshots", "Merged local/remote tags with -t push and per-remote tracking"],
      tags: ["Workspaces", "Bookmarks", "Tags"]
    },
    {
      cat: "review",
      icon: "✎",
      titleZh: "代码评审与 MergeGuard",
      titleEn: "Code Review and MergeGuard",
      descZh: "针对他人提交维护未评审、待跟进、已确认和过期状态，记录文件级进度与备注，并以 Git ref 形式安全同步。",
      descEn: "Track unreviewed, pending, confirmed, and stale states for others' commits, with file progress, notes, and Git-ref storage.",
      bulletsZh: ["逐文件已阅勾选与审阅备注", "变更后自动检测过期版本并对比", "Markdown 汇总导出到剪贴板", "refs/jjgo/review 同步、随 Push 推送、MergeGuard 拦截"],
      bulletsEn: ["Per-file reviewed checkboxes and notes", "Stale revision detection and comparison", "Markdown summary export", "refs/jjgo/review sync, optional push, and MergeGuard gating"],
      tags: ["Review", "MergeGuard", "Git ref"]
    },
    {
      cat: "compare",
      icon: "↔",
      titleZh: "任意版本对比、预览与归属",
      titleEn: "Arbitrary Compare, Preview & Attribution",
      descZh: "任意两次提交、书签或 Revset 对比，源码 Diff 与渲染预览在同一套面板中切换。",
      descEn: "Compare any commits, bookmarks, or Revsets, switching between source diff and rendered previews in one panel.",
      bulletsZh: ["双栏平滑 Diff（折叠未修改/词级高亮）、Unified Diff、忽略空白 (-w) 与外部 ui.diff-editor", "日志视图差异只读显示，浏览 @ 可一键跳转至工作副本并复用 Diff", "对比文件支持路径筛选（Ctrl+F）与 M/A/D/R/C 状态筛选", "标题栏 Blame 归属开关与右键字段菜单，Change ID 可跳转日志", "沿重命名/复制链路追踪文件历史（分页加载）与任意快照演化对比"],
      bulletsEn: ["Smooth Split Diff (code folding/word highlights), Unified diff, ignore-whitespace (-w), and external ui.diff-editor", "Read-only Log diff with one-click jump to Working Copy for @", "Compare file list filters by path (Ctrl+F) and M/A/D/R/C status", "Header Blame toggle with field menu; clickable Change IDs jump to Log", "Rename-following file history with pagination and arbitrary evolution snapshot compare"],
      tags: ["Diff", "Preview", "Attribution"]
    },
    {
      cat: "review",
      icon: "⑃",
      titleZh: "GitHub 导入、PR 与检查",
      titleEn: "GitHub Import, Pull Requests & Checks",
      descZh: "从 GitHub 列表或 URL 克隆仓库，浏览 PR、检查状态、检出 head，以及推送源书签后创建 PR。",
      descEn: "Clone from a GitHub list or URL, browse PRs and checks, check out a head, and create a PR after pushing a source bookmark.",
      bulletsZh: ["gh CLI 登录或跨平台加密 PAT（DPAPI / Keychain / Secret Service，5 态徽章独立显示）", "私有仓库列表搜索与分页", "Open/Closed/All PR 过滤和检查摘要", "检出 PR head 或以 PR 提交为父节点新建工作副本"],
      bulletsEn: ["gh CLI or OS-backed PAT (DPAPI / Keychain / Secret Service, independent 5-state badge)", "Private repository search and pagination", "Open/Closed/All PR filters and check summary", "Check out a PR head or create a working-copy child"],
      tags: ["GitHub", "Pull Requests", "Checks"]
    },
    {
      cat: "files",
      icon: "▤",
      titleZh: "文件树、编辑器与全局命令",
      titleEn: "File Tree, Editor & Global Commands",
      descZh: "在应用内浏览工作区文件、编辑并保存，同时通过命令面板访问视图、主题、仓库和 JJ 操作。",
      descEn: "Browse and edit workspace files in-app while the palette reaches views, themes, repositories, and jj actions.",
      bulletsZh: ["新建文件/文件夹、复制粘贴、重命名与删除", "多标签编辑器与未保存草稿保护", "打开所在目录或系统编辑器", "全局模糊搜索命令、书签、仓库和主题"],
      bulletsEn: ["Create files/folders, copy, paste, rename, and delete", "Multi-tab editor with unsaved-draft protection", "Open containing folder or system editor", "Fuzzy search commands, bookmarks, repositories, and themes"],
      tags: ["Files", "Editor", "Palette"]
    },
    {
      cat: "ops",
      icon: "⟲",
      titleZh: "操作时间旅行、控制台与诊断",
      titleEn: "Operation Time Travel, Console & Diagnostics",
      descZh: "默认按天打开并加载最近 100 条 op log，翻页可自动续拉下 100 条或一键加载全部，恢复或撤销操作，并从控制台核对真实 jj 调用。",
      descEn: "Opens to Day view with the latest 100 op log entries, auto-loads the next 100 when paging past the end or fetches all on demand, restores or reverts operations, and inspects real jj calls in the console.",
      bulletsZh: ["非操作视图跳过加载，Alt+4 默认「按天」（全部置末）拉最近 100 条（100+ 提示），翻到末尾自动续拉下 100 条或点击加载全部并支持增量拼接", "按天/周/月/全部与 25/50/100 分页，并缓存分页结果", "隐藏自动快照、查看 op show 详情、op restore / revert / undo / redo，支持删除此操作、删除此操作及之前历史（..）与清理全部（强制标红二次确认、可选 GC、未勾选 GC 时页内保留最近一次回溯）", "命令耗时、退出码、输出、JJ Doctor 身份与远端诊断"],
      bulletsEn: ["Skips op log outside Alt+4, opens to Day (All last) with latest 100 (100+ hint), auto-loads next 100 at the end or loads all on demand with incremental prepend", "Day/week/month/all buckets, 25/50/100 paging, and cached page slices", "Hide snapshots, inspect op show details, run restore/revert/undo/redo, and delete a single op, older history (..), or all logs (mandatory warning confirmation, optional GC, and latest-1 in-page rollback without GC)", "Command duration, exit code, output, and JJ Doctor identity/remote diagnostics"],
      tags: ["Ops", "Console", "Doctor"]
    },
    {
      cat: "platform",
      icon: "◐",
      titleZh: "主题、排版、双语文档与桌面集成",
      titleEn: "Themes, Typography, Bilingual UX & Desktop Integration",
      descZh: "9 项主题预设（系统跟随、3 套液态玻璃与 5 套经典配色）、窗口背景材质、独立字体、缩放和行高，以及 WindowShell 原生融合标题栏。",
      descEn: "Nine theme presets (system, three Liquid Glass, five classic palettes), window backdrop modes, independent fonts, zoom and density, and the WindowShell fused chrome.",
      bulletsZh: ["9 项主题预设实时预览。Windows 和 Linux 提供自动（推荐）、云母、毛玻璃、窗口内玻璃和不透明。macOS 提供 Mica Alt、Acrylic 亚克力、Mica 云母和仅窗口内玻璃", "80%–150% 缩放、字体与紧凑/标准/宽松行高", "9 个分栏比例按仓库防抖持久化，diff summary/stat 并发拉取", "中/英双语、可移除的最近仓库历史、op_heads 监听"],
      bulletsEn: ["Nine live-preview themes. Windows and Linux offer Auto (Recommended), Mica, Acrylic, In-Window Glass and Opaque. macOS offers Mica Alt, Acrylic, Mica and In-Window Only", "80%–150% zoom, fonts, and compact/comfortable/spacious rows", "Nine split ratios persisted per repo; concurrent diff summary/stat", "Bilingual catalogs, removable recent history, and op_heads watching"],
      tags: ["Themes", "Bilingual", "Preferences"]
    }
  ];

  const FILTERS = [
    { id: "all", zh: "全部", en: "All" },
    { id: "change", zh: "提交与变更", en: "Graph & Changes" },
    { id: "refs", zh: "工作区与引用", en: "Workspaces & Refs" },
    { id: "review", zh: "评审与 GitHub", en: "Review & GitHub" },
    { id: "compare", zh: "对比与预览", en: "Compare & Preview" },
    { id: "files", zh: "文件与命令", en: "Files & Commands" },
    { id: "ops", zh: "操作与诊断", en: "Operations & Diagnostics" },
    { id: "platform", zh: "桌面与外观", en: "Desktop & Appearance" }
  ];

  const GALLERY = [
    { image: "images/view-working-copy.png", titleZh: "工作副本", titleEn: "Working Copy", descZh: "说明、提交、Split、Squash、Absorb、Restore 与文件勾选。", descEn: "Description, commit, split, squash, absorb, restore, and file selection." },
    { image: "images/view-compare.png", titleZh: "任意版本对比", titleEn: "Arbitrary Compare", descZh: "全量版本选择、源码 Diff、渲染预览和逐行归属。", descEn: "Full revision selection, source diff, rendered preview, and attribution." },
    { image: "images/view-operations.png", titleZh: "操作时间旅行", titleEn: "Operation Time Travel", descZh: "完整 op log、时间分组、分页、快照过滤和 op show。", descEn: "Full op log, time buckets, pagination, snapshot filtering, and op show." },
    { image: "images/view-files.png", titleZh: "工作区文件", titleEn: "Workspace Files", descZh: "文件树、多标签编辑、未保存保护和系统编辑器。", descEn: "File tree, multi-tab editing, unsaved protection, and system editors." },
    { image: "images/dialog-revset-favorites.png", titleZh: "Revset 收藏管理", titleEn: "Revset Favorites", descZh: "命名、保存、编辑、删除并按仓库复用表达式。", descEn: "Name, save, edit, delete, and reuse expressions per repository." },
    { image: "images/dialog-command-palette.png", titleZh: "全局命令面板", titleEn: "Global Command Palette", descZh: "模糊搜索视图、仓库、书签、主题与 JJ 操作。", descEn: "Fuzzy search views, repositories, bookmarks, themes, and jj actions." },
    { image: "images/welcome-recent.png", titleZh: "欢迎页与最近历史", titleEn: "Welcome and Recent History", descZh: "打开本地仓库、GitHub 导入、初始化仓库与可删除历史。", descEn: "Open local repos, import GitHub, initialize repos, and remove history." },
    { image: "images/view-code-review.png", titleZh: "代码评审", titleEn: "Code Review", descZh: "三态评审、过期对比、文件进度和 Git-ref 同步。", descEn: "Three review states, stale comparison, file progress, and Git-ref sync." },
    { image: "images/view-conflict.png", titleZh: "冲突解决", titleEn: "Conflict Resolution", descZh: "可伸缩冲突文件侧栏（树/平铺、搜索、状态筛选与类型徽标）、整文件三栏双贝塞尔飘带，支持 Add/Add、Mod/Del（决策卡片与三栏互切及草稿确认）、No EOL、多侧冲突（侧选择器与「直接保留基线」）、+x 可执行位以及外部合并工具兜底。", descEn: "Collapsible conflict sidebar (tree/flat, search, status filter, type badges) and full-file three-pane merge with dual Bezier ribbons supporting Add/Add, Mod/Del (card/3-way toggle with draft confirmation), No EOL, multi-sided conflicts (side tabs and Use Base), +x executable toggle, and external merge-tool fallback." }
  ];

  const WORKFLOWS = [
    {
      titleZh: "评审他人提交",
      titleEn: "Review someone else's change",
      descZh: "从评审筛选进入，记录状态和文件进度，变更更新后直接与旧版本对比。",
      descEn: "Start from review filters, record status and file progress, then compare against the previous reviewed revision.",
      stepsZh: ["按 Unreviewed / Pending / Confirmed / Stale 筛选", "标记状态并勾选已阅文件", "导出 Markdown 或同步 refs/jjgo/review"],
      stepsEn: ["Filter by Unreviewed / Pending / Confirmed / Stale", "Set status and check reviewed files", "Export Markdown or sync refs/jjgo/review"]
    },
    {
      titleZh: "整理本地提交",
      titleEn: "Groom local commits",
      descZh: "在 DAG 中拖放或右键，选择 rebase、插入、squash 或多父合并，并可先选择具体文件/行。",
      descEn: "Drag or right-click in the DAG to rebase, insert, squash, or merge, optionally scoped to selected files or lines.",
      stepsZh: ["选择文件或 Diff hunk", "拖放到目标或打开右键菜单", "核对命令预览并确认，Ctrl+Z 可撤销"],
      stepsEn: ["Select files or diff hunks", "Drag onto a target or open the context menu", "Verify command preview and confirm; Ctrl+Z can undo"]
    },
    {
      titleZh: "创建并打开工作区",
      titleEn: "Create and open a workspace",
      descZh: "从书签、提交、右键菜单或命令面板创建独立工作区，并在新标签打开。",
      descEn: "Create a dedicated workspace from a bookmark, revision, context menu, or palette, and open it in a new tab.",
      stepsZh: ["找到目标书签或提交", "执行 Create Workspace…", "选择名称与目录，再在新标签中打开"],
      stepsEn: ["Find the target bookmark or revision", "Run Create Workspace…", "Choose name and folder, then open it in a new tab"]
    },
    {
      titleZh: "对比代码与渲染页面",
      titleEn: "Compare code and rendered pages",
      descZh: "任意两次提交、书签或 Revset 对比，源码与渲染预览同步查看。",
      descEn: "Compare any commits, bookmarks, or Revsets and inspect source alongside rendered output.",
      stepsZh: ["Alt+3 打开 Compare", "选择 From / To 或直接使用选中提交", "切换 Diff、渲染 或 并排预览"],
      stepsEn: ["Open Compare with Alt+3", "Choose From / To or use selected revisions", "Switch between Diff, Render, or Side-by-Side"]
    },
    {
      titleZh: "恢复到历史操作点",
      titleEn: "Recover to an earlier operation",
      descZh: "操作历史在后台加载完整记录，可从任意 op 恢复或仅撤销该操作。",
      descEn: "The full operation log loads in the background so you can restore an op point or reverse a single operation.",
      stepsZh: ["Alt+4 打开 Operations", "按时间或页浏览并查看 op show", "执行 Restore 或 Revert，并核对影响范围"],
      stepsEn: ["Open Operations with Alt+4", "Browse by time or page and inspect op show", "Restore or revert after reviewing the scope"]
    },
    {
      titleZh: "推送代码、标签与评审",
      titleEn: "Push code, tags, and reviews",
      descZh: "Push 对话框内置 dry-run，支持书签、标签模式和同时同步评审记录。",
      descEn: "The Push dialog includes dry-run preview, bookmark/tag modes, and optional review-record sync.",
      stepsZh: ["Ctrl+Shift+K 打开 Push", "选择远端、推送范围和 dry-run", "确认后推送；评审失败不会回滚已推送代码"],
      stepsEn: ["Open Push with Ctrl+Shift+K", "Choose remote, scope, and dry-run", "Confirm; review failure does not roll back pushed code"]
    }
  ];

  const SHORTCUTS = [
    { keys: "Alt+1", zh: "切换到提交日志", en: "Switch to Log" },
    { keys: "Alt+2", zh: "切换到工作副本", en: "Switch to Working Copy" },
    { keys: "Alt+3", zh: "切换到任意对比", en: "Switch to Compare" },
    { keys: "Alt+4", zh: "切换到操作历史", en: "Switch to Operations" },
    { keys: "Alt+5", zh: "切换到工作区文件", en: "Switch to Workspace Files" },
    { keys: "Ctrl+Shift+A / Ctrl+P", zh: "打开全局命令面板", en: "Open the global command palette" },
    { keys: "Ctrl+,", zh: "打开偏好设置", en: "Open Preferences" },
    { keys: "Ctrl+F", zh: "聚焦日志搜索或对比文件筛选", en: "Focus Log search or Compare file filter" },
    { keys: "Alt+Up / Alt+Down", zh: "跳到上一处 / 下一处差异块", en: "Jump to previous / next diff hunk" },
    { keys: "Ctrl+S", zh: "保存当前工作区文件", en: "Save the active workspace file" },
    { keys: "Ctrl+K", zh: "跳转到工作副本视图", en: "Jump to Working Copy" },
    { keys: "Ctrl+N", zh: "基于选中提交新建变更", en: "Create a new change from the selection" },
    { keys: "Ctrl+M", zh: "创建 N 父合并", en: "Create an N-parent merge" },
    { keys: "Ctrl+D", zh: "对比两条选中记录或基准", en: "Compare two selections or the pinned base" },
    { keys: "Ctrl+T", zh: "抓取全部远端", en: "Fetch all remotes" },
    { keys: "Ctrl+Shift+K", zh: "打开推送预览", en: "Open Push preview" },
    { keys: "Ctrl+Z", zh: "撤销上一步操作", en: "Undo the previous operation" },
    { keys: "Ctrl+Y / Ctrl+Shift+Z", zh: "重做操作", en: "Redo" },
    { keys: "F5", zh: "刷新当前仓库", en: "Refresh the current repository" }
  ];

  const BUILD_TABS = [
    {
      id: "run",
      zh: "开发运行",
      en: "Dev Run",
      body: `# Run from source
make run

# Equivalent with the native GUI build tag
go run -tags mygo_nowebview .`
    },
    {
      id: "build",
      zh: "构建与打包",
      en: "Build & Package",
      body: `# Standard binary
make build

# Windows GUI binary without a console window
make build-gui

# MyGo native platform packages
make package

# GitHub release artifacts
make release

# Linux: .deb, .rpm, tar.gz or PKGBUILD.zip with the matching tar.gz
# Windows: NSIS installer or ZIP, without Authenticode
# macOS: DMG or ZIP, ad-hoc signed, without notarization

# On Linux with makensis and MYGO_UPDATER_PRIVATE_KEY_FILE in .env.release.local
# Extract the matching Desktop workflow artifact to a separate directory
make release-signed PLATFORM=linux/amd64,windows/amd64,darwin/arm64 MACOS_RELEASE_DIR=/path/to/extracted-macos

# Or send the current jj snapshot over SSH to an Apple silicon Mac
# Uses ssh mac by default. Override with MACOS_SSH=user@mac.local
# Mac Go caches are reused by default. Set MACOS_KEEP_CACHE=0 to use temporary caches.
make release-all`
    },
    {
      id: "test",
      zh: "测试与检查",
      en: "Test & Vet",
      body: `# Full test suite
make test

# Fast parallel suite
go test -short ./... -parallel 8

# MyGo lifetime / capture checks
go tool mygo vet .

# MyGo checks + tests + build
make check`
    },
    {
      id: "docs",
      zh: "刷新文档素材",
      en: "Refresh Docs Assets",
      body: `# Regenerate real screenshots and GIF demos
make docs-assets

# Also refresh workspace-tracking.png (light/dark sidebar badges)
# PowerShell:
$env:JJGO_CAPTURE_DOCS='1'
go test ./internal/uiapp -run "^(TestGenerateDocsAssets|TestCaptureWorkspaceTracking)$" -count=1 -v`
    }
  ];

  const REQUIREMENTS = [
    { name: "Go", detailZh: "源码构建需要 1.27.3+", detailEn: "1.27.3+ for source builds" },
    { name: "MyGo", detailZh: "v1.0.0-beta.19（macOS 13+ / Linux GTK 4.14+）", detailEn: "v1.0.0-beta.19 (macOS 13+ / Linux GTK 4.14+)" },
    { name: "Jujutsu", detailZh: "jj 0.47+，自动查找常用安装目录，也可在设置中指定", detailEn: "jj 0.47+ in PATH or common install directories, or set the path in Preferences" },
    { name: "Git", detailZh: "远端操作、Git-only 检测与评审 ref 存储", detailEn: "Remotes, Git-only detection, and review-ref storage" }
  ];

  const DATA_STEPS = [
    { titleZh: "查看引用内容", titleEn: "Inspect the ref", descZh: "使用 git ls-tree / git show 读取 refs/jjgo/review，不会改动工作区。", descEn: "Use git ls-tree / git show to read refs/jjgo/review without touching the working copy." },
    { titleZh: "导出到临时目录", titleEn: "Export to a temporary folder", descZh: "通过 git archive 解压评审 JSON，适合在文件管理器中浏览。", descEn: "Extract review JSON with git archive for browsing in a file manager." },
    { titleZh: "从界面导出 Markdown", titleEn: "Export Markdown in the app", descZh: "评审面板可复制所有非本人提交的状态、已阅文件数和备注汇总。", descEn: "The review panel copies status, reviewed-file counts, and notes for all non-self commits." }
  ];

  const ARCHITECTURE_POINTS = [
    { title: "jj CLI", descZh: "所有写操作都保留真实命令语义、dry-run 与错误输出。", descEn: "All writes preserve real command semantics, dry runs, and error output." },
    { title: "Project isolation", descZh: "每个项目独立持有刷新代次、后台任务、Diff、选择和窗口状态。", descEn: "Each project owns refresh generations, background jobs, diffs, selection, and window state." },
    { title: "Native UI", descZh: "MyGo 1.0 保留式信号驱动 GPU 视图与自有组件层，避免 WebView 包裹整个桌面应用。", descEn: "MyGo 1.0 retained signal-driven GPU views and an in-repo UI kit keep the desktop app out of a WebView." }
  ];

  const state = {
    lang: "zh",
    theme: "jetbrains-dark",
    hotspot: 0,
    demo: 0,
    featureFilter: "all",
    buildTab: "run",
    lightbox: null,
    lightboxIndex: 0
  };

  const $ = (id) => document.getElementById(id);

  function currentLocale() {
    return state.lang === "zh" ? "zh" : "en";
  }

  function readTheme() {
    try {
      const saved = localStorage.getItem("jjgo-docs-theme");
      if (saved && THEMES[saved]) return saved;
    } catch (_) {}
    return "jetbrains-dark";
  }

  function saveTheme(theme) {
    try {
      localStorage.setItem("jjgo-docs-theme", theme);
    } catch (_) {}
  }

  function isLightTheme(theme = state.theme) {
    const resolved = resolvedTheme(theme);
    return resolved === THEMES["jetbrains-light"] || resolved === THEMES["liquid-glass-light"];
  }

  function mediaVariant() {
    return `${currentLocale()}-${isLightTheme() ? "light" : "dark"}`;
  }

  function resolveMediaPath(path) {
    if (!path || !path.startsWith("images/")) return path;
    const variant = mediaVariant();
    if (variant === "en-dark") return path;
    return path.replace(/^images\//, `images/${variant}/`);
  }

  function applyTheme(theme) {
    if (!THEMES[theme]) return;
    state.theme = theme;
    document.documentElement.dataset.theme = theme;
    $("themeSelect").value = theme;
    saveTheme(theme);
    renderThemeSection();
    renderHero();
    renderDemos();
    renderGallery();
    if (state.lightbox) updateLightbox();
  }

  function applyLanguage(lang) {
    state.lang = lang;
    document.documentElement.lang = lang === "zh" ? "zh-Hans" : "en";
    $("langToggle").textContent = lang === "zh" ? "EN" : "中文";
    const dict = I18N[lang];
    document.querySelectorAll("[data-i18n]").forEach((node) => {
      const key = node.dataset.i18n;
      if (dict[key]) node.textContent = dict[key];
    });
    $("shortcutSearch").placeholder = dict["shortcuts.search"];
    renderAll();
  }

  function renderAll() {
    renderHero();
    renderProof();
    renderCurrent();
    renderHotspot(state.hotspot);
    renderDemos();
    renderFilters();
    renderFeatures();
    renderGallery();
    renderWorkflows();
    renderThemeSection();
    renderShortcuts();
    renderArchitecture();
    renderRequirements();
    renderBuild();
    renderDataSteps();
  }

  function renderHero() {
    const hero = $("heroImage");
    if (!hero) return;
    hero.src = resolveMediaPath("images/hero-main.png");
    hero.alt = state.lang === "zh" ? "jjgo 主界面" : "jjgo main window";
    hero.setAttribute("aria-label", state.lang === "zh" ? "放大查看 jjgo 主界面" : "Zoom jjgo main window");
  }

  function renderProof() {
    const root = $("proofGrid");
    root.innerHTML = "";
    PROOF.forEach((item) => {
      const div = document.createElement("div");
      div.className = "proof-item";
      div.innerHTML = `<strong class="proof-value">${item.value}</strong><span class="proof-label">${item[currentLocale()] || item.zh}</span>`;
      root.appendChild(div);
    });
  }

  function renderCurrent() {
    const root = $("currentGrid");
    root.innerHTML = "";
    CURRENT.forEach((item, index) => {
      const article = document.createElement("article");
      article.className = "current-card";
      article.innerHTML = `
        <span class="current-number">0${index + 1}</span>
        <h3>${state.lang === "zh" ? item.titleZh : item.titleEn}</h3>
        <p>${state.lang === "zh" ? item.descZh : item.descEn}</p>`;
      root.appendChild(article);
    });
  }

  function renderHotspot(index) {
    state.hotspot = index;
    document.querySelectorAll(".hotspot").forEach((button) => {
      const active = Number(button.dataset.hotspot) === index;
      button.classList.toggle("active", active);
      button.setAttribute("aria-pressed", String(active));
    });
    const item = HOTSPOTS[index];
    $("hotspotIndex").textContent = `0${index + 1}`;
    $("hotspotTitle").textContent = item[state.lang][0];
    $("hotspotDescription").textContent = item[state.lang][1];
  }

  function renderDemos() {
    const root = $("demoTabs");
    root.innerHTML = "";
    DEMOS.forEach((demo, index) => {
      const button = document.createElement("button");
      button.type = "button";
      button.role = "tab";
      button.setAttribute("aria-selected", String(index === state.demo));
      button.tabIndex = index === state.demo ? 0 : -1;
      button.className = "demo-tab" + (index === state.demo ? " active" : "");
      button.textContent = state.lang === "zh" ? demo.titleZh : demo.titleEn;
      button.addEventListener("click", () => {
        state.demo = index;
        renderDemos();
      });
      root.appendChild(button);
    });
    const demo = DEMOS[state.demo];
    $("demoImage").src = resolveMediaPath(demo.image);
    $("demoImage").alt = state.lang === "zh" ? demo.titleZh : demo.titleEn;
    $("demoFormat").textContent = demo.image.endsWith(".gif") ? "GIF" : "PNG";
    $("demoKind").textContent = state.lang === "zh" ? demo.kindZh : demo.kindEn;
    $("demoShortcut").textContent = demo.shortcut;
    $("demoTitle").textContent = state.lang === "zh" ? demo.titleZh : demo.titleEn;
    $("demoSummary").textContent = state.lang === "zh" ? demo.summaryZh : demo.summaryEn;
    $("demoCommand").textContent = demo.command;
    $("demoCounter").textContent = `${state.demo + 1} / ${DEMOS.length}`;
    const steps = $("demoSteps");
    steps.innerHTML = "";
    (state.lang === "zh" ? demo.stepsZh : demo.stepsEn).forEach((step, index) => {
      const li = document.createElement("li");
      li.innerHTML = `<span class="step-number">${index + 1}</span><span>${step}</span>`;
      steps.appendChild(li);
    });
  }

  function renderFilters() {
    const root = $("featureFilters");
    root.innerHTML = "";
    FILTERS.forEach((filter) => {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "filter-button" + (state.featureFilter === filter.id ? " active" : "");
      button.textContent = state.lang === "zh" ? filter.zh : filter.en;
      button.addEventListener("click", () => {
        state.featureFilter = filter.id;
        renderFilters();
        renderFeatures();
      });
      root.appendChild(button);
    });
  }

  function renderFeatures() {
    const root = $("featureGrid");
    root.innerHTML = "";
    const visible = state.featureFilter === "all"
      ? FEATURES
      : FEATURES.filter((feature) => feature.cat === state.featureFilter || (state.featureFilter === "change" && feature.cat === "graph"));
    visible.forEach((feature) => {
      const article = document.createElement("article");
      article.className = "feature-card";
      const bullets = state.lang === "zh" ? feature.bulletsZh : feature.bulletsEn;
      article.innerHTML = `
        <div class="feature-head">
          <div class="feature-icon">${feature.icon}</div>
          <h3>${state.lang === "zh" ? feature.titleZh : feature.titleEn}</h3>
        </div>
        <p>${state.lang === "zh" ? feature.descZh : feature.descEn}</p>
        <ul class="feature-list">${bullets.map((item) => `<li>${item}</li>`).join("")}</ul>
        <div class="tag-row">${feature.tags.map((tag) => `<span class="tag">${tag}</span>`).join("")}</div>`;
      root.appendChild(article);
    });
  }

  function renderGallery() {
    const root = $("galleryGrid");
    root.innerHTML = "";
    GALLERY.forEach((item, index) => {
      const article = document.createElement("article");
      article.className = "gallery-card";
      const media = document.createElement("button");
      media.type = "button";
      media.className = "gallery-media";
      media.setAttribute("aria-label", `${state.lang === "zh" ? "放大查看" : "Zoom"}: ${state.lang === "zh" ? item.titleZh : item.titleEn}`);
      const image = document.createElement("img");
      image.src = resolveMediaPath(item.image);
      image.alt = state.lang === "zh" ? item.titleZh : item.titleEn;
      image.loading = "lazy";
      media.addEventListener("click", () => openLightbox(GALLERY, index));
      media.appendChild(image);
      const copy = document.createElement("div");
      copy.className = "gallery-copy";
      copy.innerHTML = `<h3>${state.lang === "zh" ? item.titleZh : item.titleEn}</h3><p>${state.lang === "zh" ? item.descZh : item.descEn}</p>`;
      article.append(media, copy);
      root.appendChild(article);
    });
  }

  function renderWorkflows() {
    const root = $("workflowGrid");
    root.innerHTML = "";
    WORKFLOWS.forEach((workflow, index) => {
      const article = document.createElement("article");
      article.className = "workflow-card";
      const steps = state.lang === "zh" ? workflow.stepsZh : workflow.stepsEn;
      article.innerHTML = `
        <div class="workflow-card-top">
          <h3>${state.lang === "zh" ? workflow.titleZh : workflow.titleEn}</h3>
          <span class="workflow-index">0${index + 1}</span>
        </div>
        <p>${state.lang === "zh" ? workflow.descZh : workflow.descEn}</p>
        <ol class="workflow-steps">${steps.map((step) => `<li>${step}</li>`).join("")}</ol>`;
      root.appendChild(article);
    });
  }

  function resolvedTheme(theme) {
    if (theme === "system") {
      const dark = !window.matchMedia || window.matchMedia("(prefers-color-scheme: dark)").matches;
      return dark ? THEMES["jetbrains-dark"] : THEMES["jetbrains-light"];
    }
    if (theme === "liquid-glass") {
      const dark = !window.matchMedia || window.matchMedia("(prefers-color-scheme: dark)").matches;
      return dark ? THEMES["liquid-glass-dark"] : THEMES["liquid-glass-light"];
    }
    return THEMES[theme];
  }

  function renderThemeSection() {
    const root = $("themeCards");
    root.innerHTML = "";
    Object.entries(THEMES).forEach(([id, item]) => {
      const resolved = resolvedTheme(id);
      const button = document.createElement("button");
      button.type = "button";
      button.className = "theme-card" + (state.theme === id ? " active" : "");
      button.innerHTML = `
        <div class="theme-swatch" style="background:${resolved.bg}">
          <span class="swatch-label" style="background:${resolved.surface};color:${resolved.text}">Aa</span>
          <span class="swatch-dots">${[resolved.accent, resolved.lanes[1], resolved.lanes[2], resolved.lanes[3]].map((hex) => `<i style="background:${hex}"></i>`).join("")}</span>
        </div>
        <div class="theme-card-copy"><strong>${id === "system" ? (state.lang === "zh" ? "跟随系统" : "System") : item.name}</strong><span>${resolved.bg} · ${resolved.accent}</span></div>`;
      button.addEventListener("click", () => applyTheme(id));
      root.appendChild(button);
    });
    const selected = THEMES[state.theme];
    const resolved = resolvedTheme(state.theme);
    $("activeThemeName").textContent = state.theme === "system"
      ? (state.lang === "zh" ? "System / 跟随系统" : "System")
      : (state.theme === "liquid-glass" && state.lang === "zh" ? "液态玻璃（自动）" : selected.name);
    $("activeThemeDescription").textContent = state.lang === "zh" ? selected.descZh : selected.descEn;
    $("themeLanes").innerHTML = resolved.lanes.map((hex, index) => `<span class="lane mono"><i style="background:${hex}"></i>L${index + 1} ${hex}</span>`).join("");
    $("themeTokens").innerHTML = [
      ["BG", resolved.bg],
      ["Surface", resolved.surface],
      ["Accent", resolved.accent],
      ["Text", resolved.text]
    ].map(([label, hex]) => `<span class="token mono"><i style="background:${hex}"></i>${label} ${hex}</span>`).join("");
  }

  function renderShortcuts() {
    const root = $("shortcutGrid");
    const query = $("shortcutSearch").value.trim().toLowerCase();
    let visible = 0;
    root.innerHTML = "";
    SHORTCUTS.forEach((shortcut) => {
      const desc = state.lang === "zh" ? shortcut.zh : shortcut.en;
      const macKeys = shortcut.keys === "Ctrl+M" ? "Cmd+Shift+M" : shortcut.keys.replaceAll("Ctrl", "Cmd").replaceAll("Alt", "Option");
      const matches = !query || shortcut.keys.toLowerCase().includes(query) || macKeys.toLowerCase().includes(query) || desc.toLowerCase().includes(query);
      const row = document.createElement("div");
      row.className = "shortcut-row" + (matches ? "" : " hidden");
      row.innerHTML = `<span>${desc}</span><kbd>${shortcut.keys}</kbd>`;
      root.appendChild(row);
      if (matches) visible += 1;
    });
    $("shortcutCount").textContent = `${visible} / ${SHORTCUTS.length}`;
  }

  function renderArchitecture() {
    const root = $("architecturePoints");
    root.innerHTML = "";
    ARCHITECTURE_POINTS.forEach((point) => {
      const div = document.createElement("div");
      div.className = "architecture-point";
      div.innerHTML = `<strong>${point.title}</strong> · ${state.lang === "zh" ? point.descZh : point.descEn}`;
      root.appendChild(div);
    });
  }

  function renderRequirements() {
    const root = $("requirementsRow");
    root.innerHTML = "";
    REQUIREMENTS.forEach((item) => {
      const div = document.createElement("div");
      div.className = "requirement-card";
      div.innerHTML = `<strong>${item.name}</strong><span>${state.lang === "zh" ? item.detailZh : item.detailEn}</span>`;
      root.appendChild(div);
    });
  }

  function renderBuild() {
    const tabs = $("buildTabs");
    tabs.innerHTML = "";
    BUILD_TABS.forEach((tab) => {
      const button = document.createElement("button");
      button.type = "button";
      button.role = "tab";
      button.setAttribute("aria-selected", String(state.buildTab === tab.id));
      button.tabIndex = state.buildTab === tab.id ? 0 : -1;
      button.className = "build-tab" + (state.buildTab === tab.id ? " active" : "");
      button.textContent = state.lang === "zh" ? tab.zh : tab.en;
      button.addEventListener("click", () => {
        state.buildTab = tab.id;
        renderBuild();
      });
      tabs.appendChild(button);
    });
    const tab = BUILD_TABS.find((item) => item.id === state.buildTab) || BUILD_TABS[0];
    $("buildSnippetName").textContent = tab.id + ".sh";
    $("buildCode").textContent = tab.body;
  }

  function renderDataSteps() {
    const root = $("dataSteps");
    root.innerHTML = "";
    DATA_STEPS.forEach((item, index) => {
      const div = document.createElement("div");
      div.className = "data-step";
      div.innerHTML = `<span class="data-step-index">0${index + 1}</span><div><strong>${state.lang === "zh" ? item.titleZh : item.titleEn}</strong><p>${state.lang === "zh" ? item.descZh : item.descEn}</p></div>`;
      root.appendChild(div);
    });
  }

  function openLightbox(items, index) {
    state.lightbox = items;
    state.lightboxIndex = index;
    updateLightbox();
    $("lightbox").classList.add("open");
    document.body.classList.add("lightbox-open");
  }

  function closeLightbox() {
    state.lightbox = null;
    $("lightbox").classList.remove("open");
    document.body.classList.remove("lightbox-open");
  }

  function updateLightbox() {
    if (!state.lightbox) return;
    const item = state.lightbox[state.lightboxIndex];
    const title = item.title || item.titleZh || item.alt || "";
    const titleText = typeof title === "object" ? (state.lang === "zh" ? title.zh : title.en) : title;
    const image = resolveMediaPath(item.image || item.src || "");
    const caption = item.caption || item.descZh || "";
    const captionText = item.caption
      ? (state.lang === "zh" ? item.caption.zh : item.caption.en)
      : (state.lang === "zh" ? caption : item.descEn || caption);
    $("lightboxTitle").textContent = titleText;
    $("lightboxImg").src = image;
    $("lightboxImg").alt = titleText;
    $("lightboxCaption").textContent = captionText;
    $("lightboxCounter").textContent = state.lightbox.length > 1 ? `${state.lightboxIndex + 1} / ${state.lightbox.length}` : "";
  }

  function init() {
    state.theme = readTheme();
    applyTheme(state.theme);
    applyLanguage("zh");

    $("themeSelect").addEventListener("change", (event) => applyTheme(event.target.value));
    $("langToggle").addEventListener("click", () => applyLanguage(state.lang === "zh" ? "en" : "zh"));
    $("shortcutSearch").addEventListener("input", renderShortcuts);

    document.querySelectorAll(".hotspot").forEach((button) => {
      button.addEventListener("click", () => renderHotspot(Number(button.dataset.hotspot)));
    });

    $("heroImage").addEventListener("click", () => {
      openLightbox([{
        image: "images/hero-main.png",
        title: { zh: "jjgo 主日志与 Diff", en: "jjgo Log and Diff" },
        caption: { zh: I18N.zh["hero.image.caption"], en: I18N.en["hero.image.caption"] }
      }], 0);
    });
    $("heroImage").addEventListener("keydown", (event) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        $("heroImage").click();
      }
    });

    $("demoPrev").addEventListener("click", () => {
      state.demo = (state.demo - 1 + DEMOS.length) % DEMOS.length;
      renderDemos();
    });
    $("demoNext").addEventListener("click", () => {
      state.demo = (state.demo + 1) % DEMOS.length;
      renderDemos();
    });
    $("demoZoom").addEventListener("click", () => {
      const demo = DEMOS[state.demo];
      openLightbox([{
        image: demo.image,
        title: { zh: demo.titleZh, en: demo.titleEn },
        caption: { zh: demo.summaryZh, en: demo.summaryEn }
      }], 0);
    });
    $("demoImage").addEventListener("click", () => $("demoZoom").click());

    $("copySnippet").addEventListener("click", async () => {
      const button = $("copySnippet");
      try {
        await navigator.clipboard.writeText($("buildCode").textContent);
        button.textContent = I18N[state.lang]["action.copied"];
        setTimeout(() => {
          button.textContent = I18N[state.lang]["action.copy"];
        }, 1500);
      } catch (_) {}
    });

    $("lightboxClose").addEventListener("click", closeLightbox);
    $("lightboxPrev").addEventListener("click", () => {
      if (!state.lightbox) return;
      state.lightboxIndex = (state.lightboxIndex - 1 + state.lightbox.length) % state.lightbox.length;
      updateLightbox();
    });
    $("lightboxNext").addEventListener("click", () => {
      if (!state.lightbox) return;
      state.lightboxIndex = (state.lightboxIndex + 1) % state.lightbox.length;
      updateLightbox();
    });
    $("lightbox").addEventListener("click", (event) => {
      if (event.target === $("lightbox")) closeLightbox();
    });

    document.addEventListener("keydown", (event) => {
      if (!state.lightbox) return;
      if (event.key === "Escape") closeLightbox();
      if (event.key === "ArrowLeft") $("lightboxPrev").click();
      if (event.key === "ArrowRight") $("lightboxNext").click();
    });

    const systemTheme = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)");
    if (systemTheme && systemTheme.addEventListener) {
      systemTheme.addEventListener("change", () => {
        if (state.theme === "system" || state.theme === "liquid-glass") {
          renderThemeSection();
          renderHero();
          renderDemos();
          renderGallery();
          if (state.lightbox) updateLightbox();
        }
      });
    }
  }

  init();
})();
