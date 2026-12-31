package uiapp

import (
	"context"
	"jjgo/internal/i18n"
	"jjgo/internal/jj"
	"testing"
)

func TestDoctorMissingIdentityAndRemoteAction_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	dir := createRealTestRepo(t)
	res := jj.NewExecRunner("jj").Run(context.Background(), jj.RunRequest{Dir: dir, Args: []string{"config", "set", "--repo", "user.email", `"   "`}})
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	a, tt, q := newTestApp(t, i18n.LocaleEn)
	a.OpenDirectory(dir)
	waitUntil(t, tt, q, "doctor warning", func() bool {
		p := a.activeProject()
		return p != nil && !p.Loading && tt.HasText(a.tr.T("doctor.warning"))
	})
	if err := tt.Click(a.tr.T("doctor.warning")); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "actionable configuration instructions", func() bool { return tt.HasText(a.tr.T("doctor.missing_email")) })
	if tt.HasText(a.tr.T("doctor.missing_name")) {
		t.Fatal("doctor reported a configured name missing")
	}
	p := a.activeProject()
	p.DoctorUI.nameSig.Set("upstream")
	p.DoctorUI.urlSig.Set("https://example.invalid/remote")
	tt.Frame()
	if err := tt.Click(a.tr.T("doctor.add")); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, q, "new remote in refreshed snapshot", func() bool { return !p.Loading && len(p.Remotes) == 1 && p.Remotes[0].Name == "upstream" })
}
