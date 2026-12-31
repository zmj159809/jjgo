// Code generated from official Lucide ISC-licensed SVGs; DO NOT hand-edit paths.
// See THIRD_PARTY_NOTICES.md for the Lucide license.
package icons

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

type lazySVG struct {
	once sync.Once
	raw  string
	svg  *ui.SVG
}

func (l *lazySVG) get() *ui.SVG {
	l.once.Do(func() {
		l.svg = ui.MustParseSVG([]byte(l.raw))
	})
	return l.svg
}

var svgArrowLeft = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m12 19-7-7 7-7" /><path d="M19 12H5" /></svg>`}

// ArrowLeft 返回 Lucide ArrowLeft 矢量图标（首次调用时解析并缓存）。
func ArrowLeft() *ui.SVG { return svgArrowLeft.get() }

var svgArrowLeftRight = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M8 3 4 7l4 4" /><path d="M4 7h16" /><path d="m16 21 4-4-4-4" /><path d="M20 17H4" /></svg>`}

// ArrowLeftRight 返回 Lucide ArrowLeftRight 矢量图标（首次调用时解析并缓存）。
func ArrowLeftRight() *ui.SVG { return svgArrowLeftRight.get() }

var svgArrowRight = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M5 12h14" /><path d="m12 5 7 7-7 7" /></svg>`}

// ArrowRight 返回 Lucide ArrowRight 矢量图标（首次调用时解析并缓存）。
func ArrowRight() *ui.SVG { return svgArrowRight.get() }

var svgBookmark = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M17 3a2 2 0 0 1 2 2v15a1 1 0 0 1-1.496.868l-4.512-2.578a2 2 0 0 0-1.984 0l-4.512 2.578A1 1 0 0 1 5 20V5a2 2 0 0 1 2-2z" /></svg>`}

// Bookmark 返回 Lucide Bookmark 矢量图标（首次调用时解析并缓存）。
func Bookmark() *ui.SVG { return svgBookmark.get() }

var svgCheck = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M20 6 9 17l-5-5" /></svg>`}

// Check 返回 Lucide Check 矢量图标（首次调用时解析并缓存）。
func Check() *ui.SVG { return svgCheck.get() }

var svgChevronDown = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m6 9 6 6 6-6" /></svg>`}

// ChevronDown 返回 Lucide ChevronDown 矢量图标（首次调用时解析并缓存）。
func ChevronDown() *ui.SVG { return svgChevronDown.get() }

var svgChevronRight = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m9 18 6-6-6-6" /></svg>`}

// ChevronRight 返回 Lucide ChevronRight 矢量图标（首次调用时解析并缓存）。
func ChevronRight() *ui.SVG { return svgChevronRight.get() }

var svgChevronsLeft = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m11 17-5-5 5-5" /><path d="m18 17-5-5 5-5" /></svg>`}

// ChevronsLeft 返回 Lucide ChevronsLeft 矢量图标（首次调用时解析并缓存）。
func ChevronsLeft() *ui.SVG { return svgChevronsLeft.get() }

var svgChevronsRight = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m6 17 5-5-5-5" /><path d="m13 17 5-5-5-5" /></svg>`}

// ChevronsRight 返回 Lucide ChevronsRight 矢量图标（首次调用时解析并缓存）。
func ChevronsRight() *ui.SVG { return svgChevronsRight.get() }

var svgChevronUp = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m18 15-6-6-6 6" /></svg>`}

// ChevronUp 返回 Lucide ChevronUp 矢量图标（首次调用时解析并缓存）。
func ChevronUp() *ui.SVG { return svgChevronUp.get() }

var svgClock3 = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><circle cx="12" cy="12" r="10" /><path d="M12 6v6h4" /></svg>`}

// Clock3 返回 Lucide Clock3 矢量图标（首次调用时解析并缓存）。
func Clock3() *ui.SVG { return svgClock3.get() }

var svgCloud = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9" /></svg>`}

