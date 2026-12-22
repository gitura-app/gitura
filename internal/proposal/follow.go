package proposal

import (
	"context"
	"fmt"
	"time"

	"app/internal/agentstore"
	"app/internal/guide"
	imodel "app/internal/model"
	"app/models"
)

// notice reports that source proposed n replies on pr.
func (s *Store) notice(pr imodel.PRID, source string, n int) {
	if s.OnNotice == nil {
		return
	}
	title := fmt.Sprintf("%d replies to review on %s", n, pr)
	if n == 1 {
		title = fmt.Sprintf("1 reply to review on %s", pr)
	}
	s.OnNotice(imodel.Notice{Kind: imodel.NoticeProposal, Title: title, Body: source, ID: pr.String()})
}

// noticeProposed reports the proposals rows log after b, once per pull request and source; a following store
// learns of them only through here.
func (s *Store) noticeProposed(rows []models.ReplyProposalEvent, b agentstore.Startup) {
	type batch struct{ pr, source string }
	var order []batch
	prs, proposed := map[batch]imodel.PRID{}, map[batch]map[string]bool{}
	for _, r := range rows {
		if r.Kind != KindProposed && r.Kind != KindRevised || b.Before(r.ID, r.CreatedAt) {
			continue
		}
		pr := imodel.PRID{Owner: r.Owner, Repo: r.Repo, Number: r.Number}
		k := batch{pr.Key(), r.Source}
		if proposed[k] == nil {
			order = append(order, k)
			prs[k], proposed[k] = pr, map[string]bool{}
		}
		proposed[k][r.ProposalID] = true
	}
	for _, k := range order {
		s.notice(prs[k], k.source, len(proposed[k]))
	}
}

// Follow reports, like its own, the changes other processes sharing the database make, such as an agent's MCP
// server running while the app was closed. See agentstore.FollowTables.
func (s *Store) Follow(ctx context.Context, every time.Duration) {
	s.following.Store(true)
	// Proposals from before following are old news, even when the first reads fail and a later one finds them.
	// Counted across accounts, as none may be signed in yet.
	since := agentstore.StartupOf(ctx, "proposal", s.everyEvent(), s.now())
	agentstore.FollowTables(ctx, every, "proposal", agentstore.Tables{
		Fingerprint: func(ctx context.Context) (string, string, error) {
			return agentstore.Fingerprint(ctx, s.proposals(ctx), "updated_at")
		},
		// Changes are reported by pull request, as OnChange is, so the IDs here are references to those.
		UpdatedAfter: func(ctx context.Context, after string) ([]string, error) {
			t, err := agentstore.ParseStamp(after)
			if err != nil {
				return nil, err
			}
			rows, err := s.proposals(ctx).WhereGt("updated_at", t).Distinct().Select("owner", "repo", "number").Get[imodel.PRID](ctx)
			out := make([]string, len(rows))
			for i, pr := range rows {
				out[i] = pr.String()
			}
			return out, err
		},
		ChangesAfter: func(ctx context.Context, seq int64) ([]agentstore.Change, error) {
			// Without the bodies: the first poll reads the whole log.
			rows, err := s.events(ctx).WhereGt("id", seq).OrderBy("id").
				Select("id", "proposal_id", "kind", "source", "owner", "repo", "number", "created_at").Get[models.ReplyProposalEvent](ctx)
			if err != nil {
				return nil, err
			}
			s.noticeProposed(rows, since)
			out := make([]agentstore.Change, len(rows))
			for i, r := range rows {
				out[i] = agentstore.Change{ID: guide.FormatPRRef(r.Owner, r.Repo, r.Number), Seq: r.ID}
			}
			return out, nil
		},
	}, s.changedRef)
}

// changedRef is changed for a pull request reference; "" is rows being added or removed.
func (s *Store) changedRef(ref string) {
	owner, repo, number, err := guide.ParsePRRef(ref)
	if err != nil {
		s.changed(imodel.PRID{})
		return
	}
	s.changed(imodel.PRID{Owner: owner, Repo: repo, Number: number})
}
