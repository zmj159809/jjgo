package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestRedactCredentialSyntax(t *testing.T) {
	for _, input := range []string{
		"password := `synthetic42`",
		"DB_PASSWORD=synthetic42",
		`{"password":"prefix9\"synthetic42"}`,
	} {
		out, n := RedactText(input)
		if n != 1 || strings.Contains(out, "synthetic42") || !strings.Contains(out, RedactedSecretMarker) {
			t.Error("credential assignment not fully redacted")
		}
	}
}

func TestPreparePrivateMaterialWithSource(t *testing.T) {
	const fragment = "MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQCnewKeyLine002"
	for _, redact := range []bool{true, false} {
		for _, pem := range []bool{true, false} {
			source := fragment
			if pem {
				source = "-----BEGIN PRIVATE KEY-----\n" + fragment + "\n-----END PRIVATE KEY-----"
			}
			lines := strings.Count(source, "\n") + 1
			req, err := Prepare(context.Background(), PrepareInput{
				Scope: ScopeAll, RedactSecrets: redact, MaxDiffBytes: DefaultMaxDiffBytes,
				Files: []FileInput{{Path: "server.conf", Status: FileStatusAdded, Added: lines, StatKnown: true}},
				PatchReader: func(_ context.Context, f FileInput, _ int64) (PatchData, error) {
					patch := fmt.Sprintf("@@ -0,0 +1,%d @@\n+%s\n", lines, strings.ReplaceAll(source, "\n", "\n+"))
					return PatchData{Path: f.Path, Patch: patch}, nil
				},
				SourceReader: func(_ context.Context, f FileInput, _ FileSide) (SourceSideData, error) {
					return SourceSideData{Path: f.Path, Data: []byte(source + "\n"), SizeBytes: len(source) + 1}, nil
				},
			})
			if pem && !errors.Is(err, ErrOnlySensitive) {
				t.Errorf("private-only input: %v", err)
			}
			if !pem && (err != nil || !req.Stats.SummaryOnly || strings.Contains(req.User, fragment)) {
				t.Errorf("unsafe fragment handling: %v", err)
			}
		}
	}
}

func TestPlanFilesSensitiveFiltering(t *testing.T) {
	sensitiveCases := []FileInput{
		{Path: ".env", Status: FileStatusModified},
		{Path: "config/.env.local", Status: FileStatusAdded},
		{Path: ".env.production", Status: FileStatusModified},
		{Path: ".netrc", Status: FileStatusModified},
		{Path: "_netrc", Status: FileStatusModified},
		{Path: ".npmrc", Status: FileStatusModified},
		{Path: "ssh/id_rsa", Status: FileStatusAdded},
		{Path: "ssh/id_ed25519", Status: FileStatusAdded},
		{Path: "certs/server.key", Status: FileStatusModified},
		{Path: "certs/server.key.", Status: FileStatusModified},
		{Path: "certs/server.key ", Status: FileStatusModified},
		{Path: ".env.", Status: FileStatusModified},
		{Path: "certs/priv.pem", Status: FileStatusModified},
		{Path: "certs/store.p12", Status: FileStatusModified},
		{Path: "certs/win.pfx", Status: FileStatusModified},
		{Path: ".aws/credentials", Status: FileStatusModified},
		{Path: ".kube/config", Status: FileStatusModified},
		{Path: "terraform.tfstate", Status: FileStatusModified},
		// Renamed from sensitive OldPath to safe Path.
		{Path: "config/app.txt", OldPath: ".env", Status: FileStatusRenamed},
		// Renamed from safe OldPath to sensitive Path.
		{Path: "keys/service.key", OldPath: "config/app.txt", Status: FileStatusRenamed},
	}

	plans := PlanFiles(sensitiveCases)
	if len(plans) != len(sensitiveCases) {
		t.Fatalf("PlanFiles len = %d, want %d", len(plans), len(sensitiveCases))
	}
	for i, p := range plans {
		if p.SkipReason != SkipReasonSensitive {
			t.Errorf("plan[%d] (%+v) SkipReason = %q, want %q", i, p.File, p.SkipReason, SkipReasonSensitive)
		}
		if p.ShouldReadPatch {
			t.Errorf("plan[%d] (%+v) ShouldReadPatch = true, want false", i, p.File)
		}
		if !p.AnonymousOnly {
			t.Errorf("plan[%d] (%+v) AnonymousOnly = false, want true", i, p.File)
		}
	}

	// Public key is not sensitive (including trailing dot/space normalization).
	if IsSensitivePath("ssh/id_rsa.pub") || IsSensitivePath("ssh/id_rsa.pub.") {
		t.Fatal("id_rsa.pub must not be classified as sensitive")
	}
}