// Cloud 返回 Lucide Cloud 矢量图标（首次调用时解析并缓存）。
func Cloud() *ui.SVG { return svgCloud.get() }

var svgCloudAlert = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12 12v4" /><path d="M12 20h.01" /><path d="M17 18h.5a1 1 0 0 0 0-9h-1.79A7 7 0 1 0 7 17.708" /></svg>`}

// CloudAlert 返回 Lucide CloudAlert 矢量图标（首次调用时解析并缓存）。
func CloudAlert() *ui.SVG { return svgCloudAlert.get() }

var svgCloudCheck = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m17 15-5.5 5.5L9 18" /><path d="M5.516 16.07A7 7 0 1 1 15.71 8h1.79a4.5 4.5 0 0 1 3.501 7.327" /></svg>`}

// CloudCheck 返回 Lucide CloudCheck 矢量图标（首次调用时解析并缓存）。
func CloudCheck() *ui.SVG { return svgCloudCheck.get() }

var svgCloudDownload = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12 21v-8" /><path d="M5 16.748A7 7 0 1 1 15.71 9h1.79a4.5 4.5 0 0 1 1.5 8.742" /><path d="m9 18 3 3 3-3" /></svg>`}

// CloudDownload 返回 Lucide CloudDownload 矢量图标（首次调用时解析并缓存）。
func CloudDownload() *ui.SVG { return svgCloudDownload.get() }

var svgCloudUpload = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12 13v8" /><path d="M5 16.75A7 7 0 1 1 15.71 9h1.79a4.5 4.5 0 0 1 1.5 8.742" /><path d="m9 16 3-3 3 3" /></svg>`}

// CloudUpload 返回 Lucide CloudUpload 矢量图标（首次调用时解析并缓存）。
func CloudUpload() *ui.SVG { return svgCloudUpload.get() }

var svgCopy = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><rect width="14" height="14" x="8" y="8" rx="2" ry="2" /><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2" /></svg>`}

// Copy 返回 Lucide Copy 矢量图标（首次调用时解析并缓存）。
func Copy() *ui.SVG { return svgCopy.get() }

var svgDownload = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12 15V3" /><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><path d="m7 10 5 5 5-5" /></svg>`}

// Download 返回 Lucide Download 矢量图标（首次调用时解析并缓存）。
func Download() *ui.SVG { return svgDownload.get() }

var svgExternalLink = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M15 3h6v6" /><path d="M10 14 21 3" /><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" /></svg>`}

// ExternalLink 返回 Lucide ExternalLink 矢量图标（首次调用时解析并缓存）。
func ExternalLink() *ui.SVG { return svgExternalLink.get() }

var svgEye = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0" /><circle cx="12" cy="12" r="3" /></svg>`}

// Eye 返回 Lucide Eye 矢量图标（首次调用时解析并缓存）。
func Eye() *ui.SVG { return svgEye.get() }

var svgEyeOff = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49" /><path d="M14.084 14.158a3 3 0 0 1-4.242-4.242" /><path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143" /><path d="m2 2 20 20" /></svg>`}

// EyeOff 返回 Lucide EyeOff 矢量图标（首次调用时解析并缓存）。
func EyeOff() *ui.SVG { return svgEyeOff.get() }

var svgFileText = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z" /><path d="M14 2v5a1 1 0 0 0 1 1h5" /><path d="M10 9H8" /><path d="M16 13H8" /><path d="M16 17H8" /></svg>`}

// FileText 返回 Lucide FileText 矢量图标（首次调用时解析并缓存）。
func FileText() *ui.SVG { return svgFileText.get() }

var svgFolder = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z" /></svg>`}

// Folder 返回 Lucide Folder 矢量图标（首次调用时解析并缓存）。
func Folder() *ui.SVG { return svgFolder.get() }

