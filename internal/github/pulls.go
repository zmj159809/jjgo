package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	pullCommit       = regexp.MustCompile(`^[a-f0-9]{40}$`)
	temporaryPullRef = regexp.MustCompile(`^refs/remotes/jjgo-pull-[a-f0-9]{24}/head$`)
)

// PullRequest 表示 GitHub 拉取请求的核心元数据。
type PullRequest struct {
	Number   int     `json:"number"`
	Title    string  `json:"title"`
	State    string  `json:"state"`
	Draft    bool    `json:"draft"`
	MergedAt string  `json:"merged_at"`
	Head     PullRef `json:"head"`
	Base     PullRef `json:"base"`
	User     struct {
		Login string `json:"login"`
	} `json:"user"`
}

// PullRef 描述拉取请求的一端（head 或 base）引用及其所属仓库。
type PullRef struct {
	Name     string `json:"ref"`
	CommitID string `json:"sha"`
	Repo     Repo   `json:"repo"`
}

// PullRequestDraft 保存创建新拉取请求所需的表单字段。
type PullRequestDraft struct {
	HeadRepo string
	Head     string
	Base     string
	Title    string
	Body     string
}

// PullCheckSummary 汇总提交对应的检查运行（check runs）与状态（statuses）计数。
type PullCheckSummary struct {
	Passed, Failed, Pending int
	Partial                 bool
}

// URL 返回该拉取请求在 GitHub.com 上的网页链接；参数非法时返回空字符串。
func (pr PullRequest) URL(repo string) string {
	if _, err := pullRepositoryPath(repo); err != nil || pr.Number < 1 {
		return ""
	}
	return "https://github.com/" + repo + "/pull/" + strconv.Itoa(pr.Number)
}

// PullRequests 分页查询指定仓库与状态的拉取请求列表。
func (s Service) PullRequests(ctx context.Context, a Auth, repo, state string, page int) ([]PullRequest, bool, error) {
	path, err := pullRepositoryPath(repo)
	if err != nil {
		return nil, false, err
	}
	if page < 1 || (state != "open" && state != "closed" && state != "all") {
		return nil, false, errors.New("invalid pull request list request")
	}
	query := url.Values{"state": {state}, "per_page": {"20"}, "page": {strconv.Itoa(page)}}
	var rows []PullRequest
	headers, err := s.api(ctx, path+"/pulls?"+query.Encode(), a.token, &rows)
	if err != nil {
		return nil, false, err
	}
	for _, pr := range rows {
		if pr.Number < 1 || !strings.EqualFold(pr.Base.Repo.FullName, repo) || !pullCommit.MatchString(pr.Head.CommitID) {
			return nil, false, errors.New("GitHub returned an invalid pull request")
		}
	}
	return rows, strings.Contains(headers.Get("Link"), `rel="next"`), nil
}

// CreatePullRequest 在目标仓库创建拉取请求（支持同仓或跨 Fork 分支）。
func (s Service) CreatePullRequest(ctx context.Context, a Auth, repo string, draft PullRequestDraft) (PullRequest, error) {
	path, err := pullRepositoryPath(repo)
	if err != nil {
		return PullRequest{}, err
	}
	if _, err = pullRepositoryPath(draft.HeadRepo); err != nil {
		return PullRequest{}, err
	}
	if !validToken(a.token) {
		return PullRequest{}, errors.New("GitHub authentication is required to create a pull request")
	}
	draft.Title = strings.TrimSpace(draft.Title)
	if draft.Title == "" || !validPullBranch(draft.Head) || !validPullBranch(draft.Base) {
		return PullRequest{}, errors.New("a title and both branches are required")
	}
	body := struct {
		Title    string `json:"title"`
		Body     string `json:"body"`
		Head     string `json:"head"`
		Base     string `json:"base"`
		HeadRepo string `json:"head_repo,omitempty"`
	}{Title: draft.Title, Body: draft.Body, Head: draft.Head, Base: draft.Base}
	if strings.EqualFold(repo, draft.HeadRepo) {
		if draft.Head == draft.Base {
			return PullRequest{}, errors.New("choose different head and base branches")
		}
	} else {
		owner, headRepo, _ := strings.Cut(draft.HeadRepo, "/")
		baseOwner, _, _ := strings.Cut(repo, "/")
		body.Head = owner + ":" + draft.Head
		if strings.EqualFold(owner, baseOwner) {
			body.HeadRepo = headRepo
		}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return PullRequest{}, err
	}
	var result PullRequest
	_, err = s.request(ctx, http.MethodPost, path+"/pulls", a.token, bytes.NewReader(payload), http.StatusCreated, &result)
	if err == nil && (result.Number < 1 || !strings.EqualFold(result.Base.Repo.FullName, repo)) {
		err = errors.New("GitHub returned an invalid created pull request")
	}
	return result, err
}

