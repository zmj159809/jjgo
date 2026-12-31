package ai

import (
	"path"
	"sort"
	"strings"
)

var (
	sensitiveExactNames = map[string]struct{}{
		".env":            {},
		".netrc":          {},
		"_netrc":          {},
		".npmrc":          {},
		".pypirc":         {},
		".git-credentials": {},
		".pgpass":         {},
		".htpasswd":       {},
		"id_rsa":          {},
		"id_ed25519":      {},
		"id_ecdsa":        {},
		"id_dsa":          {},
		"id_ecdsa_sk":     {},
		"id_ed25519_sk":   {},
		"terraform.tfstate": {},
	}

	sensitiveExts = map[string]struct{}{
		".key":      {},
		".pem":      {},
		".p12":      {},
		".pfx":      {},
		".jks":      {},
		".keystore": {},
		".ppk":      {},
		".kdbx":     {},
		".ovpn":     {},
		".gpg":      {},
		".pk8":      {},
		".tfvars":   {},
		".secret":   {},
		".secrets":  {},
	}

	sensitivePathSuffixes = []string{
		".aws/credentials",
		".kube/config",
		".docker/config.json",
	}

	binaryExts = map[string]struct{}{
		".png": {}, ".jpg": {}, ".jpeg": {}, ".gif": {}, ".webp": {}, ".bmp": {},
		".ico": {}, ".tif": {}, ".tiff": {}, ".avif": {}, ".heic": {}, ".psd": {},
		".zip": {}, ".tar": {}, ".gz": {}, ".tgz": {}, ".bz2": {}, ".xz": {},
		".7z": {}, ".rar": {}, ".whl": {}, ".jar": {}, ".war": {}, ".nupkg": {},
		".dmg": {}, ".iso": {},
		".woff": {}, ".woff2": {}, ".ttf": {}, ".otf": {}, ".eot": {},
		".exe": {}, ".dll": {}, ".so": {}, ".dylib": {}, ".a": {}, ".lib": {},
		".o": {}, ".obj": {}, ".bin": {}, ".class": {}, ".wasm": {}, ".pyc": {},
		".pdf": {}, ".doc": {}, ".docx": {}, ".xls": {}, ".xlsx": {}, ".ppt": {}, ".pptx": {},
		".mp3": {}, ".wav": {}, ".flac": {}, ".ogg": {}, ".mp4": {}, ".mov": {},
		".avi": {}, ".mkv": {}, ".webm": {},
		".sqlite": {}, ".sqlite3": {}, ".db": {},
	}

	lockfileNames = map[string]struct{}{
		"go.sum":             {},
		"package-lock.json":  {},
		"pnpm-lock.yaml":     {},
		"yarn.lock":          {},
		"bun.lockb":          {},
		"bun.lock":           {},
		"cargo.lock":         {},
		"poetry.lock":        {},
		"uv.lock":            {},
		"pipfile.lock":       {},
		"composer.lock":      {},
		"gemfile.lock":       {},
		"flake.lock":         {},
		"podfile.lock":       {},
		"packages.lock.json": {},
		"shrinkwrap.yaml":    {},
		"npm-shrinkwrap.json": {},
		"mix.lock":           {},
		"pubspec.lock":       {},
		"deno.lock":          {},
	}

	testDirSegments = map[string]struct{}{
		"test":      {},
		"tests":     {},
		"__tests__": {},
		"testdata":  {},
		"spec":      {},
		"specs":     {},
		"e2e":       {},
	}

	docsExts = map[string]struct{}{
		".md":       {},
		".markdown": {},
		".mdx":      {},
		".rst":      {},
		".adoc":     {},
		".txt":      {},
		".text":     {},
		".org":      {},
		".rtf":      {},
	}

	docsBaseNames = map[string]struct{}{
		"readme":       {},
		"license":      {},
		"licence":      {},
		"notice":       {},
		"changelog":    {},
		"changes":      {},
		"contributing": {},
		"authors":      {},
		"codeowners":   {},
		"security":     {},
		"copying":      {},
	}

	configExactNames = map[string]struct{}{
		"makefile":            {},
		"gnumakefile":         {},
		"dockerfile":          {},
		"containerfile":       {},
		"justfile":            {},
		"procfile":            {},
		"rakefile":            {},
		"gemfile":             {},
		"cargo.toml":          {},
		"go.mod":              {},
		"go.work":             {},
		"pyproject.toml":      {},
		"setup.cfg":           {},
		"package.json":        {},
		"tsconfig.json":       {},
		"jsconfig.json":       {},
		"mygo.json":           {},
		"cmakelists.txt":      {},
		"build":               {},
		"build.bazel":         {},
		"workspace":           {},
		"meson.build":         {},
		"vagrantfile":         {},
		"jenkinsfile":         {},
		".gitignore":          {},
		".gitattributes":      {},
		".editorconfig":       {},
		".golangci.yml":       {},
		".golangci.yaml":      {},
		".eslintrc":           {},
		".eslintrc.json":      {},
		".prettierrc":         {},
		".prettierrc.json":    {},
		"docker-compose.yml":  {},
		"docker-compose.yaml": {},
		"compose.yml":         {},
		"compose.yaml":        {},
	}

	configDirSegments = map[string]struct{}{
		".github":    {},
		".gitlab":    {},
		".circleci":  {},
		".buildkite": {},
		".vscode":    {},
		".idea":      {},
	}

	configExts = map[string]struct{}{
		".json":       {},
		".jsonc":      {},
		".yaml":       {},
		".yml":        {},
		".toml":       {},
		".ini":        {},
		".cfg":        {},
		".conf":       {},
		".xml":        {},
		".properties": {},
		".gradle":     {},
		".cmake":      {},
		".mk":         {},
		".hcl":        {},
		".tf":         {},
		".nix":        {},
		".bazel":      {},
		".bzl":        {},
		".plist":      {},
		".reg":        {},
		".service":    {},
	}
)