var svgFolderGit2 = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M18 19a5 5 0 0 1-5-5v8" /><path d="M9 20H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H20a2 2 0 0 1 2 2v5" /><circle cx="13" cy="12" r="2" /><circle cx="20" cy="19" r="2" /></svg>`}

// FolderGit2 返回 Lucide FolderGit2 矢量图标（首次调用时解析并缓存）。
func FolderGit2() *ui.SVG { return svgFolderGit2.get() }

var svgFolderOpen = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2" /></svg>`}

// FolderOpen 返回 Lucide FolderOpen 矢量图标（首次调用时解析并缓存）。
func FolderOpen() *ui.SVG { return svgFolderOpen.get() }

var svgFolderPlus = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12 10v6" /><path d="M9 13h6" /><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z" /></svg>`}

// FolderPlus 返回 Lucide FolderPlus 矢量图标（首次调用时解析并缓存）。
func FolderPlus() *ui.SVG { return svgFolderPlus.get() }

var svgFolderTree = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M20 10a1 1 0 0 0 1-1V6a1 1 0 0 0-1-1h-2.5a1 1 0 0 1-.8-.4l-.9-1.2A1 1 0 0 0 15 3h-2a1 1 0 0 0-1 1v5a1 1 0 0 0 1 1Z" /><path d="M20 21a1 1 0 0 0 1-1v-3a1 1 0 0 0-1-1h-2.9a1 1 0 0 1-.88-.55l-.42-.85a1 1 0 0 0-.92-.6H13a1 1 0 0 0-1 1v5a1 1 0 0 0 1 1Z" /><path d="M3 5a2 2 0 0 0 2 2h3" /><path d="M3 3v13a2 2 0 0 0 2 2h3" /></svg>`}

// FolderTree 返回 Lucide FolderTree 矢量图标（首次调用时解析并缓存）。
func FolderTree() *ui.SVG { return svgFolderTree.get() }

var svgFoldVertical = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12 22v-6" /><path d="M12 8V2" /><path d="M4 12H2" /><path d="M10 12H8" /><path d="M16 12h-2" /><path d="M22 12h-2" /><path d="m15 19-3-3-3 3" /><path d="m15 5-3 3-3-3" /></svg>`}

// FoldVertical 返回 Lucide FoldVertical 矢量图标（首次调用时解析并缓存）。
func FoldVertical() *ui.SVG { return svgFoldVertical.get() }

var svgGitBranch = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M15 6a9 9 0 0 0-9 9V3" /><circle cx="18" cy="6" r="3" /><circle cx="6" cy="18" r="3" /></svg>`}

// GitBranch 返回 Lucide GitBranch 矢量图标（首次调用时解析并缓存）。
func GitBranch() *ui.SVG { return svgGitBranch.get() }

var svgGitMerge = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><circle cx="18" cy="18" r="3" /><circle cx="6" cy="6" r="3" /><path d="M6 21V9a9 9 0 0 0 9 9" /></svg>`}

// GitMerge 返回 Lucide GitMerge 矢量图标（首次调用时解析并缓存）。
func GitMerge() *ui.SVG { return svgGitMerge.get() }

var svgGitPullRequest = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><circle cx="18" cy="18" r="3" /><circle cx="6" cy="6" r="3" /><path d="M13 6h3a2 2 0 0 1 2 2v7" /><line x1="6" x2="6" y1="9" y2="21" /></svg>`}

// GitPullRequest 返回 Lucide GitPullRequest 矢量图标（首次调用时解析并缓存）。
func GitPullRequest() *ui.SVG { return svgGitPullRequest.get() }

var svgGlobe = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><circle cx="12" cy="12" r="10" /><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20" /><path d="M2 12h20" /></svg>`}

// Globe 返回 Lucide Globe 矢量图标（首次调用时解析并缓存）。
func Globe() *ui.SVG { return svgGlobe.get() }