func TestPlanFilesSkipTypesAndPriority(t *testing.T) {
	files := []FileInput{
		{Path: "README.md", Status: FileStatusModified, Added: 50, Deleted: 0, StatKnown: true},
		{Path: "internal/app/foo_test.go", Status: FileStatusModified, Added: 100, Deleted: 10, StatKnown: true},
		{Path: "tests/helper.go", Status: FileStatusModified, Added: 40, Deleted: 0, StatKnown: true},
		{Path: "web/app.test.ts", Status: FileStatusModified, Added: 20, Deleted: 0, StatKnown: true},
		{Path: "web/app.spec.js", Status: FileStatusModified, Added: 10, Deleted: 0, StatKnown: true},
		{Path: "go.mod", Status: FileStatusModified, Added: 5, Deleted: 1, StatKnown: true},
		{Path: "internal/app/unknown.go", Status: FileStatusModified, StatKnown: false},
		{Path: "internal/app/small.go", Status: FileStatusModified, Added: 2, Deleted: 1, StatKnown: true},
		{Path: "internal/app/big.go", Status: FileStatusModified, Added: 30, Deleted: 10, StatKnown: true},
		{Path: "go.sum", Status: FileStatusModified, Added: 10, Deleted: 10, StatKnown: true},
		{Path: "package-lock.json", Status: FileStatusModified},
		{Path: "pnpm-lock.yaml", Status: FileStatusModified},
		{Path: "yarn.lock", Status: FileStatusModified},
		{Path: "Cargo.lock", Status: FileStatusModified},
		{Path: "assets/logo.png", Status: FileStatusAdded},
		{Path: "data/blob.bin", Status: FileStatusModified, Binary: true},
		{Path: "web/dist/app.min.js", Status: FileStatusModified},
		{Path: "web/dist/app.min.css", Status: FileStatusModified},
		{Path: "proto/api.pb.go", Status: FileStatusModified},
		{Path: "internal/gen/types_gen.go", Status: FileStatusModified},
		{Path: "ui/foo.generated.ts", Status: FileStatusModified},
		{Path: "ui/foo.snap", Status: FileStatusModified},
		{Path: "docs/images/home.svg", Status: FileStatusModified},
	}

	plans := PlanFiles(files)

	// Eligible files must appear first in strict priority order:
	// source (big > small > unknown) > config (go.mod) > test (foo_test > tests/helper > app.test > app.spec) > docs (README.md)
	wantEligible := []string{
		"internal/app/big.go",
		"internal/app/small.go",
		"internal/app/unknown.go",
		"go.mod",
		"internal/app/foo_test.go",
		"tests/helper.go",
		"web/app.test.ts",
		"web/app.spec.js",
		"README.md",
	}
	for i, wantPath := range wantEligible {
		if plans[i].File.Path != wantPath {
			t.Fatalf("eligible[%d] = %q, want %q", i, plans[i].File.Path, wantPath)
		}
		if !plans[i].ShouldReadPatch {
			t.Fatalf("eligible[%d] (%q) ShouldReadPatch = false", i, wantPath)
		}
	}

	// Verify skip reasons.
	skipMap := map[string]string{}
	for _, p := range plans {
		if !p.ShouldReadPatch {
			skipMap[p.File.Path] = p.SkipReason
		}
	}
	for _, lf := range []string{"go.sum", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "Cargo.lock"} {
		if skipMap[lf] != SkipReasonLockfile {
			t.Errorf("%q skip = %q, want %q", lf, skipMap[lf], SkipReasonLockfile)
		}
	}
	for _, bin := range []string{"assets/logo.png", "data/blob.bin"} {
		if skipMap[bin] != SkipReasonBinary {
			t.Errorf("%q skip = %q, want %q", bin, skipMap[bin], SkipReasonBinary)
		}
	}
	for _, gen := range []string{
		"web/dist/app.min.js", "web/dist/app.min.css", "proto/api.pb.go",
		"internal/gen/types_gen.go", "ui/foo.generated.ts", "ui/foo.snap", "docs/images/home.svg",
	} {
		if skipMap[gen] != SkipReasonGenerated {
			t.Errorf("%q skip = %q, want %q", gen, skipMap[gen], SkipReasonGenerated)
		}
	}
}

