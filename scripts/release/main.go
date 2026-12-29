package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const (
	envUpdaterPrivateKey     = "MYGO_UPDATER_PRIVATE_KEY"
	envUpdaterPrivateKeyFile = "MYGO_UPDATER_PRIVATE_KEY_FILE"
)

type mygoManifest struct {
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	Version    string `json:"version"`
	Out        string `json:"out"`
	Identifier string `json:"identifier"`
	Updates    struct {
		PublicKey string `json:"publicKey"`
		GitHub    string `json:"github"`
		TagPrefix string `json:"tagPrefix"`
		URL       string `json:"url"`
	} `json:"updates"`
}

type releaseArtifact struct {
	Name   string
	Path   string
	Size   int64
	SHA256 string
}

type releaseOptions struct {
	manifest        mygoManifest
	version         string
	macOSReleaseDir string
	macOSSSH        bool
	targets         []string
	buildDir        string
	outDir          string
	tags            string
	skipInstaller   bool
	packageOnly     bool
	envFile         string
	requireSigning  bool
}

type goFlag struct{ raw, value string }

type zipSource struct {
	Src  string
	Name string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "release failed: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	// 1. 解析命令行参数并读取 mygo.json 构建清单。
	opts, err := parseReleaseOptions(args)
	if err != nil {
		return err
	}

	// 2. 环境变量也能启用签名，必须先解析，再校验本机构建和签名边界。
	signingKey, err := resolveSigningKey(opts.envFile, os.Getenv, opts.requireSigning)
	if err != nil {
		return err
	}
	opts.requireSigning = signingKey != ""
	if err := validateReleaseTargets(opts); err != nil {
		return err
	}
	if !opts.packageOnly {
		if err := validateOutputDir(opts.outDir, opts.buildDir, opts.targets); err != nil {
			return err
		}
	}

	var revision string
	if opts.macOSSSH {
		revision, err = releaseRevision()
		if err != nil {
			return err
		}
		dir, err := os.MkdirTemp("", "jjgo-mac-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		opts.macOSReleaseDir = dir
		if err := fetchMacOS(opts, revision); err != nil {
			return err
		}
		if err := checkRevision(revision); err != nil {
			return err
		}
	}

	// 3. 仅对本地构建的目标执行 mygo build。
	localTargets := opts.targets
	if opts.macOSReleaseDir != "" {
		localTargets = slices.DeleteFunc(slices.Clone(opts.targets), func(target string) bool {
			return strings.HasPrefix(target, "darwin/")
		})
	}
	if len(localTargets) > 0 {
		if err := runMyGoBuild(opts.version, strings.Join(localTargets, ","), opts.buildDir, opts.tags, opts.skipInstaller, signingKey); err != nil || opts.packageOnly {
			return err
		}
	}

	if opts.macOSSSH {
		if err := checkRevision(revision); err != nil {
			return err
		}
	}

	// 4. 二次校验输出目录，收集产物、生成 SHA256SUMS 并原子发布。
	entries, sumsName, err := packageAndPublishRelease(opts, signingKey)
	if err != nil {
		return err
	}

	// 5. 输出发布产物摘要。
	printReleaseSummary(opts.outDir, opts.version, entries, sumsName)
	return nil
}

func parseReleaseOptions(args []string) (releaseOptions, error) {
	fsFlags := flag.NewFlagSet("release", flag.ContinueOnError)
	versionFlag := fsFlags.String("version", "", "release version (leading v is trimmed; defaults to mygo.json version)")
	platformFlag := fsFlags.String("platform", "", "comma-separated GOOS/GOARCH targets (defaults to host GOOS/GOARCH)")
	buildDirFlag := fsFlags.String("build-dir", "build", "intermediate mygo build output directory")
	outDirFlag := fsFlags.String("out", "", "GitHub Release artifact output directory (defaults to <build-dir>/release)")
	tagsFlag := fsFlags.String("tags", "mygo_nowebview", "Go build tags merged into GOFLAGS for mygo build")
	skipInstaller := fsFlags.Bool("skip-installer", false, "skip building the Windows NSIS installer")
	packageOnly := fsFlags.Bool("package-only", false, "run go tool mygo build only without creating release archives or SHA256SUMS")
	envFileFlag := fsFlags.String("env-file", "", "optional local env file providing MYGO_UPDATER_PRIVATE_KEY or MYGO_UPDATER_PRIVATE_KEY_FILE")
	macOSReleaseDir := fsFlags.String("macos-release-dir", "", "import a native macOS release for darwin targets and sign its update locally (requires -require-signing)")
	macOSSSH := fsFlags.Bool("macos-ssh", false, "build the current jj snapshot over SSH on MACOS_SSH (default mac)")
	requireSigning := fsFlags.Bool("require-signing", false, "fail if no signing key is configured or update manifests are not produced")
	if err := fsFlags.Parse(args); err != nil {
		return releaseOptions{}, err
	}

	manifest, err := readMyGoManifest("mygo.json")
	if err != nil {
		return releaseOptions{}, err
	}

	ver := resolveVersion(*versionFlag, manifest.Version)
	if ver == "" {
		return releaseOptions{}, fmt.Errorf("version is required (set in mygo.json or pass -version)")
	}

	platforms := strings.TrimSpace(*platformFlag)
	if platforms == "" {
		platforms = runtime.GOOS + "/" + runtime.GOARCH
	}

	buildDir := strings.TrimSpace(*buildDirFlag)
	if buildDir == "" {
		buildDir = strings.TrimSpace(manifest.Out)
	}
	if buildDir == "" {
		buildDir = "build"
	}

	outDir := strings.TrimSpace(*outDirFlag)
	if outDir == "" {
		outDir = filepath.Join(buildDir, "release")
	}

	return releaseOptions{
		manifest:        manifest,
		version:         ver,
		macOSReleaseDir: strings.TrimSpace(*macOSReleaseDir),
		macOSSSH:        *macOSSSH,
		targets:         splitPlatforms(platforms),
		buildDir:        buildDir,
		outDir:          outDir,
		tags:            strings.TrimSpace(*tagsFlag),
		skipInstaller:   *skipInstaller,
		packageOnly:     *packageOnly,
		envFile:         strings.TrimSpace(*envFileFlag),
		requireSigning:  *requireSigning,
	}, nil
}

func validateReleaseTargets(opts releaseOptions) error {
	windows, darwin := false, false
	for _, target := range opts.targets {
		goos, arch, ok := strings.Cut(target, "/")
		if !ok || goos == "" || arch == "" || strings.ContainsAny(goos+arch, `/\\:.`) ||
			(!opts.packageOnly && goos != "windows" && goos != "darwin" && goos != "linux") {
			return fmt.Errorf("invalid release platform %q", target)
		}
		if opts.macOSSSH && goos == "darwin" && arch != "arm64" {
			return errors.New("-macos-ssh only supports darwin/arm64")
		}
		windows = windows || goos == "windows"
		darwin = darwin || goos == "darwin"
	}
	if len(opts.targets) == 0 {
		return fmt.Errorf("at least one release platform is required")
	}
	if opts.macOSSSH {
		if (runtime.GOOS != "linux" && runtime.GOOS != "windows") || opts.macOSReleaseDir != "" || !opts.requireSigning || opts.packageOnly ||
			!darwin ||
			opts.version != resolveVersion("", opts.manifest.Version) {
			return errors.New("-macos-ssh requires Linux or Windows, signed darwin/arm64 releases at the mygo.json version and no -macos-release-dir")
		}
	}
	if opts.macOSReleaseDir != "" && (!darwin || !opts.requireSigning || opts.packageOnly) {
		return errors.New("-macos-release-dir needs a darwin target and -require-signing, without -package-only")
	}
	if darwin && opts.requireSigning && runtime.GOOS != "darwin" && opts.macOSReleaseDir == "" && !opts.macOSSSH {
		return errors.New("signed macOS releases require a native macOS build: provide -macos-release-dir")
	}
	if windows && !opts.skipInstaller && runtime.GOOS != "windows" {
		if _, err := exec.LookPath("makensis"); err != nil {
			return fmt.Errorf("Windows installer requires makensis (use -skip-installer for portable packages): %w", err)
		}
	}
	return nil
}

func packageAndPublishRelease(opts releaseOptions, signingKey string) ([]releaseArtifact, string, error) {
	if err := validateOutputDir(opts.outDir, opts.buildDir, opts.targets); err != nil {
		return nil, "", err
	}
	slug := resolveSlug(opts.manifest)
	if !filepath.IsLocal(slug) || !filepath.IsLocal(opts.version) || strings.ContainsAny(slug+opts.version, `/\\`) {
		return nil, "", fmt.Errorf("invalid release slug or version")
	}
	if err := os.MkdirAll(opts.outDir, 0o755); err != nil {
		return nil, "", fmt.Errorf("create release dir %s: %w", opts.outDir, err)
	}
	staging, err := os.MkdirTemp(opts.outDir, ".release-*")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(staging)

	var artifacts []string
	for _, target := range opts.targets {
		goos, goarch, _ := strings.Cut(target, "/")
		if goos == "darwin" && opts.macOSReleaseDir != "" {
			files, err := importMacOSRelease(opts, goarch, staging, signingKey)
			if err != nil {
				return nil, "", err
			}
			artifacts = append(artifacts, files...)
			continue
		}
		stageDir := filepath.Join(opts.buildDir, goos+"-"+goarch)
		targetArtifacts, err := collectTargetArtifacts(opts.manifest.Name, slug, opts.version, goos, goarch, stageDir, staging, opts.skipInstaller)
		if err != nil {
			return nil, "", err
		}
		artifacts = append(artifacts, targetArtifacts...)
	}
	if len(artifacts) == 0 {
		return nil, "", fmt.Errorf("no release artifacts were produced in %s", opts.outDir)
	}

	slices.Sort(artifacts)
	artifacts = slices.Compact(artifacts)
	if err := verifyUpdates(opts, staging); err != nil {
		return nil, "", err
	}
	sumsPath, entries, err := writeSHA256SUMS(staging, artifacts)
	if err != nil {
		return nil, "", err
	}
	if err := publishArtifacts(staging, opts.outDir, append(artifacts, sumsPath)); err != nil {
		return nil, "", err
	}
	return entries, filepath.Base(sumsPath), nil
}

func printReleaseSummary(outDir, ver string, entries []releaseArtifact, sumsName string) {
	fmt.Printf("\nGitHub Release artifacts ready in %s (version %s):\n", outDir, ver)
	for _, e := range entries {
		fmt.Printf("  %-44s %10d bytes  sha256:%s\n", e.Name, e.Size, e.SHA256)
	}
	fmt.Printf("  %-44s checksum manifest\n", sumsName)
}

func publishArtifacts(staging, outDir string, sources []string) error {
	backups := make(map[string]string, len(sources))
	for _, src := range sources {
		name := filepath.Base(src)
		dst := filepath.Join(outDir, name)
		info, err := os.Lstat(dst)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("cannot replace release artifact %q", dst)
		}
		backup := filepath.Join(staging, "previous-"+name)
		if err := copyFile(dst, backup, info.Mode().Perm()); err != nil {
			return fmt.Errorf("preserve previous release artifact %q: %w", dst, err)
		}
		backups[dst] = backup
	}
	var published []string
	for _, src := range sources {
		dst := filepath.Join(outDir, filepath.Base(src))
		if err := os.Rename(src, dst); err != nil {
			publishErr := fmt.Errorf("publish release artifact %q: %w", dst, err)
			for _, replaced := range slices.Backward(published) {
				if backup := backups[replaced]; backup != "" {
					publishErr = errors.Join(publishErr, os.Rename(backup, replaced))
				} else {
					publishErr = errors.Join(publishErr, os.Remove(replaced))
				}
			}
			return publishErr
		}
		published = append(published, dst)
	}
	return nil
}