var svgInfo = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><circle cx="12" cy="12" r="10" /><path d="M12 16v-4" /><path d="M12 8h.01" /></svg>`}

// Info 返回 Lucide Info 矢量图标（首次调用时解析并缓存）。
func Info() *ui.SVG { return svgInfo.get() }

var svgKeyboard = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M10 8h.01" /><path d="M12 12h.01" /><path d="M14 8h.01" /><path d="M16 12h.01" /><path d="M18 8h.01" /><path d="M6 8h.01" /><path d="M7 16h10" /><path d="M8 12h.01" /><rect width="20" height="16" x="2" y="4" rx="2" /></svg>`}

// Keyboard 返回 Lucide Keyboard 矢量图标（首次调用时解析并缓存）。
func Keyboard() *ui.SVG { return svgKeyboard.get() }

var svgLaptop = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M18 5a2 2 0 0 1 2 2v8.526a2 2 0 0 0 .212.897l1.068 2.127a1 1 0 0 1-.9 1.45H3.62a1 1 0 0 1-.9-1.45l1.068-2.127A2 2 0 0 0 4 15.526V7a2 2 0 0 1 2-2z" /><path d="M20.054 15.987H3.946" /></svg>`}

// Laptop 返回 Lucide Laptop 矢量图标（首次调用时解析并缓存）。
func Laptop() *ui.SVG { return svgLaptop.get() }

var svgLayers = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83z" /><path d="M2 12a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 12" /><path d="M2 17a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 17" /></svg>`}

// Layers 返回 Lucide Layers 矢量图标（首次调用时解析并缓存）。
func Layers() *ui.SVG { return svgLayers.get() }

var svgLink = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m11 6 1.5-1.5a5 5 0 0 1 8.415 3.51A5 5 0 0 1 19.5 11.5L18 13" /><path d="m13 18-1.5 1.5a5 5 0 0 1-8.415-3.51A5 5 0 0 1 4.5 12.5L6 11" /><path d="m9 15 6-6" /></svg>`}

// Link 返回 Lucide Link 矢量图标（首次调用时解析并缓存）。
func Link() *ui.SVG { return svgLink.get() }

var svgList = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M3 5h.01" /><path d="M3 12h.01" /><path d="M3 19h.01" /><path d="M8 5h13" /><path d="M8 12h13" /><path d="M8 19h13" /></svg>`}

// List 返回 Lucide List 矢量图标（首次调用时解析并缓存）。
func List() *ui.SVG { return svgList.get() }

var svgLock = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><rect width="18" height="11" x="3" y="11" rx="2" ry="2" /><path d="M7 11V7a5 5 0 0 1 10 0v4" /></svg>`}

// Lock 返回 Lucide Lock 矢量图标（首次调用时解析并缓存）。
func Lock() *ui.SVG { return svgLock.get() }

var svgMapPin = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M20 10c0 4.993-5.539 10.193-7.399 11.799a1 1 0 0 1-1.202 0C9.539 20.193 4 14.993 4 10a8 8 0 0 1 16 0" /><circle cx="12" cy="10" r="3" /></svg>`}

// MapPin 返回 Lucide MapPin 矢量图标（首次调用时解析并缓存）。
func MapPin() *ui.SVG { return svgMapPin.get() }

var svgMaximize2 = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M15 3h6v6" /><path d="m21 3-7 7" /><path d="m3 21 7-7" /><path d="M9 21H3v-6" /></svg>`}

// Maximize2 返回 Lucide Maximize2 矢量图标（首次调用时解析并缓存）。
func Maximize2() *ui.SVG { return svgMaximize2.get() }

var svgMinimize2 = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m14 10 7-7" /><path d="M20 10h-6V4" /><path d="m3 21 7-7" /><path d="M4 14h6v6" /></svg>`}

// Minimize2 返回 Lucide Minimize2 矢量图标（首次调用时解析并缓存）。
func Minimize2() *ui.SVG { return svgMinimize2.get() }

var svgMinus = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M5 12h14" /></svg>`}

