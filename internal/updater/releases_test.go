package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type releaseTransport func(*http.Request) (*http.Response, error)

func (fn releaseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func jsonResponse(data string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(data))}
}

func TestReleaseChannels(t *testing.T) {
	t.Parallel()
	const asset = "update-darwin-arm64.json"
	const index = "https://api.github.com/repos/org/app/releases?per_page=100&page=1"
	const downloads = "https://github.com/org/app/releases/"
	const mirror = "https://mirror.example/"
	for _, tc := range []struct {
		current, latest, want string
		stable                bool
	}{
		{"0.6.1", "0.6.2", "0.6.2", true},
		{"0.7.0-beta.1", "0.6.2", "0.7.0-beta.10", false},
		{"v0.7.0-beta.10", "0.7.0", "0.7.0", false},
	} {
		t.Run(tc.current, func(t *testing.T) {
			feed := downloads + "latest/download/" + asset
			if !tc.stable {
				feed = downloads + "download/v" + tc.want + "/" + asset
			}
			client := &http.Client{Transport: releaseTransport(func(req *http.Request) (*http.Response, error) {
				if req.Header.Get("Authorization") != "" || req.Header.Get("User-Agent") != userAgent {
					return nil, errors.New("unexpected request headers")
				}
				switch req.URL.String() {
				case mirror + index:
					if tc.stable {
						return nil, errors.New("stable used the API")
					}
					return jsonResponse(fmt.Sprintf(`[
                        {"tag_name":"v4.1.0","draft":true,"assets":[{"name":"%[1]s"}]},
                        {"tag_name":"v3.0.0","assets":[{"name":"update-linux-amd64.json"}]},
                        {"tag_name":"nightly","assets":[{"name":"%[1]s"}]},
                        {"tag_name":"v1.0.0","assets":[{"name":"%[1]s","state":"open"}]},
                        {"tag_name":"v0.7.0-beta.10","prerelease":true,"assets":[{"name":"%[1]s","state":"uploaded"}]},
                        {"tag_name":"v0.7.0-beta.2","prerelease":true,"assets":[{"name":"%[1]s"}]},
                        {"tag_name":"v%[2]s","assets":[{"name":"%[1]s"}]}
                    ]`, asset, tc.latest)), nil
				case mirror + feed:
					return jsonResponse(`{"version":"` + tc.want + `","url":"https://github.com/org/app/archive.tar.gz","signature":"sig"}`), nil
				default:
					return nil, fmt.Errorf("unexpected URL: %s", req.URL)
				}
			})}
			src := NewMirrorSource(Options{Repo: "org/app", Target: "darwin-arm64", Mirror: MirrorAuto, Mirrors: []MirrorPreset{{ID: "m", URL: mirror}}, HTTPClient: client})
			body, err := src.Manifest(t.Context(), IsPrerelease(tc.current))
			if err != nil {
				t.Fatal(err)
			}
			defer body.Close()
			data, err := io.ReadAll(body)
			if err != nil || !strings.Contains(string(data), `"version":"`+tc.want+`"`) || src.ActiveMirror() != mirror {
				t.Fatalf("manifest %s, mirror %s, err %v", data, src.ActiveMirror(), err)
			}
		})
	}
}

func TestReleaseManifestFallbackAndCancellation(t *testing.T) {
	t.Parallel()
	client := &http.Client{Transport: releaseTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host {
		case "api.github.com":
			return jsonResponse(`[{"tag_name":"v0.7.0-beta.2","assets":[{"name":"update-linux-amd64.json"}]}]`), nil
		case "mirror.example":
			return jsonResponse(`{"version":"9.0.0-rc.1"}`), nil
		case "github.com":
			if strings.Contains(req.URL.Path, "/latest/") {
				return jsonResponse(`{"version":"0.6.2"}`), nil
			}
			return jsonResponse(`{"version":"0.7.0-beta.2"}`), nil
		default:
			return nil, errors.New("unexpected URL")
		}
	})}
	src := NewMirrorSource(Options{Target: "linux-amd64", Mirror: "https://mirror.example/", FallbackDirect: true, HTTPClient: client})
	for _, pre := range []bool{true, false} {
		body, err := src.Manifest(t.Context(), pre)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(body)
		body.Close()
		if err != nil || strings.Contains(string(data), "9.0.0") {
			t.Fatalf("bad fallback manifest %s, error %v", data, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := src.Manifest(ctx, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled check: %v", err)
	}
}

func TestBetaProbeBeforeDiscoveryAndAfterTagChange(t *testing.T) {
	t.Parallel()
	const prefix = "/https://github.com/org/app/releases/download/"
	const asset = "/update-linux-amd64.json"
	client := &http.Client{Transport: releaseTransport(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case prefix + "v0.7.0-beta.1" + asset:
			return jsonResponse(`{"version":"0.7.0-beta.1"}`), nil
		case "/https://api.github.com/repos/org/app/releases":
			if req.URL.Query().Get("page") == "1" {
				return jsonResponse("[" + strings.Repeat(`{"draft":true},`, 99) + `{"tag_name":"v2.0.0","assets":[]}]`), nil
			}
			return jsonResponse(`[{"tag_name":"v0.7.0-beta.2","assets":[{"name":"update-linux-amd64.json"}]}]`), nil
		case prefix + "v0.7.0-beta.2" + asset:
			if req.URL.Host == "stale.example" {
				return jsonResponse(`{"version":"0.7.0-beta.1"}`), nil
			}
			return jsonResponse(`{"version":"0.7.0-beta.2"}`), nil
		default:
			return nil, fmt.Errorf("unexpected URL: %s", req.URL)
		}
	})}
	src := NewMirrorSource(Options{
		Repo: "org/app", Target: "linux-amd64", CurrentVersion: "0.7.0-beta.1", HTTPClient: client,
		Mirrors: []MirrorPreset{{ID: "stale", URL: "https://stale.example/"}, {ID: "fresh", URL: "https://fresh.example/"}},
	})
	if got := src.ProbeMirrors(t.Context()); len(got) != 2 || got[0].Err != nil || got[1].Err != nil {
		t.Fatalf("manual probe of installed beta: %+v", got)
	}
	body, err := src.Manifest(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	body.Close()
	if got := src.LastProbeResults(); len(got) != 2 || got[0].ID != "fresh" || got[0].Err != nil || got[1].Err == nil {
		t.Fatalf("expected new probes rejecting the stale mirror: %+v", got)
	}
}