func TestPrivateKeyRemovalIndependentOfRedactSecrets(t *testing.T) {
	patch := strings.Join([]string{
		"@@ -1,6 +1,6 @@",
		" package main",
		" var ok = 1",
		"-const key = `-----BEGIN RSA PRIVATE KEY-----`",
		"-SECRET_BODY_LINE_OLD",
		"-const end = `-----END RSA PRIVATE KEY-----`",
		"+var updated = 2",
	}, "\n") + "\n"

	req, err := Prepare(context.Background(), PrepareInput{
		Scope: ScopeAll,
		Files: []FileInput{
			{Path: "main.go", Status: FileStatusModified, Added: 1, Deleted: 3, StatKnown: true},
			{Path: ".env", Status: FileStatusModified},
		},
		RedactSecrets: false, // Disabled: sensitive files and private keys MUST still be removed.
		PatchReader: func(ctx context.Context, file FileInput, maxBytes int64) (PatchData, error) {
			return PatchData{Path: file.Path, Patch: patch}, nil
		},
	})
	if err != nil {
		t.Fatalf("Prepare error: %v", err)
	}
	if strings.Contains(req.User, ".env") {
		t.Fatal("sensitive filename .env leaked into prompt")
	}
	if strings.Contains(req.User, "PRIVATE KEY") || strings.Contains(req.User, "SECRET_BODY_LINE_OLD") {
		t.Fatalf("private key content leaked into prompt:\n%s", req.User)
	}
	if !strings.Contains(req.User, "+var updated = 2") {
		t.Fatalf("expected safe change line to remain:\n%s", req.User)
	}
	if req.Stats.SkippedSensitiveFiles != 1 {
		t.Fatalf("SkippedSensitiveFiles = %d, want 1", req.Stats.SkippedSensitiveFiles)
	}
	if req.Stats.PrivateKeyLinesRemoved != 3 {
		t.Fatalf("PrivateKeyLinesRemoved = %d, want 3", req.Stats.PrivateKeyLinesRemoved)
	}
}

