package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"golang.org/x/mod/semver"
)

// IsPrerelease uses the version embedded by mygo build, including VERSION overrides.
func IsPrerelease(version string) bool {
	return semver.Prerelease("v"+strings.TrimPrefix(version, "v")) != ""
}

// Keep the expected release tag with the URL used by both probes and downloads.
type manifestFeed struct {
	url string
	tag string
}

func (s *MirrorSource) feedForTag(tag string) manifestFeed {
	if tag == "latest" {
		return manifestFeed{url: s.manifestURL, tag: tag}
	}
	feed := strings.Replace(s.manifestURL, "/releases/latest/download/", "/releases/download/"+url.PathEscape(tag)+"/", 1)
	return manifestFeed{url: feed, tag: tag}
}

type githubRelease struct {
	Tag    string `json:"tag_name"`
	Draft  bool   `json:"draft"`
	Assets []struct {
		Name  string `json:"name"`
		State string `json:"state"`
	} `json:"assets"`
}

// Discover the tag before probing mirrors. The latest stable release may
// predate the first uploaded manifest for this platform.
func (s *MirrorSource) prereleaseManifest(ctx context.Context) (manifestFeed, error) {
	feed, ok := strings.CutPrefix(s.manifestURL, "https://github.com/")
	repo, asset, found := strings.Cut(feed, "/releases/latest/download/")
	if !ok || !found || strings.Count(repo, "/") != 1 || strings.ContainsAny(repo+asset, "?#") || strings.Contains(asset, "/") {
		return manifestFeed{}, errors.New("prerelease discovery requires a GitHub Releases feed")
	}
	const perPage = 100
	var best string
	for page := 1; page <= 10; page++ {
		endpoint := fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=%d&page=%d", repo, perPage, page)
		releases, err := s.releasePage(ctx, endpoint)
		if err != nil {
			return manifestFeed{}, err
		}
		for _, release := range releases {
			if release.Draft || !semver.IsValid(release.Tag) || semver.Compare(release.Tag, best) <= 0 {
				continue
			}
			for _, file := range release.Assets {
				if file.Name == asset && (file.State == "" || file.State == "uploaded") {
					best = release.Tag
					break
				}
			}
		}
		if len(releases) < perPage {
			break
		}
	}
	if best == "" {
		return manifestFeed{}, fmt.Errorf("no published GitHub release contains %s", asset)
	}
	return s.feedForTag(best), nil
}

func (s *MirrorSource) releasePage(ctx context.Context, endpoint string) ([]githubRelease, error) {
	// The API is not a release asset. Some asset mirrors cannot serve it.
	// Respect an explicit ban on direct access even during discovery.
	s.mu.RLock()
	var prefixes []string
	if s.mode == MirrorDirect || s.fallbackDirect {
		prefixes = append(prefixes, "")
	}
	if s.mode == "fixed" {
		prefixes = append(prefixes, s.fixedMirror)
	} else if s.mode == MirrorAuto {
		for _, mirror := range s.mirrors {
			prefixes = append(prefixes, mirror.URL)
		}
	}
	s.mu.RUnlock()
	if len(prefixes) == 0 {
		return nil, errors.New("no reachable release index")
	}
	var errs []error
	for i, prefix := range prefixes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		releases, err := s.getReleases(ctx, prefix+endpoint, i+1 < len(prefixes))
		if err == nil {
			return releases, nil
		}
		errs = append(errs, err)
	}
	return nil, fmt.Errorf("reading GitHub releases: %w", errors.Join(errs...))
}

func (s *MirrorSource) getReleases(ctx context.Context, endpoint string, hasFallback bool) ([]githubRelease, error) {
	body, err := s.httpGetWithRetry(ctx, endpoint, hasFallback)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	// Release notes and asset metadata can span several MiB per page.
	const maxBytes = 16 << 20
	data, err := io.ReadAll(io.LimitReader(body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, errors.New("GitHub release index exceeds 16 MiB")
	}
	var releases []githubRelease
	if err := json.Unmarshal(data, &releases); err != nil {
		return nil, err
	}
	if releases == nil {
		return nil, errors.New("invalid GitHub release index")
	}
	return releases, nil
}