func runMyGoBuild(version, platforms, buildDir, tags string, skipInstaller bool, signingKey string) error {
	args := []string{"tool", "mygo", "build", "-version", version, "-platform", platforms, "-o", buildDir}
	if skipInstaller {
		args = append(args, "-skip-installer")
	}
	cmd := exec.Command("go", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	goFlags, err := mergeGoFlagsTags(os.Getenv("GOFLAGS"), tags)
	if err != nil {
		return err
	}
	env := os.Environ()
	filtered := make([]string, 0, len(env)+2)
	for _, kv := range env {
		upper := strings.ToUpper(kv)
		if strings.HasPrefix(upper, "GOFLAGS=") ||
			strings.HasPrefix(upper, envUpdaterPrivateKey+"=") ||
			strings.HasPrefix(upper, envUpdaterPrivateKeyFile+"=") {
			continue
		}
		filtered = append(filtered, kv)
	}
	if goFlags != "" {
		filtered = append(filtered, "GOFLAGS="+goFlags)
	}
	if signingKey != "" {
		filtered = append(filtered, envUpdaterPrivateKey+"="+signingKey)
	}
	cmd.Env = filtered

	fmt.Printf("Running: go %s\n", strings.Join(args, " "))
	return cmd.Run()
}

func mergeGoFlagsTags(existing, tags string) (string, error) {
	tags = strings.TrimSpace(tags)
	if tags == "" {
		return strings.TrimSpace(existing), nil
	}
	fields, err := splitGoFlags(existing)
	if err != nil {
		return "", err
	}
	var out []string
	merged := false
	for i := 0; i < len(fields); i++ {
		f := fields[i].value
		if v, ok := strings.CutPrefix(f, "-tags="); ok {
			out = append(out, "-tags="+combineTagLists(v, tags))
			merged = true
			continue
		}
		if f == "-tags" && i+1 < len(fields) {
			out = append(out, "-tags="+combineTagLists(fields[i+1].value, tags))
			i++
			merged = true
			continue
		}
		out = append(out, fields[i].raw)
	}
	if !merged {
		out = append(out, "-tags="+combineTagLists("", tags))
	}
	return strings.Join(out, " "), nil
}

// Go accepts quotes around an entire GOFLAGS argument, with no escape processing.
func splitGoFlags(s string) ([]goFlag, error) {
	const space = " \t\r\n"
	var flags []goFlag
	for s = strings.TrimLeft(s, space); s != ""; s = strings.TrimLeft(s, space) {
		if s[0] == '\'' || s[0] == '"' {
			end := strings.IndexByte(s[1:], s[0]) + 1
			if end == 0 {
				return nil, fmt.Errorf("unterminated quote in GOFLAGS")
			}
			flags = append(flags, goFlag{s[:end+1], s[1:end]})
			s = s[end+1:]
			continue
		}
		end := strings.IndexAny(s, space)
		if end < 0 {
			end = len(s)
		}
		flags = append(flags, goFlag{s[:end], s[:end]})
		s = s[end:]
	}
	return flags, nil
}

func combineTagLists(a, b string) string {
	seen := map[string]struct{}{}
	var out []string
	for _, raw := range []string{a, b} {
		for _, item := range strings.Fields(strings.ReplaceAll(raw, ",", " ")) {
			t := strings.TrimSpace(item)
			if t == "" {
				continue
			}
			if _, ok := seen[t]; ok {
				continue
			}
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	return strings.Join(out, ",")
}

func resolveSigningKey(envFile string, lookup func(string) string, requireSigning bool) (string, error) {
	if key := strings.TrimSpace(lookup(envUpdaterPrivateKey)); key != "" {
		return key, nil
	}
	if keyFile := strings.TrimSpace(lookup(envUpdaterPrivateKeyFile)); keyFile != "" {
		return readSigningKeyFile(keyFile)
	}
	missingEnvFile := false
	if envFile != "" {
		values, err := parseReleaseEnvFile(envFile)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				missingEnvFile = true
			} else {
				return "", err
			}
		} else {
			if key := strings.TrimSpace(values[envUpdaterPrivateKey]); key != "" {
				return key, nil
			}
			if keyFile := strings.TrimSpace(values[envUpdaterPrivateKeyFile]); keyFile != "" {
				return readSigningKeyFile(keyFile)
			}
		}
	}
	if !requireSigning {
		return "", nil
	}
	if envFile != "" && missingEnvFile {
		return "", fmt.Errorf("signing key is required: create %s (with %s or %s) or set %s in the environment",
			envFile, envUpdaterPrivateKeyFile, envUpdaterPrivateKey, envUpdaterPrivateKey)
	}
	if envFile != "" {
		return "", fmt.Errorf("signing key is required: set %s or %s in %s or in the environment",
			envUpdaterPrivateKeyFile, envUpdaterPrivateKey, envFile)
	}
	return "", fmt.Errorf("signing key is required: set %s or %s in the environment",
		envUpdaterPrivateKeyFile, envUpdaterPrivateKey)
}

func parseReleaseEnvFile(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read env file %q: %w", path, err)
	}
	text := strings.TrimPrefix(string(raw), "\uFEFF")
	values := map[string]string{}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "export "); ok {
			line = strings.TrimSpace(rest)
		}
		key, val, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("invalid line %d in %s: expected KEY=VALUE", i+1, path)
		}
		if key != envUpdaterPrivateKey && key != envUpdaterPrivateKeyFile {
			continue
		}
		val = stripMatchingQuotes(strings.TrimSpace(val))
		values[key] = strings.TrimSpace(val)
	}
	return values, nil
}