// PullChecks 查询指定提交的检查运行与状态并汇总结果。
func (s Service) PullChecks(ctx context.Context, a Auth, repo, commitID string) (PullCheckSummary, error) {
	path, err := pullRepositoryPath(repo)
	if err != nil {
		return PullCheckSummary{}, err
	}
	if !pullCommit.MatchString(commitID) {
		return PullCheckSummary{}, errors.New("invalid pull request commit ID")
	}
	path += "/commits/" + commitID
	var runs struct {
		Total int `json:"total_count"`
		Rows  []struct {
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"check_runs"`
	}
	_, runsErr := s.api(ctx, path+"/check-runs?per_page=100", a.token, &runs)
	var statuses struct {
		Total int `json:"total_count"`
		Rows  []struct {
			State string `json:"state"`
		} `json:"statuses"`
	}
	_, statusesErr := s.api(ctx, path+"/status?per_page=100", a.token, &statuses)
	if runsErr != nil && statusesErr != nil {
		return PullCheckSummary{}, runsErr
	}
	summary := PullCheckSummary{Partial: runsErr != nil || statusesErr != nil || runs.Total > len(runs.Rows) || statuses.Total > len(statuses.Rows)}
	for _, run := range runs.Rows {
		switch {
		case run.Status != "completed":
			summary.Pending++
		case run.Conclusion == "success" || run.Conclusion == "neutral" || run.Conclusion == "skipped":
			summary.Passed++
		default:
			summary.Failed++
		}
	}
	for _, status := range statuses.Rows {
		switch status.State {
		case "success":
			summary.Passed++
		case "error", "failure":
			summary.Failed++
		default:
			summary.Pending++
		}
	}
	return summary, nil
}

// FetchPullHead 将指定 PR 的 head 引用安全拉取到本地临时引用 refs/remotes/jjgo-pull-*/head。
func (s Service) FetchPullHead(ctx context.Context, a Auth, source Source, number int, gitDir, destRef string) error {
	verified, err := Parse(source.URL)
	if err != nil || verified != source || number < 1 || !filepath.IsAbs(gitDir) || !temporaryPullRef.MatchString(destRef) {
		return errors.New("invalid pull request fetch")
	}
	refspec := fmt.Sprintf("refs/pull/%d/head:%s", number, destRef)
	args := []string{"--git-dir", gitDir,
		"-c", "protocol.allow=never", "-c", "protocol.https.allow=always", "-c", "protocol.ssh.allow=always", "-c", "http.followRedirects=false",
		"fetch", "--no-tags", "--no-write-fetch-head", "--refmap=", "--", source.URL, refspec}
	if err = execClone(ctx, "git", filepath.Dir(gitDir), args, cloneEnv(source, a), io.Discard); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("Git could not fetch the pull request. Check Git installation, remote access and credentials")
	}
	return nil
}

// --- PR 校验内部辅助 ---

func pullRepositoryPath(repo string) (string, error) {
	source, err := Parse(repo)
	if err != nil || source.Name != repo {
		return "", errors.New("invalid GitHub repository name")
	}
	return "/repos/" + repo, nil
}

func validPullBranch(branch string) bool {
	return branch != "" && strings.TrimSpace(branch) == branch && !strings.ContainsAny(branch, ":\x00\r\n")
}