func TestSourceSideVerificationMiddleLineNoMarkers(t *testing.T) {
	oldSource := strings.Join([]string{
		"package auth",
		"const embeddedKey = `",
		"-----BEGIN RSA PRIVATE KEY-----",
		"OLD_SECRET_MIDDLE_LINE_SHOULD_NOT_LEAK",
		"-----END RSA PRIVATE KEY-----",
		"`",
		"const outsideOld = \"OUTSIDE_SOURCE_SECRET_NEVER_SENT\"",
		"func Version() int { return 1 }",
	}, "\n") + "\n"

	newSource := strings.Join([]string{
		"package auth",
		"const embeddedKey = `",
		"-----BEGIN RSA PRIVATE KEY-----",
		"NEW_SECRET_MIDDLE_LINE_SHOULD_NOT_LEAK",
		"-----END RSA PRIVATE KEY-----",
		"`",
		"const outsideOld = \"OUTSIDE_SOURCE_SECRET_NEVER_SENT\"",
		"func Version() int { return 2 }",
	}, "\n") + "\n"

	// Hunk 1 modifies only the middle line (NO BEGIN/END markers in diff).
	// Hunk 2 is safe ordinary code.
	rawPatch := strings.Join([]string{
		"@@ -4,1 +4,1 @@",
		"-OLD_SECRET_MIDDLE_LINE_SHOULD_NOT_LEAK",
		"+NEW_SECRET_MIDDLE_LINE_SHOULD_NOT_LEAK",
		"@@ -8,1 +8,1 @@",
		"-func Version() int { return 1 }",
		"+func Version() int { return 2 }",
	}, "\n") + "\n"

	for _, tc := range []struct {
		name  string
		patch PatchData
	}{
		{
			name:  "whole file patch",
			patch: PatchData{Path: "auth.go", Patch: rawPatch},
		},
		{
			name: "partial structured hunks",
			patch: PatchData{
				Path:    "auth.go",
				Partial: true,
				Hunks: []PatchHunk{
					{
						OldStart: 4, OldLines: 1, NewStart: 4, NewLines: 1,
						Lines: []PatchLine{
							{Text: "-OLD_SECRET_MIDDLE_LINE_SHOULD_NOT_LEAK", OldLine: 4},
							{Text: "+NEW_SECRET_MIDDLE_LINE_SHOULD_NOT_LEAK", NewLine: 4},
						},
					},
					{
						OldStart: 8, OldLines: 1, NewStart: 8, NewLines: 1,
						Lines: []PatchLine{
							{Text: "-func Version() int { return 1 }", OldLine: 8},
							{Text: "+func Version() int { return 2 }", NewLine: 8},
						},
					},
				},
			},
		},
		{
			name: "truncated prefix patch",
			patch: PatchData{
				Path:      "auth.go",
				Truncated: true,
				Patch:     rawPatch + "+partial_incomplete_tail_no_nl",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := Prepare(context.Background(), PrepareInput{
				Scope: ScopeAll,
				Files: []FileInput{
					{Path: "auth.go", Status: FileStatusModified, Added: 2, Deleted: 2, StatKnown: true, Partial: tc.patch.Partial},
				},
				RedactSecrets: false,
				PatchReader: func(ctx context.Context, file FileInput, maxBytes int64) (PatchData, error) {
					return tc.patch, nil
				},
				SourceReader: func(ctx context.Context, file FileInput, side FileSide) (SourceSideData, error) {
					if side == FileSideOld {
						return SourceSideData{Path: file.Path, Data: []byte(oldSource), SizeBytes: len(oldSource)}, nil
					}
					return SourceSideData{Path: file.Path, Data: []byte(newSource), SizeBytes: len(newSource)}, nil
				},
			})
			if err != nil {
				t.Fatalf("Prepare error: %v", err)
			}
			for _, forbidden := range []string{
				"OLD_SECRET_MIDDLE_LINE_SHOULD_NOT_LEAK",
				"NEW_SECRET_MIDDLE_LINE_SHOULD_NOT_LEAK",
				"OUTSIDE_SOURCE_SECRET_NEVER_SENT",
				"PRIVATE KEY",
			} {
				if strings.Contains(req.User, forbidden) || strings.Contains(req.System, forbidden) {
					t.Fatalf("forbidden content %q leaked into prompt:\n%s", forbidden, req.User)
				}
			}
			if !strings.Contains(req.User, "+func Version() int { return 2 }") {
				t.Fatalf("expected safe hunk to remain:\n%s", req.User)
			}
			if req.Stats.PrivateKeyLinesRemoved != 2 {
				t.Fatalf("PrivateKeyLinesRemoved = %d, want 2", req.Stats.PrivateKeyLinesRemoved)
			}
		})
	}
}