func readSigningKeyFile(path string) (string, error) {
	expanded, err := expandUserPath(strings.TrimSpace(path))
	if err != nil {
		return "", fmt.Errorf("resolve signing key path %q: %w", path, err)
	}
	raw, err := os.ReadFile(expanded)
	if err != nil {
		return "", fmt.Errorf("read signing key file %q: %w", expanded, err)
	}
	key := strings.TrimSpace(string(raw))
	if key == "" {
		return "", fmt.Errorf("signing key file %q is empty", expanded)
	}
	return key, nil
}

func collectTargetArtifacts(appName, slug, ver, goos, goarch, stageDir, outDir string, skipInstaller bool) ([]string, error) {
	var out []string
	switch goos {
	case "windows":
		setupName := fmt.Sprintf("%s-setup-%s-%s.exe", slug, ver, goarch)
		setupSrc := filepath.Join(stageDir, setupName)
		if !skipInstaller {
			if !fileExists(setupSrc) {
				return nil, fmt.Errorf("missing Windows installer %s: install NSIS (makensis) or use -skip-installer for portable packages", setupSrc)
			}
			setupDst := filepath.Join(outDir, fmt.Sprintf("%s-%s-windows-%s-setup.exe", slug, ver, goarch))
			if err := copyFile(setupSrc, setupDst, 0o755); err != nil {
				return nil, err
			}
			out = append(out, setupDst)
		}

		exeSrc := filepath.Join(stageDir, slug+".exe")
		if !fileExists(exeSrc) {
			return nil, fmt.Errorf("missing Windows binary %s", exeSrc)
		}
		portableZip := filepath.Join(outDir, fmt.Sprintf("%s-%s-windows-%s-portable.zip", slug, ver, goarch))
		entries := []zipSource{{Src: exeSrc, Name: slug + ".exe"}}
		if fileExists("README.md") {
			entries = append(entries, zipSource{Src: "README.md", Name: "README.md"})
		}
		if err := writePortableZip(portableZip, entries); err != nil {
			return nil, err
		}
		out = append(out, portableZip)

	case "darwin":
		// A keyless MyGo build on macOS omits the update tarball. Archive
		// the signed bundle before Actions can strip modes and symlinks.
		archive := fmt.Sprintf("%s-%s-darwin-%s.tar.gz", slug, ver, goarch)
		if runtime.GOOS == "darwin" && !fileExists(filepath.Join(stageDir, archive)) {
			dst := filepath.Join(outDir, archive)
			cmd := exec.Command("/usr/bin/tar", "-czf", dst, "-C", stageDir, appName+".app")
			cmd.Env = append(os.Environ(), "COPYFILE_DISABLE=1")
			if output, err := cmd.CombinedOutput(); err != nil {
				return nil, fmt.Errorf("archive macOS bundle: %w: %s", err, output)
			}
			out = append(out, dst)
		}
		dmgs, _ := filepath.Glob(filepath.Join(stageDir, "*.dmg"))
		for _, dmg := range dmgs {
			dst := filepath.Join(outDir, fmt.Sprintf("%s-%s-darwin-%s.dmg", slug, ver, goarch))
			if err := copyFile(dmg, dst, 0o644); err != nil {
				return nil, err
			}
			out = append(out, dst)
		}
		appBundle := filepath.Join(stageDir, appName+".app")
		if info, err := os.Stat(appBundle); err == nil && info.IsDir() {
			portableZip := filepath.Join(outDir, fmt.Sprintf("%s-%s-darwin-%s-portable.zip", slug, ver, goarch))
			if err := writeDirZip(portableZip, appBundle, appName+".app", "README.md"); err != nil {
				return nil, err
			}
			out = append(out, portableZip)
		}

	case "linux":
		if pkg := filepath.Join(stageDir, "PKGBUILD"); fileExists(pkg) {
			// MyGo's recipe needs the icons next to the separately published tarball.
			sources := []zipSource{{Src: pkg, Name: "PKGBUILD"}}
			icons, err := filepath.Glob(filepath.Join(stageDir, slug+"-*[0-9]x[0-9]*.png"))
			if err != nil {
				return nil, err
			}
			for _, icon := range icons {
				sources = append(sources, zipSource{Src: icon, Name: filepath.Base(icon)})
			}
			recipe := filepath.Join(outDir, fmt.Sprintf("%s-%s-linux-%s-PKGBUILD.zip", slug, ver, goarch))
			if err := writePortableZip(recipe, sources); err != nil {
				return nil, err
			}
			out = append(out, recipe)
		}
		for _, pattern := range []string{"*.deb", "*.rpm"} {
			matches, _ := filepath.Glob(filepath.Join(stageDir, pattern))
			for _, src := range matches {
				dst := filepath.Join(outDir, filepath.Base(src))
				if err := copyFile(src, dst, 0o644); err != nil {
					return nil, err
				}
				out = append(out, dst)
			}
		}
	}

	updateArtifacts, err := collectUpdateArtifacts(goos, goarch, stageDir, outDir)
	if err != nil {
		return nil, err
	}
	out = append(out, updateArtifacts...)
	return out, nil
}

