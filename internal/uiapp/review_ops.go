package uiapp

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/oneo-me/onevra/source/components"
	"jjgo/internal/jj"
	"jjgo/internal/review"
)

func (a *App) initGitRefBackend(p *ProjectUIState) {
	client, id, root := p.Project.Client, p.ID, p.Project.Path
	timeout := time.Duration(a.cfg.RemoteTimeoutSec) * time.Second
	reviewsDir := a.reviewsDir
	p.ReviewBusy = true
	a.goBG(func() {
		ctx := context.Background()
		gitDir, err := client.GitRoot(ctx)
		var backend *review.GitRefBackend
		var records []review.Record
		var migrationErr error
		if err == nil && gitDir == "" {
			err = errors.New("empty Git root")
		}
		if err == nil {
			backend = review.NewGitRefBackend(gitDir, timeout)
			migrationErr = review.MigrateLegacyStore(ctx, backend, reviewsDir, root)
			records, err = backend.LoadAll(ctx)
		}
		a.postUI(func() {
			if a.projects[id] != p {
				return
			}
			p.ReviewBusy = false
			if err != nil {
				p.ReviewStoreErr = err.Error()
				return
			}
			p.GitRefBackend = backend
			p.setReviewRecords(records)
			if migrationErr != nil {
				p.ReviewStoreErr = migrationErr.Error()
			}
		})
	})
}

// setReviewRecords replaces the UI-only snapshot with data read from Git.
func (p *ProjectUIState) setReviewRecords(records []review.Record) {
	store := review.EmptyStore(p.Project.Path)
	_, _ = store.MergeRecords(records)
	p.ReviewStore = store
	p.invalidateReviewCheckboxes()
	p.syncReviewNoteFromStore(p.selectedRevision())
}

// saveReview publishes state or continues a guarded operation only after Git
// has accepted the local edit. Actions are serialized within this project.
func (a *App) saveReview(p *ProjectUIState, edit func(*review.Store) error, onSaved func()) {
	if p == nil || p.GitRefBackend == nil || p.ReviewBusy {
		return
	}
	p.ReviewBusy = true
	p.StatusErr, p.ToastMsg = "", ""
	backend, id := p.GitRefBackend, p.ID
	a.goBG(func() {
		records, err := review.EditGitRecords(context.Background(), backend, edit)
		a.postUI(func() {
			if a.projects[id] != p {
				return
			}
			p.ReviewBusy = false
			if err != nil {
				p.invalidateReviewCheckboxes()
				p.StatusErr = err.Error()
				return
			}
			p.setReviewRecords(records)
			if onSaved != nil {
				onSaved()
			}
			if !p.Loading {
				msg := a.tr.T("toast.review_saved")
				p.ToastMsg = msg
				a.pushToast(components.ToastSuccess, msg)
			}
		})
	})
}

func (a *App) pushReviewRecords(p *ProjectUIState) {
	if p == nil || p.GitRefBackend == nil || p.Loading || p.ReviewBusy || len(p.Remotes) == 0 {
		return
	}
	remote := p.Remotes[0].Name
	for _, r := range p.Remotes {
		if r.Name == "origin" {
			remote = r.Name
			break
		}
	}
	if strings.TrimSpace(remote) == "" {
		return
	}
	p.ReviewBusy = true
	p.StatusErr, p.ToastMsg = "", ""
	backend, id, root, reviewsDir := p.GitRefBackend, p.ID, p.Project.Path, a.reviewsDir
	a.goBG(func() {
		records, migrationErr, err := pushGitReviews(context.Background(), backend, reviewsDir, root, remote)
		a.postUI(func() {
			if a.projects[id] != p {
				return
			}
			p.ReviewBusy = false
			p.finishReviewPush(records, migrationErr)
			if err != nil {
				p.StatusErr = a.tr.Tf("err.review_sync_failed", err)
				return
			}
			msg := a.tr.T("toast.review_synced")
			p.ToastMsg = msg
			a.pushToast(components.ToastSuccess, msg)
		})
	})
}

func pushGitReviews(ctx context.Context, backend *review.GitRefBackend, reviewsDir, root, remote string) ([]review.Record, error, error) {
	migrationErr := review.MigrateLegacyStore(ctx, backend, reviewsDir, root)
	if migrationErr != nil {
		return nil, migrationErr, migrationErr
	}
	records, err := backend.SyncRemote(ctx, remote)
	return records, nil, err
}

func (p *ProjectUIState) finishReviewPush(records []review.Record, migrationErr error) {
	p.ReviewStoreErr = ""
	if migrationErr != nil {
		p.ReviewStoreErr = migrationErr.Error()
	}
	if records != nil {
		p.setReviewRecords(records)
	}
}

func (a *App) execPush(p *ProjectUIState, opts jj.GitPushOptions, syncReviews bool) {
	if p == nil || p.Project == nil || p.Loading || p.ReviewBusy {
		return
	}
	if syncReviews && strings.TrimSpace(opts.Remote) == "" {
		return // A combined push must use the same explicit remote for both refs.
	}
	opts.DryRun = false
	p.Loading = true
	p.ReviewBusy = syncReviews
	p.BusyMsg = a.tr.T("status.loading")
	p.StatusErr, p.ToastMsg = "", ""
	reviewUnavailable := a.tr.T("err.review_store_unavailable")
	client, id, backend, root, reviewsDir := p.Project.Client, p.ID, p.GitRefBackend, p.Project.Path, a.reviewsDir
	a.goBG(func() {
		ctx := context.Background()
		_, codeErr := client.GitPush(ctx, opts)
		var records []review.Record
		var migrationErr, reviewErr error
		if codeErr == nil && syncReviews {
			if backend == nil {
				reviewErr = errors.New(reviewUnavailable)
			} else {
				records, migrationErr, reviewErr = pushGitReviews(ctx, backend, reviewsDir, root, opts.Remote)
			}
		}
		a.postUI(func() {
			if a.projects[id] != p {
				return
			}
			p.Loading, p.ReviewBusy = false, false
			p.BusyMsg = ""
			if codeErr != nil {
				p.StatusErr = a.localizeRemoteError(codeErr)
				return
			}
			if syncReviews && backend != nil {
				p.finishReviewPush(records, migrationErr)
			}
			a.RefreshProject(p, true)
			if reviewErr != nil {
				p.StatusErr = a.tr.Tf("err.review_push_after_code", reviewErr)
			} else {
				msg := a.tr.T("toast.pushed")
				p.ToastMsg = msg
				a.pushToast(components.ToastSuccess, msg)
			}
		})
	})
}