// normalizeMatchPath standardizes path separators and casing for rule matching.
func normalizeMatchPath(p string) string {
	norm := strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	for strings.HasPrefix(norm, "./") {
		norm = strings.TrimPrefix(norm, "./")
	}
	norm = strings.TrimLeft(norm, "/")
	return strings.ToLower(norm)
}

// IsSensitivePath reports whether p matches a sensitive file path pattern that
// must never be read or disclosed by name.
func IsSensitivePath(p string) bool {
	norm := normalizeMatchPath(p)
	if norm == "" {
		return false
	}
	base := strings.TrimRight(path.Base(norm), ". ")
	if base == "" {
		return false
	}
	if _, ok := sensitiveExactNames[base]; ok {
		return true
	}
	if strings.HasPrefix(base, ".env.") || strings.HasPrefix(base, "terraform.tfstate.") {
		return true
	}
	for _, keyPrefix := range []string{"id_rsa.", "id_ed25519.", "id_ecdsa.", "id_dsa."} {
		if strings.HasPrefix(base, keyPrefix) && path.Ext(base) != ".pub" {
			return true
		}
	}
	if _, ok := sensitiveExts[path.Ext(base)]; ok {
		return true
	}
	for _, suffix := range sensitivePathSuffixes {
		if norm == suffix || strings.HasSuffix(norm, "/"+suffix) {
			return true
		}
	}
	if norm == ".gnupg" || strings.HasPrefix(norm, ".gnupg/") || strings.Contains(norm, "/.gnupg/") {
		return true
	}
	return false
}

// IsSensitiveFile reports whether either the current path or old path of file
// matches a sensitive file pattern.
func IsSensitiveFile(file FileInput) bool {
	return IsSensitivePath(file.Path) || IsSensitivePath(file.OldPath)
}

// ClassifyFileSkip returns a skip reason code for files that should not have
// their patch bodies read, or "" if the file is eligible for patch reading.
// Sensitivity is always checked against both Path and OldPath first.
func ClassifyFileSkip(file FileInput) string {
	if IsSensitiveFile(file) {
		return SkipReasonSensitive
	}
	if file.Binary {
		return SkipReasonBinary
	}
	target := normalizeMatchPath(file.Path)
	if target == "" {
		target = normalizeMatchPath(file.OldPath)
	}
	if target == "" {
		return ""
	}
	base := path.Base(target)
	ext := path.Ext(base)
	if _, ok := binaryExts[ext]; ok {
		return SkipReasonBinary
	}
	if _, ok := lockfileNames[base]; ok {
		return SkipReasonLockfile
	}
	if isGeneratedPath(target, base) {
		return SkipReasonGenerated
	}
	return ""
}

