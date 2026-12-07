package github

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestGitHubPullRequestsAndChecks(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	const pull = `{"number":12,"title":"Fix tests","state":"open","draft":true,"head":{"ref":"feature","sha":"` + sha + `","repo":{"full_name":"fork/project"}},"base":{"ref":"main","repo":{"full_name":"octo/project"}},"user":{"login":"contributor"}}`
	const repoPath = "/repos/octo/project"
	var created bool
	svc := Service{httpClient: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" {
			t.Fatal(r.URL.Host)
		}
		status, body := http.StatusOK, ""
		headers := make(http.Header)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == repoPath+"/pulls":
			q := r.URL.Query()
			if r.Header.Get("Authorization") != "" || q.Get("page") != "2" || q.Get("state") != "all" {
				t.Fatal("public list did not preserve the requested filter and page")
			}
			headers.Set("Link", `<https://api.github.com/repos/octo/project/pulls?page=3>; rel="next"`)
			body = "[" + pull + "]"
		case r.Method == http.MethodGet && r.URL.Path == repoPath+"/commits/"+sha+"/check-runs":
			body = `{"total_count":2,"check_runs":[{"status":"completed","conclusion":"success"},{"status":"in_progress"}]}`
		case r.Method == http.MethodGet && r.URL.Path == repoPath+"/commits/"+sha+"/status":
			body = `{"total_count":1,"statuses":[{"state":"failure"}]}`
		case r.Method == http.MethodPost && r.URL.Path == repoPath+"/pulls":
			var sent map[string]string
			if r.Header.Get("Authorization") != "Bearer synthetic" || r.Header.Get("Content-Type") != "application/json" {
				t.Fatal("authenticated create missing request headers")
			}
			if err := json.NewDecoder(r.Body).Decode(&sent); err != nil || sent["head"] != "fork:feature" || sent["base"] != "main" || sent["title"] != "Fix tests" || sent["body"] != "test details" {
				t.Fatalf("unexpected create payload %q: %v", sent, err)
			}
			created = true
			status, body = http.StatusCreated, pull
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL)
		}
		return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	rows, next, err := svc.PullRequests(t.Context(), Auth{}, "octo/project", "all", 2)
	if err != nil || len(rows) != 1 || !next || !rows[0].Draft || rows[0].Head.CommitID != sha || rows[0].URL("octo/project") != "https://github.com/octo/project/pull/12" {
		t.Fatalf("unexpected pull listing: %+v, next=%t, error=%v", rows, next, err)
	}
	checks, err := svc.PullChecks(t.Context(), Auth{}, "octo/project", sha)
	if err != nil || checks != (PullCheckSummary{Passed: 1, Failed: 1, Pending: 1}) {
		t.Fatalf("checks=%+v, error=%v", checks, err)
	}
	draft := PullRequestDraft{HeadRepo: "fork/project", Head: "feature", Base: "main", Title: " Fix tests ", Body: "test details"}
	if _, err := svc.CreatePullRequest(t.Context(), Auth{}, "octo/project", draft); err == nil || created {
		t.Fatal("create allowed anonymous authentication")
	}
	pr, err := svc.CreatePullRequest(t.Context(), Auth{token: "synthetic", login: "octo"}, "octo/project", draft)
	if err != nil || pr.Number != 12 || !created {
		t.Fatalf("creation result=%+v, error=%v", pr, err)
	}
}