func TestSourceSideVerificationContextLineChecksBothSides(t *testing.T) {
	// Line 4 is inside a private key ONLY on the old side, not on the new side.
	oldSrc := "package p\n-----BEGIN PRIVATE KEY-----\nctx\nMID_LINE\n-----END PRIVATE KEY-----\nfunc Ok() {}\n"
	newSrc := "package p\nconst a = 1\nctx\nMID_LINE\nconst b = 2\nfunc Ok() {}\n"

	patch := strings.Join([]string{
		"@@ -4,3 +4,3 @@",
		" MID_LINE",
		"-const a = 0",
		"+func Ok() {}",
	}, "\n") + "\n"
	// Fix line matching accurately for line 4 and line 6.
	patch = strings.Join([]string{
		"@@ -4,1 +4,1 @@",
		" MID_LINE",
		"@@ -6,1 +6,1 @@",
		"-func Ok() {}",
		"+func Ok() {}",
	}, "\n") + "\n"

	req, err := Prepare(context.Background(), PrepareInput{
		Scope: ScopeAll,
		Files: []FileInput{{Path: "p.go", Status: FileStatusModified, Added: 1, Deleted: 1, StatKnown: true}},
		PatchReader: func(ctx context.Context, file FileInput, maxBytes int64) (PatchData, error) {
			return PatchData{Path: file.Path, Patch: patch}, nil
		},
		SourceReader: func(ctx context.Context, file FileInput, side FileSide) (SourceSideData, error) {
			if side == FileSideOld {
				return SourceSideData{Data: []byte(oldSrc), SizeBytes: len(oldSrc)}, nil
			}
			return SourceSideData{Data: []byte(newSrc), SizeBytes: len(newSrc)}, nil
		},
	})
	if err != nil {
		t.Fatalf("Prepare error: %v", err)
	}
	if strings.Contains(req.User, "MID_LINE") {
		t.Fatalf("context line inside old-side private key leaked:\n%s", req.User)
	}
	if req.Stats.PrivateKeyLinesRemoved != 1 {
		t.Fatalf("PrivateKeyLinesRemoved = %d, want 1", req.Stats.PrivateKeyLinesRemoved)
	}
}