// Minus 返回 Lucide Minus 矢量图标（首次调用时解析并缓存）。
func Minus() *ui.SVG { return svgMinus.get() }

var svgPalette = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12 22a1 1 0 0 1 0-20 10 9 0 0 1 10 9 5 5 0 0 1-5 5h-2.25a1.75 1.75 0 0 0-1.4 2.8l.3.4a1.75 1.75 0 0 1-1.4 2.8z" /><circle cx="13.5" cy="6.5" r=".5" fill="currentColor" /><circle cx="17.5" cy="10.5" r=".5" fill="currentColor" /><circle cx="6.5" cy="12.5" r=".5" fill="currentColor" /><circle cx="8.5" cy="7.5" r=".5" fill="currentColor" /></svg>`}

// Palette 返回 Lucide Palette 矢量图标（首次调用时解析并缓存）。
func Palette() *ui.SVG { return svgPalette.get() }

var svgPanelLeftClose = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><rect width="18" height="18" x="3" y="3" rx="2" /><path d="M9 3v18" /><path d="m16 15-3-3 3-3" /></svg>`}

// PanelLeftClose 返回 Lucide PanelLeftClose 矢量图标（首次调用时解析并缓存）。
func PanelLeftClose() *ui.SVG { return svgPanelLeftClose.get() }

var svgPanelLeftOpen = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><rect width="18" height="18" x="3" y="3" rx="2" /><path d="M9 3v18" /><path d="m14 9 3 3-3 3" /></svg>`}

// PanelLeftOpen 返回 Lucide PanelLeftOpen 矢量图标（首次调用时解析并缓存）。
func PanelLeftOpen() *ui.SVG { return svgPanelLeftOpen.get() }

var svgPencil = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z" /><path d="m15 5 4 4" /></svg>`}

// Pencil 返回 Lucide Pencil 矢量图标（首次调用时解析并缓存）。
func Pencil() *ui.SVG { return svgPencil.get() }

var svgPictureInPicture2 = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M21 9V6a2 2 0 0 0-2-2H4a2 2 0 0 0-2 2v10c0 1.1.9 2 2 2h4" /><rect width="10" height="7" x="12" y="13" rx="2" /></svg>`}

// PictureInPicture2 返回 Lucide PictureInPicture2 矢量图标（首次调用时解析并缓存）。
func PictureInPicture2() *ui.SVG { return svgPictureInPicture2.get() }

var svgPlay = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M5 5a2 2 0 0 1 3.008-1.728l11.997 6.998a2 2 0 0 1 .003 3.458l-12 7A2 2 0 0 1 5 19z" /></svg>`}

// Play 返回 Lucide Play 矢量图标（首次调用时解析并缓存）。
func Play() *ui.SVG { return svgPlay.get() }

var svgPlus = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M5 12h14" /><path d="M12 5v14" /></svg>`}

// Plus 返回 Lucide Plus 矢量图标（首次调用时解析并缓存）。
func Plus() *ui.SVG { return svgPlus.get() }

var svgRedo2 = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m15 14 5-5-5-5" /><path d="M20 9H9.5A5.5 5.5 0 0 0 4 14.5 5.5 5.5 0 0 0 9.5 20H13" /></svg>`}

// Redo2 返回 Lucide Redo2 矢量图标（首次调用时解析并缓存）。
func Redo2() *ui.SVG { return svgRedo2.get() }

var svgRefreshCw = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8" /><path d="M21 3v5h-5" /><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16" /><path d="M8 16H3v5" /></svg>`}

// RefreshCw 返回 Lucide RefreshCw 矢量图标（首次调用时解析并缓存）。
func RefreshCw() *ui.SVG { return svgRefreshCw.get() }

var svgRotateCcw = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8" /><path d="M3 3v5h5" /></svg>`}

// RotateCcw 返回 Lucide RotateCcw 矢量图标（首次调用时解析并缓存）。
func RotateCcw() *ui.SVG { return svgRotateCcw.get() }

