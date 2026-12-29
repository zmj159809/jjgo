# 用局域网里的 Mac 打包

使用现有的 Mac 登录账号和 SSH 配置。Mac 不需要克隆 jjgo、安装 jj 或常驻运行构建服务。每次发布只在 Linux 或 Windows 上操作。

## 首次设置

1. 在 Apple Silicon Mac 上打开「系统设置 → 通用 → 共享 → 远程登录」，允许你的账号登录。无需开启完全磁盘访问或配置公网端口转发。
2. Mac 安装命令行工具（`xcode-select --install`）和原生 arm64 Go 1.27.3+。脚本会补充 `~/.g/go/bin`、`/usr/local/go/bin`、`/opt/homebrew/bin` 和 `/usr/local/bin`。
3. 在 Linux 或 Windows 上用平常的 SSH 方式测试连接，首次连接核对主机指纹。默认使用 SSH 别名 `mac`。

```sh
ssh mac 'uname -sm'
```

预期输出为 `Darwin arm64`。支持常规 SSH 密码或密钥登录。SSH 会话使用该账号的正常权限，构建脚本也以该身份执行，请只构建可信的代码。

## 发布

Linux 或 Windows 需要 Go、jj、Git、OpenSSH（Windows 可使用系统自带的 `ssh.exe`）和 NSIS 的 `makensis`。在 `.env.release.local` 中将 `MYGO_UPDATER_PRIVATE_KEY_FILE` 指向仓库外与 `mygo.json` 公钥配对的 Ed25519 更新私钥。先用 `jj status` 核对当前快照，再从仓库根目录运行以下命令。

```sh
make release-all
(cd build/release && sha256sum -c SHA256SUMS)
```

使用其他 SSH 目标时运行 `make release-all MACOS_SSH=user@mac.local`。

- 宿主机将当前无冲突的 `jj @` 快照发给 Mac，包括已跟踪的工作副本改动。无需推送到 GitHub。仓库历史、被忽略的本地配置和构建目录不随快照传输。请勿把密钥加入版本控制。
- Mac 在临时目录编译并验证原始应用、便携 ZIP、更新包和 DMG 内的 ad-hoc 签名。日志通过 SSH 显示在宿主机终端，产物通过同一连接返回。每次在 Mac 系统临时目录中新建独立的 `jjgo-build.*` 目录，存放源码、产物和 Go 编译临时文件。回传完成或构建失败退出时自动清理。
- 宿主机检查快照是否变化，校验下载文件，合并并签名三端发布包。只上传 `build/release/SHA256SUMS` 和其中列出的文件。此命令不会自动上传。发布前建议在 Mac 打开最终的 DMG 检查窗口。

如果报告 tar 格式错误，检查 Mac 的非交互式 shell 启动脚本是否向标准输出打印了欢迎信息。标准输出用于传输归档。

## Go 缓存

`make release-all` 默认在 Mac 的 `~/Library/Caches/jjgo-macbuilder/` 保留 Go 缓存。后续构建复用 `go-build/` 中的编译结果和 `mod/` 中的依赖源码。

运行 `make release-all MACOS_KEEP_CACHE=0` 时，本次构建使用临时缓存，已有的持久缓存会保留。需要释放空间时，等所有构建结束后，在 Mac 的访达中用「前往文件夹」打开 `~/Library/Caches/`，只移除 `jjgo-macbuilder` 文件夹。