func TestSourceSideVerificationFailClosedDegradation(t *testing.T) {
	safePatch := "@@ -1,1 +1,1 @@\n-old line\n+new line\n"
	goodOld := "old line\n"
	goodNew := "new line\n"

	cases := []struct {
		name     string
		file     FileInput
		patch    PatchData
		oldSide  SourceSideData
		newSide  SourceSideData
		noReader bool
	}{
		{
			name:    "orphan END in source",
			file:    FileInput{Path: "a.go", Status: FileStatusModified, Added: 1, Deleted: 1, StatKnown: true},
			patch:   PatchData{Path: "a.go", Patch: safePatch},
			oldSide: SourceSideData{Data: []byte("old line\n-----END RSA PRIVATE KEY-----\n")},
			newSide: SourceSideData{Data: []byte(goodNew)},
		},
		{
			name:    "unclosed BEGIN in source",
			file:    FileInput{Path: "a.go", Status: FileStatusModified, Added: 1, Deleted: 1, StatKnown: true},
			patch:   PatchData{Path: "a.go", Patch: safePatch},
			oldSide: SourceSideData{Data: []byte(goodOld)},
			newSide: SourceSideData{Data: []byte("new line\n-----BEGIN PRIVATE KEY-----\n")},
		},
		{
			name:    "mismatched BEGIN and END key types",
			file:    FileInput{Path: "a.go", Status: FileStatusModified, Added: 1, Deleted: 1, StatKnown: true},
			patch:   PatchData{Path: "a.go", Patch: safePatch},
			oldSide: SourceSideData{Data: []byte("old line\n-----BEGIN RSA PRIVATE KEY-----\nbody\n-----END EC PRIVATE KEY-----\n")},
			newSide: SourceSideData{Data: []byte(goodNew)},
		},
		{
			name:    "line content mismatch",
			file:    FileInput{Path: "a.go", Status: FileStatusModified, Added: 1, Deleted: 1, StatKnown: true},
			patch:   PatchData{Path: "a.go", Patch: safePatch},
			oldSide: SourceSideData{Data: []byte("different line\n")},
			newSide: SourceSideData{Data: []byte(goodNew)},
		},
		{
			name:    "source truncated",
			file:    FileInput{Path: "a.go", Status: FileStatusModified, Added: 1, Deleted: 1, StatKnown: true},
			patch:   PatchData{Path: "a.go", Patch: safePatch},
			oldSide: SourceSideData{Data: []byte(goodOld), Truncated: true},
			newSide: SourceSideData{Data: []byte(goodNew)},
		},
		{
			name:    "merge baseline ambiguous",
			file:    FileInput{Path: "a.go", Status: FileStatusModified, Added: 1, Deleted: 1, StatKnown: true},
			patch:   PatchData{Path: "a.go", Patch: safePatch},
			oldSide: SourceSideData{Data: []byte(goodOld), BaselineAmbiguous: true},
			newSide: SourceSideData{Data: []byte(goodNew)},
		},
		{
			name:    "source budget exceeded",
			file:    FileInput{Path: "a.go", Status: FileStatusModified, Added: 1, Deleted: 1, StatKnown: true},
			patch:   PatchData{Path: "a.go", Patch: safePatch},
			oldSide: SourceSideData{BudgetExceeded: true},
			newSide: SourceSideData{Data: []byte(goodNew)},
		},
		{
			name:    "source missing on required side",
			file:    FileInput{Path: "a.go", Status: FileStatusModified, Added: 1, Deleted: 1, StatKnown: true},
			patch:   PatchData{Path: "a.go", Patch: safePatch},
			oldSide: SourceSideData{Missing: true},
			newSide: SourceSideData{Data: []byte(goodNew)},
		},
		{
			name:    "added file with deletion line",
			file:    FileInput{Path: "a.go", Status: FileStatusAdded, Added: 1, Deleted: 1, StatKnown: true},
			patch:   PatchData{Path: "a.go", Patch: safePatch},
			newSide: SourceSideData{Data: []byte(goodNew)},
		},
		{
			name:    "deleted file with addition line",
			file:    FileInput{Path: "a.go", Status: FileStatusDeleted, Added: 1, Deleted: 1, StatKnown: true},
			patch:   PatchData{Path: "a.go", Patch: safePatch},
			oldSide: SourceSideData{Data: []byte(goodOld)},
		},
		{
			name:     "suspicious base64 key fragment without source reader",
			file:     FileInput{Path: "a.go", Status: FileStatusModified, Added: 1, StatKnown: true},
			patch:    PatchData{Path: "a.go", Patch: "@@ -1,0 +1,1 @@\n+MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQC7\n"},
			noReader: true,
		},
		{
			name:     "orphan END marker without source reader",
			file:     FileInput{Path: "a.go", Status: FileStatusModified, Added: 1, StatKnown: true},
			patch:    PatchData{Path: "a.go", Patch: "@@ -1,0 +1,1 @@\n+-----END PRIVATE KEY-----\n"},
			noReader: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var srcReader SourceReader
			if !tc.noReader {
				srcReader = func(ctx context.Context, file FileInput, side FileSide) (SourceSideData, error) {
					if side == FileSideOld {
						return tc.oldSide, nil
					}
					return tc.newSide, nil
				}
			}
			req, err := Prepare(context.Background(), PrepareInput{
				Scope: ScopeAll,
				Files: []FileInput{tc.file},
				PatchReader: func(ctx context.Context, file FileInput, maxBytes int64) (PatchData, error) {
					return tc.patch, nil
				},
				SourceReader: srcReader,
			})
			if err != nil {
				t.Fatalf("Prepare error: %v", err)
			}
			if req.Stats.DegradedPrivacyFiles != 1 {
				t.Fatalf("DegradedPrivacyFiles = %d, want 1", req.Stats.DegradedPrivacyFiles)
			}
			if req.Stats.IncludedPatchFiles != 0 {
				t.Fatalf("IncludedPatchFiles = %d, want 0", req.Stats.IncludedPatchFiles)
			}
			if !req.Stats.SummaryOnly {
				t.Fatal("expected SummaryOnly = true when sole file is degraded")
			}
			if strings.Contains(req.User, "old line") || strings.Contains(req.User, "new line") || strings.Contains(req.User, "MIIEvQ") {
				t.Fatalf("degraded patch body leaked into prompt:\n%s", req.User)
			}
		})
	}
}