var svgRotateCcwClock = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8" /><path d="M3 3v5h5" /><path d="M12 7v5l4 2" /></svg>`}

// RotateCcwClock 返回 Lucide RotateCcwClock 矢量图标（首次调用时解析并缓存）。
func RotateCcwClock() *ui.SVG { return svgRotateCcwClock.get() }

var svgScissors = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><circle cx="6" cy="6" r="3" /><path d="M8.12 8.12 12 12" /><path d="M20 4 8.12 15.88" /><circle cx="6" cy="18" r="3" /><path d="M14.8 14.8 20 20" /></svg>`}

// Scissors 返回 Lucide Scissors 矢量图标（首次调用时解析并缓存）。
func Scissors() *ui.SVG { return svgScissors.get() }

var svgSearch = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m21 21-4.34-4.34" /><circle cx="11" cy="11" r="8" /></svg>`}

// Search 返回 Lucide Search 矢量图标（首次调用时解析并缓存）。
func Search() *ui.SVG { return svgSearch.get() }

var svgSettings = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M9.671 4.136a2.34 2.34 0 0 1 4.659 0 2.34 2.34 0 0 0 3.319 1.915 2.34 2.34 0 0 1 2.33 4.033 2.34 2.34 0 0 0 0 3.831 2.34 2.34 0 0 1-2.33 4.033 2.34 2.34 0 0 0-3.319 1.915 2.34 2.34 0 0 1-4.659 0 2.34 2.34 0 0 0-3.32-1.915 2.34 2.34 0 0 1-2.33-4.033 2.34 2.34 0 0 0 0-3.831A2.34 2.34 0 0 1 6.35 6.051a2.34 2.34 0 0 0 3.319-1.915" /><circle cx="12" cy="12" r="3" /></svg>`}

// Settings 返回 Lucide Settings 矢量图标（首次调用时解析并缓存）。
func Settings() *ui.SVG { return svgSettings.get() }

var svgShieldAlert = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z" /><path d="M12 8v4" /><path d="M12 16h.01" /></svg>`}

// ShieldAlert 返回 Lucide ShieldAlert 矢量图标（首次调用时解析并缓存）。
func ShieldAlert() *ui.SVG { return svgShieldAlert.get() }

var svgShieldCheck = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z" /><path d="m9 12 2 2 4-4" /></svg>`}

// ShieldCheck 返回 Lucide ShieldCheck 矢量图标（首次调用时解析并缓存）。
func ShieldCheck() *ui.SVG { return svgShieldCheck.get() }

var svgSparkles = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M11.017 2.814a1 1 0 0 1 1.966 0l1.051 5.558a2 2 0 0 0 1.594 1.594l5.558 1.051a1 1 0 0 1 0 1.966l-5.558 1.051a2 2 0 0 0-1.594 1.594l-1.051 5.558a1 1 0 0 1-1.966 0l-1.051-5.558a2 2 0 0 0-1.594-1.594l-5.558-1.051a1 1 0 0 1 0-1.966l5.558-1.051a2 2 0 0 0 1.594-1.594z" /><path d="M20 2v4" /><path d="M22 4h-4" /><circle cx="4" cy="20" r="2" /></svg>`}

// Sparkles 返回 Lucide Sparkles 矢量图标（首次调用时解析并缓存）。
func Sparkles() *ui.SVG { return svgSparkles.get() }

var svgSquare = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><rect width="18" height="18" x="3" y="3" rx="2" /></svg>`}

// Square 返回 Lucide Square 矢量图标（首次调用时解析并缓存）。
func Square() *ui.SVG { return svgSquare.get() }

var svgSquarePen = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7" /><path d="M18.375 2.625a1 1 0 0 1 3 3l-9.013 9.014a2 2 0 0 1-.853.505l-2.873.84a.5.5 0 0 1-.62-.62l.84-2.873a2 2 0 0 1 .506-.852z" /></svg>`}