// collectUpdateArtifacts 收集 MyGo 生成的归档、签名更新清单与增量补丁。
func collectUpdateArtifacts(goos, goarch, stageDir, outDir string) ([]string, error) {
	patterns := []string{
		fmt.Sprintf("update-%s-%s.json", goos, goarch),
		"*.tar.gz",
		"*.delta",
	}
	var out []string
	seen := map[string]struct{}{}
	for _, pattern := range patterns {
		matches, _ := filepath.Glob(filepath.Join(stageDir, pattern))
		slices.Sort(matches)
		for _, src := range matches {
			name := filepath.Base(src)
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			dst := filepath.Join(outDir, name)
			if err := copyFile(src, dst, 0o644); err != nil {
				return nil, err
			}
			out = append(out, dst)
		}
	}
	return out, nil
}

func writePortableZip(zipPath string, sources []zipSource) error {
	f, err := os.Create(zipPath)
	if err != nil {
		return fmt.Errorf("create zip %s: %w", zipPath, err)
	}
	zw := zip.NewWriter(f)
	for _, src := range sources {
		if err := addFileToZip(zw, src.Src, src.Name); err != nil {
			_ = zw.Close()
			_ = f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func writeDirZip(zipPath, srcDir, bundleRootName, extraFile string) error {
	f, err := os.Create(zipPath)
	if err != nil {
		return fmt.Errorf("create zip %s: %w", zipPath, err)
	}
	zw := zip.NewWriter(f)
	err = filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		return addFileToZip(zw, path, filepath.ToSlash(filepath.Join(bundleRootName, rel)))
	})
	if err == nil && extraFile != "" && fileExists(extraFile) {
		err = addFileToZip(zw, extraFile, filepath.Base(extraFile))
	}
	if err != nil {
		_ = zw.Close()
		_ = f.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func addFileToZip(zw *zip.Writer, srcPath, archiveName string) error {
	info, err := os.Lstat(srcPath)
	if err != nil {
		return fmt.Errorf("stat %s: %w", srcPath, err)
	}
	hdr, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	hdr.Name = filepath.ToSlash(archiveName)
	hdr.Method = zip.Deflate
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(srcPath)
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, target)
		return err
	}
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()
	_, err = io.Copy(w, in)
	return err
}

func writeSHA256SUMS(outDir string, paths []string) (string, []releaseArtifact, error) {
	entries := make([]releaseArtifact, 0, len(paths))
	seen := map[string]struct{}{}
	for _, p := range paths {
		name := filepath.Base(p)
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		sum, size, err := fileSHA256AndSize(p)
		if err != nil {
			return "", nil, err
		}
		entries = append(entries, releaseArtifact{Name: name, Path: p, Size: size, SHA256: hex.EncodeToString(sum)})
	}
	slices.SortFunc(entries, func(a, b releaseArtifact) int {
		return strings.Compare(a.Name, b.Name)
	})

	var sb strings.Builder
	for _, e := range entries {
		fmt.Fprintf(&sb, "%s  %s\n", e.SHA256, e.Name)
	}
	sumsPath := filepath.Join(outDir, "SHA256SUMS")
	if err := os.WriteFile(sumsPath, []byte(sb.String()), 0o644); err != nil {
		return "", nil, fmt.Errorf("write %s: %w", sumsPath, err)
	}
	return sumsPath, entries, nil
}

func validateOutputDir(outDir, buildDir string, targets []string) error {
	out, err := resolvedPath(outDir)
	if err != nil {
		return err
	}
	for _, protected := range []string{".", buildDir} {
		p, err := resolvedPath(protected)
		if err != nil {
			return err
		}
		if containsPath(out, p) {
			return fmt.Errorf("release directory %q contains protected directory %q", outDir, protected)
		}
	}
	for _, target := range targets {
		stage, err := resolvedPath(filepath.Join(buildDir, strings.ReplaceAll(target, "/", "-")))
		if err != nil {
			return err
		}
		if containsPath(stage, out) || containsPath(out, stage) {
			return fmt.Errorf("release directory %q overlaps build artifacts %q", outDir, stage)
		}
	}
	return nil
}

func containsPath(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func resolvedPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err == nil || !os.IsNotExist(err) {
		return resolved, err
	}
	parent := filepath.Dir(abs)
	if parent == abs {
		return "", err
	}
	if _, err := os.Lstat(abs); !os.IsNotExist(err) {
		return "", fmt.Errorf("cannot resolve output path %q", abs)
	}
	resolved, err = resolvedPath(parent)
	return filepath.Join(resolved, filepath.Base(abs)), err
}

func readMyGoManifest(path string) (mygoManifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return mygoManifest{}, fmt.Errorf("read %s: %w", path, err)
	}
	var m mygoManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return mygoManifest{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return m, nil
}

func resolveVersion(override, fallback string) string {
	v := strings.TrimSpace(override)
	if v == "" {
		v = strings.TrimSpace(fallback)
	}
	return strings.TrimPrefix(v, "v")
}

func resolveSlug(m mygoManifest) string {
	if s := strings.TrimSpace(m.Slug); s != "" {
		return s
	}
	return strings.ToLower(strings.TrimSpace(m.Name))
}

func splitPlatforms(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func stripMatchingQuotes(s string) string {
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

func expandUserPath(path string) (string, error) {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, rest), nil
	}
	if rest, ok := strings.CutPrefix(path, `~\`); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, rest), nil
	}
	return path, nil
}

func fileSHA256AndSize(path string) ([]byte, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return nil, 0, err
	}
	return h.Sum(nil), n, nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return fmt.Errorf("copy %s -> %s: %w", src, dst, err)
	}
	return out.Close()
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
