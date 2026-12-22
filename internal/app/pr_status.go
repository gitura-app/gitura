package app

import (
	"context"
	"errors"
	"fmt"

	"app/internal/ghapi"
	"app/internal/model"
	"app/internal/review"
)

// maxStatuses caps the pull requests, and the branches, one status query names.
const maxStatuses = 100

// PRStatuses answers q from GitHub, and with q.Watch keeps reporting changes to what it found as "pr:updated".
//
// Error prefixes: "validation:", "auth:", "github:"; when only part could be read, the result's Error says why.
func (a *App) PRStatuses(q model.PRStatusQuery) (model.PRStatusResult, error) {
	if err := checkStatusQuery(q); err != nil {
		return model.PRStatusResult{}, err
	}
	if a.github() == nil {
		return model.PRStatusResult{}, fmt.Errorf("auth: not authenticated")
	}
	out := model.PRStatusResult{PRs: []*model.PRStatus{}, Heads: []*model.PRStatus{}}
	var errs []error
	if len(q.PRs) > 0 {
		found, err := a.fetchStatuses(a.ctx, q.PRs)
		out.PRs, errs = append(out.PRs, found...), append(errs, err)
	}
	if len(q.Heads) > 0 {
		found, err := ghapi.LookupPRs(a.ctx, a.gitHubHTTP(), q.Heads)
		out.Heads, errs = append(out.Heads, found...), append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		if !anyStatus(out.PRs) && !anyStatus(out.Heads) {
			return model.PRStatusResult{}, err
		}
		out.Error = err.Error()
	}
	if q.Watch {
		a.watch().Watch(append(append([]*model.PRStatus{}, out.PRs...), out.Heads...)...)
	}
	return out, nil
}

func (a *App) fetchStatuses(ctx context.Context, ids []model.PRID) ([]*model.PRStatus, error) {
	return ghapi.FetchPRStatuses(ctx, a.gitHubHTTP(), ids)
}

func checkStatusQuery(q model.PRStatusQuery) error {
	if len(q.PRs) > maxStatuses || len(q.Heads) > maxStatuses {
		return fmt.Errorf("validation: ask for at most %d pull requests and %d branches at a time", maxStatuses, maxStatuses)
	}
	for _, id := range q.PRs {
		if err := review.CheckID(id); err != nil {
			return err
		}
	}
	for _, h := range q.Heads {
		// A branch's repository is named like a pull request's.
		if h.Branch == "" || review.CheckID(model.PRID{Owner: h.Owner, Repo: h.Repo, Number: 1}) != nil {
			return fmt.Errorf("validation: %q is not a branch of an owner/repo", h.Owner+"/"+h.Repo+":"+h.Branch)
		}
	}
	return nil
}

func anyStatus(statuses []*model.PRStatus) bool {
	for _, s := range statuses {
		if s != nil {
			return true
		}
	}
	return false
}
