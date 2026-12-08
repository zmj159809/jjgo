(() => {
  const THEMES = {
    "jetbrains-dark": {
      name: "JetBrains Dark",
      bg: "#1E1F22",
      surface: "#2B2D30",
      accent: "#3574F0",
      text: "#DFE1E5",
      lanes: ["#4C9EFF", "#59C173", "#E5A93C", "#C778DD", "#45B8AC", "#F07178", "#82AAFF", "#FFCB6B"]
    },
    "jetbrains-light": {
      name: "JetBrains Light",
      bg: "#F7F8FA",
      surface: "#FFFFFF",
      accent: "#3574F0",
      text: "#1E2025",
      lanes: ["#2864D8", "#258540", "#B86B00", "#8B3FC4", "#0D8A7E", "#C73848", "#3B5BDB", "#9C6F19"]
    },
    "catppuccin-mocha": {
      name: "Catppuccin Mocha",
      bg: "#1E1E2E",
      surface: "#313244",
      accent: "#89B4FA",
      text: "#CDD6F4",
      lanes: ["#89B4FA", "#A6E3A1", "#F9E2AF", "#CBA6F7", "#94E2D5", "#F38BA8", "#FAB387", "#74C7EC"]
    },
    "tokyo-night": {
      name: "Tokyo Night",
      bg: "#1A1B26",
      surface: "#24283B",
      accent: "#7AA2F7",
      text: "#C0CAF5",
      lanes: ["#7AA2F7", "#9ECE6A", "#E0AF68", "#BB9AF7", "#73DACA", "#F7768E", "#2AC3DE", "#FF9E64"]
    },
    "nord": {
      name: "Nord",
      bg: "#2E3440",
      surface: "#3B4252",
      accent: "#88C0D0",
      text: "#ECEFF4",
      lanes: ["#88C0D0", "#A3BE8C", "#EBCB8B", "#B48EAD", "#8FBCBB", "#BF616A", "#81A1C1", "#D08770"]
    }
  };

  const I18N = {
    zh: {
      "nav.features": "核心特性",
      "nav.examples": "图片用法示例",
      "nav.themes": "主题与排版",
      "nav.shortcuts": "快捷键",
      "nav.quickstart": "快速开始",
      "hero.eyebrow": "Go 1.27 + MyGo + Onevra 原生桌面 GUI · 面向 Jujutsu 0.47+",
      "hero.title1": "让 ",
      "hero.title2": " 的现代版本控制工作流直观可见",
      "hero.subtitle": "融合提交图 DAG 与当前工作区高亮、多工作区管理、本地与远程合并标签同步、工作副本勾选拆分、任意版本渲染对比与逐行归属、refs/jjgo/review 原生代码评审，以及可回溯的操作时间旅行。",
      "hero.cta.examples": "浏览图片用法示例",
      "hero.cta.start": "构建与运行",
      "hero.cta.github": "查看 GitHub 仓库",
      "hero.badge.1": "Change ID 优先 · 当前工作区高亮",
      "hero.badge.2": "多工作区 · 合并标签同步 · op_heads 监听",
      "hero.badge.3": "5 套桌面主题 · 实时预览",
      "hero.badge.4": "中/英双语界面",
      "hero.stage.hint": "点击下方 1–5 热点标注或点击图片放大预览",
      "action.zoom": "放大原图",
      "action.zoom_hint": "点击图片放大查看",
      "action.copy": "复制命令",
      "action.copied": "已复制 ✓",
      "features.kicker": "Core Capabilities",
      "features.title": "贴合 Jujutsu 模型打造的全链路功能",
      "features.desc": "基于仓库现有实现：每一项视图、快捷键与命令预览都直接面向真实的 jj CLI 工作流。",
      "feat.1.title": "可视化提交图 DAG 与 Revset 即时筛选",
      "feat.1.desc": "以多泳道 DAG 呈现提交拓扑，强调色标出最短唯一 Change ID 前缀，以醒目「当前工作区」徽章、左侧高亮条与节点光环突显 @ 位置，并直观区分不可变提交与工作区标签。支持节点拖放执行 rebase / 插入前后 / squash / 多父合并、选中两个及以上提交按 Ctrl+M 创建 N 父合并，以及 all()、mine()、::@、conflicts() 一键过滤与快速书签图谱切换。",
      "feat.2.title": "工作副本与安全命令预览",
      "feat.2.desc": "支持 describe、commit、new、edit、squash、按文件勾选 split、rebase、duplicate、absorb、restore 与 abandon。危险操作弹出二次确认框并展示精确 jj 命令预览。",
      "feat.3.title": "任意版本对比、渲染预览与逐行归属",
      "feat.3.desc": "支持全量搜索 Change ID 选择任意两版对比；提供 Split / Unified Diff 及 Markdown、结构化文本、SVG、位图的渲染预览与并排预览对比，右键即可开启逐行归属信息。",
      "feat.4.title": "原生代码评审与 refs/jjgo/review 同步",
      "feat.4.desc": "针对他人提交自动展示评审面板，支持未评审/待跟进/已确认三态标记、文件已阅计数、提交变更后过期对比、Markdown 汇总导出，并将记录以 Git 对象存在 refs/jjgo/review 中。",
      "feat.5.title": "操作历史时间旅行 & JJ 控制台",
      "feat.5.desc": "进入视图自动加载全部 jj op log 直到根操作，支持按全部、按天、按周、按月时间分页、按页跳转与每页条数切换、折叠自动快照、op show 详情查看，以及 Ctrl+Z / Ctrl+Y、jj op restore 与 jj op revert。",
      "feat.6.title": "工作区管理、合并标签远端同步、冲突解决与命令面板",
      "feat.6.desc": "支持多工作区查看、从书签/变更一键新建（jj workspace add）及删除（自动保护 default 与当前工作区，旧版 jj 自动回退 forget 并引导清理）；标签栏将本地与远程同名标签合并为单行展示并标出 本地 / 远程 / 本地+远程 / 未同步 状态，支持 -t 推送与逐远端跟踪管理；同时集成融合标题栏、op_heads 监听、三栏冲突解决与 6 分页偏好设置。",
      "examples.kicker": "Visual Usage Walkthroughs",
      "examples.title": "图片用法示例：6 大核心场景图解",
      "examples.desc": "结合实机界面截图与带编号引导的步骤示意图，快速掌握从日常提交拆分到代码评审、冲突解决与时间旅行的完整用法。",
      "nav.prev": "← 上一场景",
      "nav.next": "下一场景 →",
      "themes.kicker": "5 Built-in Palettes + Typography",
      "themes.title": "同步内置 5 套桌面配色，点击即可实时切换本官网",
      "themes.desc": "以下配色均直接取自 internal/theme/theme.go 的真实色值定义；应用内还支持跟随系统、界面/等宽字体定制、90%-125% 缩放与列表行高密度，并且修改后实时预览、取消自动回滚。",
      "themes.lanes_desc": "当前主题对应的 8 条提交图谱泳道色（GraphLanes）：",
      "themes.opt1": "跟随系统深浅色",
      "themes.opt2": "UIFont / MonoFont 独立字号",
      "themes.opt3": "紧凑 / 舒适 / 宽松行高",
      "themes.opt4": "实时预览 · 取消回滚",
      "shortcuts.kicker": "Keyboard First",
      "shortcuts.title": "高频快捷键速查",
      "shortcuts.desc": "支持在界面内按 Ctrl+Shift+A / Ctrl+P 随时打开全局模糊命令面板，也可通过下方输入框即时筛选。",
      "shortcuts.table_title": "内置快捷键列表（14 组）",
      "shortcuts.placeholder": "筛选快捷键或功能（例如 Alt+4、undo、对比）...",
      "quickstart.kicker": "Build & Run",
      "quickstart.title": "环境要求与快速开始",
      "quickstart.desc": "便携式设计：配置与缓存保存在程序同级 data/ 目录，支持源码直跑、Windows 无控制台 GUI 编译与 MyGo 静态检查。",
      "req.title": "运行与构建依赖",
      "req.go": "见 go.mod 声明",
      "req.jj": "位于 PATH 或在设置中指定路径",
      "req.git": "用于远端操作、纯 Git 仓库检测与 refs/jjgo/review 存取",
      "code.tab.run": "开发运行",
      "code.tab.build": "构建与打包",
      "code.tab.test": "测试与检查",
      "code.tab.review": "只读查看评审",
      "footer.desc": "基于 Go、MyGo 与 Onevra 构建的 Jujutsu 原生桌面客户端"
    },
    en: {
      "nav.features": "Features",
      "nav.examples": "Usage Examples",
      "nav.themes": "Themes",
      "nav.shortcuts": "Shortcuts",
      "nav.quickstart": "Quick Start",
      "hero.eyebrow": "Go 1.27 + MyGo + Onevra Native Desktop GUI · For Jujutsu 0.47+",
      "hero.title1": "Make ",
      "hero.title2": " Workflows Effortlessly Visual",
      "hero.subtitle": "DAG commit graph with prominent Current Workspace highlight, workspace lifecycle management, merged local/remote tag sync, file-checked working copy splits, arbitrary diff & line attribution, zero-pollution refs/jjgo/review code review, and operation time travel.",
      "hero.cta.examples": "Explore Visual Examples",
      "hero.cta.start": "Build & Run",
      "hero.cta.github": "View on GitHub",
      "hero.badge.1": "Change ID First · Current Workspace Highlight",
      "hero.badge.2": "Workspaces · Merged Tag Sync · op_heads Watcher",
      "hero.badge.3": "5 Themes · Live Preview",
      "hero.badge.4": "Bilingual EN / 中文",
      "hero.stage.hint": "Click pins 1–5 below or click the screenshot to zoom",
      "action.zoom": "Zoom Image",
      "action.zoom_hint": "Click image to zoom",
      "action.copy": "Copy Commands",
      "action.copied": "Copied ✓",
      "features.kicker": "Core Capabilities",
      "features.title": "Built Around Jujutsu's Native Mental Model",
      "features.desc": "Every view, shortcut, and command confirmation preview maps directly to real jj CLI capabilities implemented in jjgo.",
      "feat.1.title": "Commit Graph DAG & Instant Revset Filters",
      "feat.1.desc": "Visualizes multi-lane commit topology, highlights shortest unique Change ID prefixes, accents @ with a high-contrast Current Workspace pill and left bar halo, and distinguishes immutable commits. Supports drag-and-drop node actions (rebase, insert before/after, squash, N-parent merge), Ctrl+M multi-parent merges, instant presets, and fast Log-only bookmark filtering.",
      "feat.2.title": "Working Copy & Command Confirmation Previews",
      "feat.2.desc": "Run describe, commit, new, edit, squash, file-checked split, rebase, duplicate, absorb, restore, and abandon. Destructive actions preview the exact jj command before execution.",
      "feat.3.title": "Arbitrary Compare, Rendered Preview & Line Attribution",
      "feat.3.desc": "Search across all() by Change ID to compare any two revisions. Switch between Split/Unified Diff and rendered Markdown, structured text, SVG, or raster images, and toggle inline Change ID / author / timestamp attribution.",
      "feat.4.title": "Native Code Review Stored in refs/jjgo/review",
      "feat.4.desc": "Automatically shows the review panel for others' commits with Unreviewed / Pending / Confirmed states, per-file read progress, stale-commit diffing, Markdown export, and zero-pollution Git ref storage.",
      "feat.5.title": "Operations Time Travel & JJ Command Console",
      "feat.5.desc": "Loads the full jj op log down to the root operation when you open Operations. Group entries by All, Day, Week, or Month, jump between pages with 25, 50, or 100 items per page, fold automatic snapshots, inspect jj op show details, and run undo, redo, op restore, or op revert.",
      "feat.6.title": "Workspaces, Merged Tag Sync, Conflict Resolver & Command Palette",
      "feat.6.desc": "Create and remove Jujutsu workspaces from bookmarks, changes, or command palette (protecting default & active workspaces, with legacy forget fallback). Merges local and remote tags cleanly with Local / Remote / Local + Remote / unsynced badges, -t remote push, and per-remote tracking, alongside op_heads watching, 3-pane conflict resolution, and 6-tab preferences.",
      "examples.kicker": "Visual Usage Walkthroughs",
      "examples.title": "Picture Usage Examples: 6 Core Workflows",
      "examples.desc": "Inspect real app screenshots and numbered step-by-step UI illustrations covering commit graph actions, file-level split, diff attribution, Git-ref code review, op restore, and conflict resolution.",
      "nav.prev": "← Previous",
      "nav.next": "Next →",
      "themes.kicker": "5 Built-in Palettes + Typography",
      "themes.title": "5 Real Built-in Themes — Try Them Live on This Site",
      "themes.desc": "All color tokens match internal/theme/theme.go. Inside the app you can also follow OS theme, customize UI/monospace fonts and scaling (90%–125%), adjust row density, and preview live with Cancel rollback.",
      "themes.lanes_desc": "8 Commit Graph DAG lane colors (GraphLanes) for the active theme:",
      "themes.opt1": "Follow System Theme",
      "themes.opt2": "Independent UI / Mono Fonts",
      "themes.opt3": "Compact / Comfortable / Spacious",
      "themes.opt4": "Live Preview & Cancel Rollback",
      "shortcuts.kicker": "Keyboard First",
      "shortcuts.title": "Keyboard Shortcuts Reference",
      "shortcuts.desc": "Press Ctrl+Shift+A or Ctrl+P anytime inside jjgo to launch the global fuzzy command palette, or filter shortcuts below.",
      "shortcuts.table_title": "Built-in Shortcuts (14)",
      "shortcuts.placeholder": "Filter shortcuts or actions (e.g. Alt+4, undo, compare)...",
      "quickstart.kicker": "Build & Run",
      "quickstart.title": "Requirements & Quick Start",
      "quickstart.desc": "Portable setup: config and state live in a local data/ directory beside the binary, with Makefile targets for running, packaging, and testing.",
      "req.title": "Prerequisites",
      "req.go": "declared in go.mod",
      "req.jj": "available in PATH or configured in Preferences",
      "req.git": "used for remotes, Git-only repo detection, and refs/jjgo/review",
      "code.tab.run": "Dev Run",
      "code.tab.build": "Build & Package",
      "code.tab.test": "Tests & Vet",
      "code.tab.review": "Inspect Reviews",
      "footer.desc": "Cross-platform native Jujutsu desktop client built with Go, MyGo & Onevra"
    }
  };

  const HOTSPOTS = {
    zh: [
      { pill: "1 · 标题栏与多项目", title: "Windows 融合标题栏 & 多项目标签页", desc: "左上角集成应用菜单与 6 分页偏好设置按钮，支持多仓库标签并行打开、最近仓库列表与 Ctrl+Shift+A 命令面板。" },
      { pill: "2 · 工作区、书签与标签", title: "工作区管理、分层书签与本地/远程合并标签", desc: "支持从书签或提交快速新建/删除工作区；书签按 / 分组，单击复用快照轻量筛选图谱；同名本地与远程标签合并为单行并清晰标识 本地 / 远程 / 本地+远程 状态，一键推送 -t 到远端。" },
      { pill: "3 · 图谱高亮与右键操作", title: "当前工作区高亮、提交图谱 & 右键菜单", desc: "以醒目「当前工作区」胶囊、左侧竖条与节点光环突出 @ 所在位置，灰显 immutable 提交；右键可直接新建/变基、创建工作区或管理标签。" },
      { pill: "4 · 对比与逐行归属", title: "Diff 源码 / 渲染预览 & 逐行归属", desc: "支持并排/单栏源码 Diff、渲染预览与并排预览对比；右键上方提示栏即可在行首查看 Change ID、修改人与时间。" },
      { pill: "5 · 控制台与诊断", title: "可折叠 JJ 控制台 & 仓库状态栏", desc: "右下角实时展开关键 jj 命令耗时、退出码与简短输出，顶栏右侧提供快速书签切换与 JJ Doctor 诊断。" }
    ],
    en: [
      { pill: "1 · Titlebar & Tabs", title: "Fused Windows Titlebar & Multi-Project Tabs", desc: "Includes app menu, Preferences shortcut, multi-repo tabs with independent view state, recent repos, and Ctrl+Shift+A command palette." },
      { pill: "2 · Workspaces, Bookmarks & Tags", title: "Workspaces, Hierarchical Bookmarks & Merged Tag Tree", desc: "Create/remove workspaces from bookmarks or changes, filter bookmark ancestry quickly using lightweight snapshot refreshes, and inspect merged local/remote tags with Local / Remote / Local + Remote badges and -t push." },
      { pill: "3 · Highlight & Context Menu", title: "Current Workspace Highlight & Node Context Actions", desc: "Accent @ with a Current Workspace badge and halo, dim immutable commits, and right-click rows to New, Edit, Split, Squash, Rebase, create workspaces, or manage tags." },
      { pill: "4 · Diff & Attribution", title: "Source Diff, Rendered Preview & Line Attribution", desc: "Switch between Split/Unified Diff and rendered previews; right-click the annotation bar to show Change ID, author, and time per line." },
      { pill: "5 · Console & Doctor", title: "Collapsible JJ Command Console & Diagnostics", desc: "Tracks key jj mutations with execution duration and exit codes; top-right bar offers quick bookmark switching and JJ Doctor checks." }
    ]
  };

  const EXAMPLES = [
    {
      id: "graph",
      src: "images/screenshot-main.png",
      shortcut: "Alt+1 · Ctrl+F",
      zh: {
        tab: "1. 提交图谱与右键工作流",
        kind: "实机截图",
        title: "提交图谱 DAG、Revset 筛选与节点右键菜单",
        summary: "在主日志视图中一眼看清所有变更拓扑、醒目的「当前工作区」定位、多工作区标签芯片、最短唯一 Change ID 前缀、不可变节点以及本地/远程合并后的书签与标签状态。",
        steps: [
          "顶部输入关键词或一键切换预设筛选，也可命名、编辑并按仓库保存常用 Revset；侧边栏单击书签可复用当前快照快速聚焦祖先提交链。",
          "在「工作区」与「标签」分组中一键增删工作区、分辨本地/远程/未同步标签并直接通过 -t 推送到远端。",
          "右击提交行或拖放节点到目标提交上即可执行 Split、Squash、Rebase、插入前后、多父合并、新建工作区或创建/推送标签。"
        ],
        cmd: "jj log -r \"all()\"  |  快捷键：Alt+1 切换日志 · Ctrl+F 聚焦筛选 · Ctrl+M 多父合并"
      },
      en: {
        tab: "1. Commit Graph & Context Menu",
        kind: "Real Screenshot",
        title: "Commit Graph DAG, Revset Presets & Node Context Menu",
        summary: "Inspect commit topology, the prominent Current Workspace highlight, workspace chips, shortest Change ID prefixes, immutable markers, and merged local/remote tag sync status in one view.",
        steps: [
          "Filter with revset presets, save and edit named Revsets per repository for one-click reuse, or click any hierarchical bookmark for fast snapshot-reused ancestor filtering.",
          "Manage workspaces (add/remove) and inspect Local / Remote / Local + Remote tags with direct -t remote push.",
          "Right-click or drag-and-drop rows onto a target node to run Split, Squash, Rebase, Insert Before/After, N-parent Merge, New Workspace, or Tag actions."
        ],
        cmd: "jj log -r \"all()\"  |  Shortcuts: Alt+1 Log · Ctrl+F Filter · Ctrl+M N-parent merge"
      }
    },
    {
      id: "wc",
      src: "images/usage-working-copy.svg",
      shortcut: "Alt+2 · Ctrl+K",
      zh: {
        tab: "2. 工作副本勾选拆分与压缩",
        kind: "用法示例",
        title: "按文件勾选拆分 (Split)、压缩 (Squash) 与自动吸收 (Absorb)",
        summary: "无需记住复杂参数，在工作副本视图编辑变更说明并勾选需要处理的改动文件，危险操作前都会清晰预览即将执行的 jj 命令。",
        steps: [
          "在下方文件列表中勾选要拆分或压缩的目标文件（如仅勾选 src/app.go 与 docs/notes.md）。",
          "填写变更说明后点击「提交」「保存说明」，或直接点击「拆分 / 压缩 / 自动吸收」。",
          "在弹出的二次确认对话框中核对完整 jj 命令预览后确认执行，支持随时 Ctrl+Z 撤销。"
        ],
        cmd: "jj split -r qzokvykz src/app.go docs/notes.md"
      },
      en: {
        tab: "2. Working Copy Split & Squash",
        kind: "Usage Example",
        title: "File-Checked Split, Squash, Absorb & Command Preview",
        summary: "Edit your working copy description, check specific changed files to include, and verify the generated jj command in the confirmation modal before mutating history.",
        steps: [
          "Select specific modified files in the Working Copy list (leaving scratch files unchecked).",
          "Write the commit description or trigger Commit, Describe, Split, Squash, or Absorb.",
          "Review the exact jj command preview in the confirmation dialog before running; Ctrl+Z undoes anytime."
        ],
        cmd: "jj split -r qzokvykz src/app.go docs/notes.md"
      }
    },
    {
      id: "compare",
      src: "images/usage-compare-blame.svg",
      shortcut: "Alt+3 · Ctrl+D",
      zh: {
        tab: "3. 任意版本对比与逐行归属",
        kind: "用法示例",
        title: "任意提交/书签对比、渲染预览与自定义逐行归属",
        summary: "通过 all() 全量搜索快速定位任意两条 Change ID 或书签，自由切换 Diff 源码、文档/图片渲染预览与并排预览对比，并按需开启行首归属列。",
        steps: [
          "在顶栏输入或搜索 Change ID / 书签 / Revset 选择基准与目标版本，点击 ⇄ 一键对调。",
          "在右侧工具栏切换 Diff 源码、渲染预览（Markdown / JSON / TOML / SVG / 位图）或并排预览对比。",
          "右键点击差异顶部注解提示栏，勾选开启「逐行归属信息」并自由开关 Change ID / 修改人 / 时间。"
        ],
        cmd: "jj diff --from xpmnkutv --to qzokvykz  |  快捷键：Alt+3 对比视图 · Ctrl+D 对比选中提交"
      },
      en: {
        tab: "3. Compare & Line Attribution",
        kind: "Usage Example",
        title: "Arbitrary Revision Compare, Rendered Preview & Line Attribution",
        summary: "Compare any two revisions, bookmarks, or revsets using all() search, switch between source diff and rendered previews, and inspect per-line blame right beside the code.",
        steps: [
          "Pick From/To revisions by Change ID, bookmark, or revset and swap directions with one click.",
          "Toggle Source Diff, Rendered Preview (Markdown / TOML / SVG / PNG), or Side-by-Side Preview.",
          "Right-click the annotation bar above the diff to toggle Change ID, Author, and Timestamp columns."
        ],
        cmd: "jj diff --from xpmnkutv --to qzokvykz  |  Shortcuts: Alt+3 Compare · Ctrl+D Compare selected"
      }
    },
    {
      id: "review",
      src: "images/usage-code-review.svg",
      shortcut: "refs/jjgo/review",
      zh: {
        tab: "4. 原生代码评审与 Git Ref 存储",
        kind: "用法示例",
        title: "零工作区污染的代码评审、过期比对与 Markdown 导出",
        summary: "评审记录以 Git 对象形式存放在 refs/jjgo/review 中，绝不检出到工作区；支持三态评审标记、逐文件已阅勾选、MergeGuard 自动合并同步。",
        steps: [
          "使用日志顶部的评审筛选栏按 未评审 / 待跟进 / 已确认 / 已过期 快速过滤他人提交。",
          "在右侧评审面板标记三态、勾选已阅文件、保存备注；若提交后续更新，可一键「与上次评审版本对比」。",
          "点击导出图标复制 Markdown 评审汇总，或在 Push 时同步（也可单独点击「推送评审记录」）。"
        ],
        cmd: "git ls-tree -r --name-only refs/jjgo/review  |  只读查看评审明文，切勿 checkout 到工作区"
      },
      en: {
        tab: "4. Native Code Review & Git Ref",
        kind: "Usage Example",
        title: "Zero-Pollution Git Ref Code Review, Stale Diff & Markdown Export",
        summary: "Review records live safely inside refs/jjgo/review as Git objects without touching your working copy, supporting MergeGuard auto-merge on sync.",
        steps: [
          "Filter non-self commits by Unreviewed, Pending, Confirmed, or Stale directly in the log view.",
          "Mark overall status, check off reviewed files, save notes, or compare against the last reviewed commit if stale.",
          "Export a Markdown review summary to clipboard or sync refs/jjgo/review standalone / alongside Push."
        ],
        cmd: "git ls-tree -r --name-only refs/jjgo/review  |  Read-only inspection without touching workspace"
      }
    },
    {
      id: "ops",
      src: "images/usage-ops-timetravel.svg",
      shortcut: "Alt+4 · Ctrl+Z / Ctrl+Y",
      zh: {
        tab: "5. 操作时间旅行与命令控制台",
        kind: "用法示例",
        title: "操作历史时间旅行 (op restore / revert) 与 JJ 控制台",
        summary: "Jujutsu 每次本地仓库状态变更都会生成不可变的操作记录。在操作历史视图中会自动加载全部历史直到根操作，支持按时间分页、按页跳转并折叠高频自动快照。",
        steps: [
          "进入操作历史（Alt+4），自动加载完整历史；在顶部切换全部、按天、按周或按月并过滤自动快照，在底部翻页或调整每页条数（25、50、100）。",
          "选中任意操作查看右侧 jj op show 详细变更，右键执行「恢复到此操作点」或「撤销此操作」。",
          "展开底部 JJ 命令控制台，随时核对关键变更命令、自动标注的 Change ID 前缀、耗时与退出码。"
        ],
        cmd: "jj op restore 7e1b44d0  |  jj op revert 7e1b44d0  |  Ctrl+Z 撤销 / Ctrl+Y 重做"
      },
      en: {
        tab: "5. Ops Time Travel & Console",
        kind: "Usage Example",
        title: "Operation Log Time Travel (op restore / revert) & JJ Console",
        summary: "Browse the full Jujutsu operation log down to the root operation, paginate by time bucket or page number, fold automatic snapshots, inspect jj op show diffs, and restore or revert local repository state.",
        steps: [
          "Open Operations (Alt+4) to load the full history automatically. Switch between All, Day, Week, and Month buckets, toggle snapshot visibility, and navigate pages with 25, 50, or 100 items per page.",
          "Select an operation to inspect jj op show details, or right-click to Restore or Revert.",
          "Expand the bottom JJ Command Console to review executed commands, Change ID hints, latency, and exit codes."
        ],
        cmd: "jj op restore 7e1b44d0  |  jj op revert 7e1b44d0  |  Ctrl+Z Undo / Ctrl+Y Redo"
      }
    },
    {
      id: "conflict",
      src: "images/usage-conflict-palette.svg",
      shortcut: "Ctrl+Shift+A · Ctrl+,",
      zh: {
        tab: "6. 三栏冲突解决与命令面板",
        kind: "用法示例",
        title: "三栏逐块冲突解决、全局模糊命令面板与 6 分页偏好设置",
        summary: "遇到冲突提交时直接进入三栏合并编辑器；日常高频操作可通过 Ctrl+Shift+A 命令面板直达，并在 6 分页设置中实时调校主题与字体。",
        steps: [
          "冲突视图支持一键采用己方 (:ours) / 对方 (:theirs) 或外部工具，也可在三栏视图逐块接受并保存。",
          "随时按 Ctrl+Shift+A 或 Ctrl+P 呼出全局模糊命令面板，模糊搜索视图跳转、仓库切换、书签与主题。",
          "按 Ctrl+, 打开 6 分页偏好设置，实时预览 5 套主题、字体字号与缩放比例，取消即自动回滚。"
        ],
        cmd: "Ctrl+Shift+A / Ctrl+P 命令面板  |  Ctrl+, 偏好设置  |  Ctrl+Shift+K 推送 (--dry-run 预览)"
      },
      en: {
        tab: "6. Conflict Resolver & Palette",
        kind: "Usage Example",
        title: "3-Pane Conflict Resolver, Command Palette & 6-Tab Preferences",
        summary: "Resolve conflicts block by block across Ours / Result / Theirs panes, trigger any action via the fuzzy command palette, and customize themes with live rollback.",
        steps: [
          "Resolve conflicts with :ours / :theirs / external tool shortcuts or accept blocks individually in the 3-pane editor.",
          "Press Ctrl+Shift+A or Ctrl+P for the fuzzy Command Palette across views, repos, jj actions, bookmarks, and themes.",
          "Open 6-tab Preferences (Ctrl+,) to preview themes, fonts, zoom, and jj config with instant Cancel rollback."
        ],
        cmd: "Ctrl+Shift+A / Ctrl+P Command Palette  |  Ctrl+, Preferences  |  Ctrl+Shift+K Push (--dry-run)"
      }
    }
  ];

  const SHORTCUTS = [
    { keys: "Alt+1 / 2 / 3 / 4 / 5", zh: "切换 日志图 / 工作副本 / 对比 / 操作历史 / 工作区文件 视图", en: "Switch Log / Working Copy / Compare / Operations / Workspace Files" },
    { keys: "Ctrl+Shift+A / Ctrl+P", zh: "打开全局模糊命令面板", en: "Open global fuzzy Command Palette" },
    { keys: "Ctrl+,", zh: "打开 6 分页偏好设置对话框", en: "Open 6-tab Preferences dialog" },
    { keys: "Ctrl+F", zh: "在日志视图中聚焦搜索 / Revset 输入框", en: "Focus search / Revset filter in Log view" },
    { keys: "Ctrl+S", zh: "在工作区文件视图中保存当前编辑文件", en: "Save active file in Workspace Files view" },
    { keys: "Ctrl+K", zh: "快速切换到工作副本视图", en: "Switch to Working Copy view" },
    { keys: "Ctrl+N", zh: "基于当前选中提交新建变更 (jj new)", en: "Create new change from selected revision (jj new)" },
    { keys: "Ctrl+M", zh: "图谱选中两个及以上提交后打开创建多父合并提交对话框", en: "Open N-parent Merge dialog after selecting two or more commits in graph" },
    { keys: "Ctrl+D", zh: "对比已选中的两条记录或打开对比基准", en: "Compare two selected revisions or open Compare view" },
    { keys: "Ctrl+T", zh: "抓取全部远端更新 (jj git fetch --all-remotes)", en: "Fetch all remotes (jj git fetch --all-remotes)" },
    { keys: "Ctrl+Shift+K", zh: "打开推送对话框（含 jj git push --dry-run 预览）", en: "Open Push dialog with jj git push --dry-run preview" },
    { keys: "Ctrl+Z", zh: "撤销上一步本地操作 (jj undo)", en: "Undo previous local operation (jj undo)" },
    { keys: "Ctrl+Y / Ctrl+Shift+Z", zh: "重做本地操作 (jj redo)", en: "Redo local operation (jj redo)" },
    { keys: "F5", zh: "刷新当前仓库状态", en: "Refresh current repository state" }
  ];

  const CODE_SNIPPETS = {
    run: `# 开发模式直接运行 (Windows / macOS / Linux)
make run
# 或显式指定 tag：
go run -tags mygo_nowebview .`,
    build: `# 构建标准二进制到 build/jjgo(.exe)
make build

# 构建无控制台窗口的 Windows GUI 程序
make build-gui

# 通过 MyGo 工具链打包桌面应用
make package`,
    test: `# 运行全部测试
make test

# 分类测试：核心模块 / jj CLI 集成 / 无头 UI 回归
make test-core
make test-jj
make test-ui

# MyGo UI 生命周期静态检查 + 测试 + 构建
make check`,
    review: `# 只读查看 refs/jjgo/review 明文（零工作区副作用）
jj git root
git ls-tree -r --name-only refs/jjgo/review
git show refs/jjgo/review:<reviewerKey>/<ChangeID>.json
git log --stat refs/jjgo/review`
  };

  let state = {
    lang: "zh",
    theme: "jetbrains-dark",
    hotspot: 0,
    example: 0,
    codeTab: "run",
    lightboxOpen: false,
    lightboxIndex: 0
  };

  const $ = (id) => document.getElementById(id);

  function readSavedTheme() {
    try {
      const saved = localStorage.getItem("jjgo_site_theme");
      if (saved && THEMES[saved]) return saved;
    } catch (_) {}
    return "jetbrains-dark";
  }

  function saveTheme(id) {
    try {
      localStorage.setItem("jjgo_site_theme", id);
    } catch (_) {}
  }

  function applyTheme(id) {
    if (!THEMES[id]) return;
    state.theme = id;
    document.documentElement.setAttribute("data-theme", id);
    $("themeSelect").value = id;
    saveTheme(id);
    renderThemesSection();
  }

  function applyLang(lang) {
    state.lang = lang;
    document.documentElement.lang = lang === "zh" ? "zh-Hans" : "en";
    $("langToggle").textContent = lang === "zh" ? "EN" : "中文";
    const dict = I18N[lang];
    document.querySelectorAll("[data-i18n]").forEach((el) => {
      const key = el.getAttribute("data-i18n");
      if (dict[key] !== undefined) el.textContent = dict[key];
    });
    $("shortcutSearch").placeholder = dict["shortcuts.placeholder"];
    renderHotspot(state.hotspot);
    renderExample(state.example);
    renderShortcuts();
  }

  function renderHotspot(idx) {
    state.hotspot = idx;
    const list = HOTSPOTS[state.lang];
    const item = list[idx];
    document.querySelectorAll(".hotspot-pin").forEach((btn) => {
      btn.classList.toggle("active", Number(btn.dataset.hotspot) === idx);
    });
    const pills = $("hotspotPills").querySelectorAll(".hotspot-pill");
    pills.forEach((pill, i) => {
      pill.textContent = list[i].pill;
      pill.classList.toggle("active", i === idx);
    });
    $("hotspotTitle").textContent = item.title;
    $("hotspotDesc").textContent = item.desc;
  }

  function renderExample(idx) {
    state.example = (idx + EXAMPLES.length) % EXAMPLES.length;
    const ex = EXAMPLES[state.example];
    const copy = ex[state.lang];

    const tabsWrap = $("exampleTabs");
    tabsWrap.innerHTML = "";
    EXAMPLES.forEach((item, i) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "example-tab" + (i === state.example ? " active" : "");
      btn.textContent = item[state.lang].tab;
      btn.addEventListener("click", () => renderExample(i));
      tabsWrap.appendChild(btn);
    });

    const img = $("exampleMainImg");
    img.src = ex.src;
    img.alt = copy.title;
    $("exampleKind").textContent = copy.kind;
    $("exampleShortcut").textContent = ex.shortcut;
    $("exampleTitle").textContent = copy.title;
    $("exampleSummary").textContent = copy.summary;
    $("exampleCmd").textContent = copy.cmd;
    $("exampleCounter").textContent = `${state.example + 1} / ${EXAMPLES.length}`;

    const stepsEl = $("exampleSteps");
    stepsEl.innerHTML = "";
    copy.steps.forEach((text, i) => {
      const li = document.createElement("li");
      const num = document.createElement("span");
      num.className = "step-num";
      num.textContent = String(i + 1);
      const span = document.createElement("span");
      span.textContent = text;
      li.append(num, span);
      stepsEl.appendChild(li);
    });

    const thumbsWrap = $("exampleThumbs");
    thumbsWrap.innerHTML = "";
    EXAMPLES.forEach((item, i) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "thumb-card" + (i === state.example ? " active" : "");
      const thumbImg = document.createElement("img");
      thumbImg.src = item.src;
      thumbImg.alt = item[state.lang].title;
      thumbImg.loading = "lazy";
      const label = document.createElement("span");
      label.textContent = item[state.lang].tab;
      btn.append(thumbImg, label);
      btn.addEventListener("click", () => renderExample(i));
      thumbsWrap.appendChild(btn);
    });
  }

  function renderThemesSection() {
    const cardsWrap = $("themeCards");
    cardsWrap.innerHTML = "";
    Object.entries(THEMES).forEach(([id, t]) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "theme-card" + (id === state.theme ? " active" : "");

      const preview = document.createElement("div");
      preview.className = "theme-swatch-preview";
      preview.style.background = t.bg;

      const miniCard = document.createElement("span");
      miniCard.style.cssText = `padding:3px 7px;border-radius:5px;background:${t.surface};color:${t.text};font-size:11px;font-weight:700;`;
      miniCard.textContent = "Aa";

      const dots = document.createElement("div");
      dots.className = "swatch-dots";
      [t.accent, t.lanes[1], t.lanes[2], t.lanes[3]].forEach((hex) => {
        const dot = document.createElement("i");
        dot.style.background = hex;
        dots.appendChild(dot);
      });

      preview.append(miniCard, dots);

      const title = document.createElement("strong");
      title.style.fontSize = "0.9rem";
      title.textContent = t.name;

      const meta = document.createElement("span");
      meta.className = "mono";
      meta.style.cssText = "font-size:0.75rem;color:var(--text-muted);";
      meta.textContent = `${t.bg} · ${t.accent}`;

      btn.append(preview, title, meta);
      btn.addEventListener("click", () => applyTheme(id));
      cardsWrap.appendChild(btn);
    });

    const active = THEMES[state.theme];
    $("activeThemeName").textContent = active.name;
    const lanesWrap = $("themeLanes");
    lanesWrap.innerHTML = "";
    active.lanes.forEach((hex, idx) => {
      const chip = document.createElement("span");
      chip.className = "lane-chip mono";
      const dot = document.createElement("i");
      dot.style.background = hex;
      const text = document.createElement("span");
      text.textContent = `L${idx + 1} ${hex}`;
      chip.append(dot, text);
      lanesWrap.appendChild(chip);
    });
  }

  function renderShortcuts() {
    const query = $("shortcutSearch").value.trim().toLowerCase();
    const grid = $("shortcutsGrid");
    grid.innerHTML = "";
    SHORTCUTS.forEach((sc) => {
      const desc = sc[state.lang];
      const match = !query || sc.keys.toLowerCase().includes(query) || desc.toLowerCase().includes(query);
      const row = document.createElement("div");
      row.className = "shortcut-item" + (match ? "" : " hidden");
      const text = document.createElement("span");
      text.textContent = desc;
      const key = document.createElement("kbd");
      key.textContent = sc.keys;
      row.append(text, key);
      grid.appendChild(row);
    });
  }

  function renderCodeTab(tab) {
    state.codeTab = tab;
    document.querySelectorAll("[data-code-tab]").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.codeTab === tab);
    });
    $("codeBlock").textContent = CODE_SNIPPETS[tab];
  }

  function openLightbox(index) {
    state.lightboxOpen = true;
    state.lightboxIndex = (index + EXAMPLES.length) % EXAMPLES.length;
    updateLightbox();
    $("lightbox").classList.add("open");
    document.body.style.overflow = "hidden";
  }

  function closeLightbox() {
    state.lightboxOpen = false;
    $("lightbox").classList.remove("open");
    document.body.style.overflow = "";
  }

  function updateLightbox() {
    const ex = EXAMPLES[state.lightboxIndex];
    const copy = ex[state.lang];
    $("lbTitle").textContent = copy.title;
    $("lbImg").src = ex.src;
    $("lbImg").alt = copy.title;
    $("lbCaption").textContent = copy.summary;
    $("lbCounter").textContent = `${state.lightboxIndex + 1} / ${EXAMPLES.length}`;
  }

  function init() {
    applyTheme(readSavedTheme());
    applyLang("zh");
    renderCodeTab("run");

    $("themeSelect").addEventListener("change", (e) => applyTheme(e.target.value));
    $("langToggle").addEventListener("click", () => applyLang(state.lang === "zh" ? "en" : "zh"));

    document.querySelectorAll("[data-hotspot]").forEach((el) => {
      el.addEventListener("click", () => renderHotspot(Number(el.dataset.hotspot)));
    });

    $("prevExample").addEventListener("click", () => renderExample(state.example - 1));
    $("nextExample").addEventListener("click", () => renderExample(state.example + 1));

    $("heroScreenshot").addEventListener("click", () => openLightbox(0));
    $("heroZoomBtn").addEventListener("click", () => openLightbox(0));
    $("exampleMainImg").addEventListener("click", () => openLightbox(state.example));
    $("exampleZoomBtn").addEventListener("click", () => openLightbox(state.example));

    $("lbClose").addEventListener("click", closeLightbox);
    $("lbPrev").addEventListener("click", () => {
      state.lightboxIndex = (state.lightboxIndex - 1 + EXAMPLES.length) % EXAMPLES.length;
      updateLightbox();
    });
    $("lbNext").addEventListener("click", () => {
      state.lightboxIndex = (state.lightboxIndex + 1) % EXAMPLES.length;
      updateLightbox();
    });
    $("lightbox").addEventListener("click", (e) => {
      if (e.target === $("lightbox")) closeLightbox();
    });

    document.addEventListener("keydown", (e) => {
      if (!state.lightboxOpen) return;
      if (e.key === "Escape") closeLightbox();
      if (e.key === "ArrowLeft") $("lbPrev").click();
      if (e.key === "ArrowRight") $("lbNext").click();
    });

    $("shortcutSearch").addEventListener("input", renderShortcuts);

    document.querySelectorAll("[data-code-tab]").forEach((btn) => {
      btn.addEventListener("click", () => renderCodeTab(btn.dataset.codeTab));
    });

    $("copyCodeBtn").addEventListener("click", async () => {
      const btn = $("copyCodeBtn");
      try {
        await navigator.clipboard.writeText(CODE_SNIPPETS[state.codeTab]);
        btn.textContent = I18N[state.lang]["action.copied"];
        setTimeout(() => {
          btn.textContent = I18N[state.lang]["action.copy"];
        }, 1600);
      } catch (_) {}
    });
  }

  init();
})();