// SquarePen 返回 Lucide SquarePen 矢量图标（首次调用时解析并缓存）。
func SquarePen() *ui.SVG { return svgSquarePen.get() }

var svgStar = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M11.525 2.295a.53.53 0 0 1 .95 0l2.31 4.679a2.12 2.12 0 0 0 1.595 1.16l5.166.756a.53.53 0 0 1 .294.904l-3.736 3.638a2.12 2.12 0 0 0-.611 1.878l.882 5.14a.53.53 0 0 1-.771.56l-4.618-2.428a2.12 2.12 0 0 0-1.973 0L6.396 21.01a.53.53 0 0 1-.77-.56l.881-5.139a2.12 2.12 0 0 0-.611-1.879L2.16 9.795a.53.53 0 0 1 .294-.906l5.165-.755a2.12 2.12 0 0 0 1.597-1.16z" /></svg>`}

// Star 返回 Lucide Star 矢量图标（首次调用时解析并缓存）。
func Star() *ui.SVG { return svgStar.get() }

var svgTag = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12.586 2.586A2 2 0 0 0 11.172 2H4a2 2 0 0 0-2 2v7.172a2 2 0 0 0 .586 1.414l8.704 8.704a2.426 2.426 0 0 0 3.42 0l6.58-6.58a2.426 2.426 0 0 0 0-3.42z" /><circle cx="7.5" cy="7.5" r=".5" fill="currentColor" /></svg>`}

// Tag 返回 Lucide Tag 矢量图标（首次调用时解析并缓存）。
func Tag() *ui.SVG { return svgTag.get() }

var svgTerminal = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12 19h8" /><path d="m4 17 6-6-6-6" /></svg>`}

// Terminal 返回 Lucide Terminal 矢量图标（首次调用时解析并缓存）。
func Terminal() *ui.SVG { return svgTerminal.get() }

var svgTrash = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M10 11v6" /><path d="M14 11v6" /><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6" /><path d="M3 6h18" /><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" /></svg>`}

// Trash 返回 Lucide Trash 矢量图标（首次调用时解析并缓存）。
func Trash() *ui.SVG { return svgTrash.get() }

var svgTriangleAlert = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3" /><path d="M12 9v4" /><path d="M12 17h.01" /></svg>`}

// TriangleAlert 返回 Lucide TriangleAlert 矢量图标（首次调用时解析并缓存）。
func TriangleAlert() *ui.SVG { return svgTriangleAlert.get() }

var svgType = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12 4v16" /><path d="M4 7V5a1 1 0 0 1 1-1h14a1 1 0 0 1 1 1v2" /><path d="M9 20h6" /></svg>`}

// Type 返回 Lucide Type 矢量图标（首次调用时解析并缓存）。
func Type() *ui.SVG { return svgType.get() }

var svgUndo2 = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M9 14 4 9l5-5" /><path d="M4 9h10.5a5.5 5.5 0 0 1 5.5 5.5 5.5 5.5 0 0 1-5.5 5.5H11" /></svg>`}

// Undo2 返回 Lucide Undo2 矢量图标（首次调用时解析并缓存）。
func Undo2() *ui.SVG { return svgUndo2.get() }

var svgUnfoldVertical = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M12 22v-6" /><path d="M12 8V2" /><path d="M4 12H2" /><path d="M10 12H8" /><path d="M16 12h-2" /><path d="M22 12h-2" /><path d="m15 19-3 3-3-3" /><path d="m15 5-3-3-3 3" /></svg>`}

// UnfoldVertical 返回 Lucide UnfoldVertical 矢量图标（首次调用时解析并缓存）。
func UnfoldVertical() *ui.SVG { return svgUnfoldVertical.get() }

var svgX = &lazySVG{raw: `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" ><path d="M18 6 6 18" /><path d="m6 6 12 12" /></svg>`}

// X 返回 Lucide X 矢量图标（首次调用时解析并缓存）。
func X() *ui.SVG { return svgX.get() }