func TestSourceSideCumulativeBudgetExhaustion(t *testing.T) {
	// 17 files * 2 MiB each = 34 MiB > MaxSourceTotalBytes (32 MiB).
	const filesCount = 17
	files := make([]FileInput, filesCount)
	for i := range files {
		files[i] = FileInput{
			Path:      fmt.Sprintf("pkg/file%02d.go", i),
			Status:    FileStatusAdded,
			Added:     1,
			StatKnown: true,
		}
	}
	bigBuf := make([]byte, MaxSourceFileBytes)
	copy(bigBuf, []byte("package p\n"))
	for i := len("package p\n"); i < len(bigBuf); i++ {
		bigBuf[i] = 'a'
	}

	req, err := Prepare(context.Background(), PrepareInput{
		Scope: ScopeAll,
		Files: files,
		PatchReader: func(ctx context.Context, file FileInput, maxBytes int64) (PatchData, error) {
			return PatchData{Path: file.Path, Patch: "@@ -0,0 +1,1 @@\n+package p\n"}, nil
		},
		SourceReader: func(ctx context.Context, file FileInput, side FileSide) (SourceSideData, error) {
			return SourceSideData{Path: file.Path, Data: bigBuf, SizeBytes: len(bigBuf)}, nil
		},
	})
	if err != nil {
		t.Fatalf("Prepare error: %v", err)
	}
	if req.Stats.DegradedPrivacyFiles < 1 {
		t.Fatalf("expected at least 1 degraded file after exhausting 32 MiB source budget, got %d", req.Stats.DegradedPrivacyFiles)
	}
	if req.Stats.IncludedPatchFiles != 16 {
		t.Fatalf("IncludedPatchFiles = %d, want 16 (32 MiB / 2 MiB)", req.Stats.IncludedPatchFiles)
	}
}