func isGeneratedPath(normPath, base string) bool {
	if strings.HasPrefix(normPath, "docs/images/") || strings.Contains(normPath, "/docs/images/") {
		return true
	}
	for _, suffix := range []string{
		".min.js", ".min.css", ".min.mjs", ".min.cjs",
		".js.map", ".css.map", ".mjs.map", ".cjs.map",
		".pb.go", ".pb.gw.go", "_gen.go", "_generated.go",
		".snap", ".g.dart", ".freezed.dart",
	} {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	if strings.Contains(base, ".generated.") {
		return true
	}
	return false
}

// ClassifyFilePriority returns the patch-reading priority for a non-skipped file.
// Test files are matched before general source rules as required by section 5.1.
func ClassifyFilePriority(file FileInput) FilePriority {
	target := normalizeMatchPath(file.Path)
	if target == "" {
		target = normalizeMatchPath(file.OldPath)
	}
	if target == "" {
		return PriorityDocs
	}
	base := path.Base(target)
	ext := path.Ext(base)
	if isTestPath(target, base) {
		return PriorityTest
	}
	if isDocsPath(base, ext) {
		return PriorityDocs
	}
	if isConfigPath(target, base, ext) {
		return PriorityConfig
	}
	return PrioritySource
}

func isTestPath(normPath, base string) bool {
	for _, seg := range strings.Split(path.Dir(normPath), "/") {
		if _, ok := testDirSegments[seg]; ok {
			return true
		}
	}
	if strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") {
		return true
	}
	if strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py") {
		return true
	}
	for _, suffix := range []string{
		"_test.go", "_test.py", "_test.rs", "_spec.rb", "_test.rb",
		"_test.ts", "_test.tsx", "_test.js", "_test.jsx",
		"_test.c", "_test.cc", "_test.cpp", "_test.java",
		"test.java", "tests.cs", "test.cs",
	} {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	return false
}

func isDocsPath(base, ext string) bool {
	if _, ok := docsExts[ext]; ok {
		return true
	}
	stem := strings.TrimSuffix(base, ext)
	if _, ok := docsBaseNames[base]; ok {
		return true
	}
	if _, ok := docsBaseNames[stem]; ok {
		return true
	}
	return false
}

func isConfigPath(normPath, base, ext string) bool {
	if _, ok := configExactNames[base]; ok {
		return true
	}
	for _, seg := range strings.Split(path.Dir(normPath), "/") {
		if _, ok := configDirSegments[seg]; ok {
			return true
		}
	}
	if _, ok := configExts[ext]; ok {
		return true
	}
	for _, prefix := range []string{
		"dockerfile.", "containerfile.", "docker-compose.", "compose.",
		"tsconfig.", "eslint.config.", "vite.config.", "vitest.config.",
		"webpack.config.", "rollup.config.", "jest.config.", "tailwind.config.",
		"postcss.config.", "next.config.",
	} {
		if strings.HasPrefix(base, prefix) {
			return true
		}
	}
	for _, suffix := range []string{
		".config.js", ".config.ts", ".config.mjs", ".config.cjs",
	} {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	return false
}

// PlanFiles filters sensitive, binary, lockfile, and generated files and returns
// a deterministic plan sorted by:
//  1. Eligible patch candidates before skipped files (sensitive last)
//  2. Priority (source > config > test > docs)
//  3. StatKnown (true before false)
//  4. Total changed lines (Added + Deleted) descending when StatKnown
//  5. Path ascending, OldPath ascending, original Index ascending
func PlanFiles(files []FileInput) []FilePlan {
	if len(files) == 0 {
		return nil
	}
	plans := make([]FilePlan, len(files))
	for i, f := range files {
		skip := ClassifyFileSkip(f)
		p := FilePlan{
			File:            f,
			Index:           i,
			SkipReason:      skip,
			ShouldReadPatch: skip == "",
			AnonymousOnly:   skip == SkipReasonSensitive,
		}
		if skip == "" {
			p.Priority = ClassifyFilePriority(f)
		} else {
			p.Priority = PriorityDocs
		}
		plans[i] = p
	}

	sort.SliceStable(plans, func(i, j int) bool {
		a, b := plans[i], plans[j]
		ar := planGroupRank(a)
		br := planGroupRank(b)
		if ar != br {
			return ar < br
		}
		if ar == 0 {
			if a.Priority != b.Priority {
				return a.Priority < b.Priority
			}
			if a.File.StatKnown != b.File.StatKnown {
				return a.File.StatKnown
			}
			if a.File.StatKnown && b.File.StatKnown {
				al := a.File.Added + a.File.Deleted
				bl := b.File.Added + b.File.Deleted
				if al != bl {
					return al > bl
				}
			}
		}
		if ar == 2 {
			return a.Index < b.Index
		}
		if a.File.Path != b.File.Path {
			return a.File.Path < b.File.Path
		}
		if a.File.OldPath != b.File.OldPath {
			return a.File.OldPath < b.File.OldPath
		}
		return a.Index < b.Index
	})

	return plans
}

func planGroupRank(p FilePlan) int {
	if p.ShouldReadPatch {
		return 0
	}
	if p.AnonymousOnly {
		return 2
	}
	return 1
}
