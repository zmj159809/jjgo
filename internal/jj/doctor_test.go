package jj

import (
	"context"
	"path/filepath"
	"testing"
)

func TestDoctorEffectiveIdentity(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "jj-config.toml"))
	dir, runner, c := initTestJJRepo(t)
	ctx := context.Background()
	run := func(args ...string) {
		t.Helper()
		if err := resultError("config", runner.Run(ctx, RunRequest{Dir: dir, Args: args})); err != nil {
			t.Fatal(err)
		}
	}
	// Force an isolated user configuration, independent of the host identity.
	run("config", "set", "--user", "user.name", `""`)
	run("config", "set", "--user", "user.email", `""`)
	check := func(name, email string) {
		t.Helper()
		r, err := c.Doctor(ctx)
		if err != nil || r.Name != name || r.Email != email || r.Healthy() != (name != "" && email != "") {
			t.Fatalf("doctor: %+v, %v; want %q %q", r, err, name, email)
		}
	}
	check("Test User", "test@example.com")
	run("config", "unset", "--repo", "user.name")
	run("config", "set", "--repo", "user.email", `"   "`)
	check("", "")
	run("config", "set", "--user", "user.name", "Inherited Name")
	check("Inherited Name", "")
	run("config", "unset", "--repo", "user.email")
	run("config", "unset", "--user", "user.email")
	check("Inherited Name", "")
}

func TestDoctorRemoteCRUD_Slow(t *testing.T) {
	markSlowTest(t)
	t.Parallel()
	_, _, c := initTestJJRepo(t)
	ctx := context.Background()
	url1 := "https://example.invalid/test"
	url2 := "https://example.invalid/other"
	check := func(want ...Remote) {
		t.Helper()
		op, err := c.CurrentOpID(ctx, false)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := c.Remotes(ctx, op)
		if err != nil || len(rows) != len(want) {
			t.Fatalf("remotes: %+v, %v", rows, err)
		}
		for i := range rows {
			if rows[i] != want[i] {
				t.Fatalf("got %+v want %+v", rows[i], want[i])
			}
		}
	}
	if err := c.RemoteAdd(ctx, "", url1); err == nil {
		t.Fatal("accepted empty name")
	}
	if err := c.RemoteAdd(ctx, "origin", url1); err != nil {
		t.Fatal(err)
	}
	check(Remote{"origin", url1})
	if err := c.RemoteAdd(ctx, "origin", url2); err == nil {
		t.Fatal("accepted duplicate remote")
	}
	check(Remote{"origin", url1})
	if err := c.RemoteSetURL(ctx, "origin", url2); err != nil {
		t.Fatal(err)
	}
	check(Remote{"origin", url2})
	if err := c.RemoteRename(ctx, "origin", "backup"); err != nil {
		t.Fatal(err)
	}
	check(Remote{"backup", url2})
	if err := c.RemoteRemove(ctx, "backup"); err != nil {
		t.Fatal(err)
	}
	check()
}