func TestRedactSecretsAndOptionalFields(t *testing.T) {
	raw := strings.Join([]string{
		`ghp_1234567890abcdefghij1234567890`,
		`sk-proj-1234567890abcdefghijklmn`,
		`AKIAIOSFODNN7EXAMPLE`,
		`Authorization: Bearer supersecrettokenvalue1234`,
		`https://alice:s3cr3tpass@example.com/repo`,
		`password := "mySuperSecretPass"`,
		`api_key = "anotherSecretValue"`,
		`apiKey: string`,
		`if password == other {}`,
		`token := getToken()`,
	}, "\n")

	red, n := RedactText(raw)
	if n != 7 {
		t.Fatalf("RedactText count = %d, want 7\nredacted:\n%s", n, red)
	}
	for _, secret := range []string{
		"ghp_1234567890abcdefghij1234567890",
		"sk-proj-1234567890abcdefghijklmn",
		"AKIAIOSFODNN7EXAMPLE",
		"supersecrettokenvalue1234",
		"s3cr3tpass",
		"mySuperSecretPass",
		"anotherSecretValue",
	} {
		if strings.Contains(red, secret) {
			t.Errorf("secret %q was not redacted:\n%s", secret, red)
		}
	}
	for _, keep := range []string{"apiKey: string", "if password == other {}", "token := getToken()"} {
		if !strings.Contains(red, keep) {
			t.Errorf("non-secret code %q was wrongly altered:\n%s", keep, red)
		}
	}

	// Secret placed past MaxExistingDescriptionRunes must still be redacted before truncation.
	apiKey := "sk-live-current-key-99999999"
	longDesc := strings.Repeat("a", 500) + " ghp_1234567890abcdefghij1234567890 " + strings.Repeat("b", 700)
	req, err := Prepare(context.Background(), PrepareInput{
		Scope:               ScopeAll,
		Files:               []FileInput{{Path: "app.go", Status: FileStatusModified, Added: 1, StatKnown: true}},
		ExistingDescription: longDesc,
		RecentSubjects: []string{
			"feat: normal commit",
			"oops -----BEGIN PRIVATE KEY----- leaked",
			"fix: contains " + apiKey,
		},
		Instructions:  "Use Chinese Conventional Commits",
		RedactSecrets: true,
		CurrentAPIKey: apiKey,
		PatchReader: func(ctx context.Context, file FileInput, maxBytes int64) (PatchData, error) {
			return PatchData{Path: file.Path, Patch: "@@ -1,0 +1,1 @@\n+const x = 1\n"}, nil
		},
	})
	if err != nil {
		t.Fatalf("Prepare error: %v", err)
	}
	if strings.Contains(req.User, "ghp_1234567890abcdefghij1234567890") {
		t.Fatal("secret in existing description leaked")
	}
	if !req.Stats.ExistingDescriptionTruncated {
		t.Fatal("expected ExistingDescriptionTruncated = true")
	}
	if req.Stats.IncludedRecentSubjects != 1 || req.Stats.OmittedRecentSubjects != 2 {
		t.Fatalf("recent subjects stats = (%d included, %d omitted), want (1, 2)", req.Stats.IncludedRecentSubjects, req.Stats.OmittedRecentSubjects)
	}

	// Instructions containing CurrentAPIKey must fail closed with ErrPrivacyBlocked.
	_, err = Prepare(context.Background(), PrepareInput{
		Scope:         ScopeAll,
		Files:         []FileInput{{Path: "app.go", Status: FileStatusModified}},
		Instructions:  "please mention " + apiKey,
		CurrentAPIKey: apiKey,
	})
	if !errors.Is(err, ErrPrivacyBlocked) {
		t.Fatalf("expected ErrPrivacyBlocked for API key in instructions, got %v", err)
	}

	// Final gate rejects JSON-escaped API key and private key marker.
	if err := ValidatePreparedContent("sys", `escaped "sk-test\u0026key"`, "sk-test&key"); !errors.Is(err, ErrPrivacyBlocked) {
		t.Fatalf("expected ErrPrivacyBlocked for JSON-escaped API key, got %v", err)
	}
	if err := ValidatePreparedContent("sys", "PuTTY-User-Key-File-3: ssh-rsa\n", ""); !errors.Is(err, ErrPrivacyBlocked) {
		t.Fatalf("expected ErrPrivacyBlocked for PuTTY header, got %v", err)
	}
}

func TestEmptyOnlySensitiveAndUnsafePaths(t *testing.T) {
	if _, err := Prepare(context.Background(), PrepareInput{Scope: ScopeAll}); !errors.Is(err, ErrEmptyScope) {
		t.Fatalf("empty scope err = %v, want ErrEmptyScope", err)
	}
	if _, err := Prepare(context.Background(), PrepareInput{
		Scope: ScopeAll,
		Files: []FileInput{
			{Path: ".env", Status: FileStatusModified},
			{Path: "safe.txt", OldPath: "id_rsa", Status: FileStatusRenamed},
		},
	}); !errors.Is(err, ErrOnlySensitive) {
		t.Fatalf("only sensitive err = %v, want ErrOnlySensitive", err)
	}

	secretPath := "dir/sk-1234567890abcdefghijklmn.txt"
	req, err := Prepare(context.Background(), PrepareInput{
		Scope: ScopeAll,
		Files: []FileInput{
			{Path: secretPath, Status: FileStatusAdded},
			{Path: "main.go", Status: FileStatusModified, Added: 1, StatKnown: true},
		},
		RedactSecrets: true,
	})
	if err != nil {
		t.Fatalf("Prepare error: %v", err)
	}
	if strings.Contains(req.User, "sk-1234567890abcdefghijklmn") {
		t.Fatal("unsafe path leaked into prompt")
	}
	if req.Stats.OmittedPrivacyFiles != 1 {
		t.Fatalf("OmittedPrivacyFiles = %d, want 1", req.Stats.OmittedPrivacyFiles)
	}
}
