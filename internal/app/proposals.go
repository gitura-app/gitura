package app

import (
	"context"
	"fmt"

	"app/internal/ghapi"
	"app/internal/logger"
	"app/internal/model"
	"app/internal/proposal"
	"app/internal/review"
)

// replyTimeout bounds posting a proposed reply, lookups included; it must stay under proposal.ClaimTTL, so another
// window can only take the claim over once this send can no longer land.
const replyTimeout = proposal.ClaimTTL / 2

// openProposals opens user's reply proposals as the ones a serves.
func (a *App) openProposals(user int64) {
	a.proposals = proposal.NewStore(user)
	a.proposals.OnChange = func(u model.ProposalUpdate) { a.emit("proposal:updated", u) }
	a.proposals.OnNotice = a.agentNotice
}

// proposalStore returns the reply proposal store, or a "db:" error when the state database is unavailable.
func (a *App) proposalStore() (*proposal.Store, error) {
	if a.proposals == nil {
		return nil, fmt.Errorf("db: state database is not available")
	}
	return a.proposals, nil
}

// accountProposals is proposalStore once the store knows whose proposals to show.
func (a *App) accountProposals() (*proposal.Store, error) {
	s, err := a.proposalStore()
	if err != nil || s.Account == nil {
		return s, err
	}
	_, err = a.viewerLogin()
	return s, err
}

// ListProposals returns the reply proposals, newest first: only those on pr when it isn't nil, and only those with
// status when it isn't "".
//
// Error prefixes: "auth:", "db:", "github:", "validation:".
func (a *App) ListProposals(pr *model.PRID, status string) ([]model.ReplyProposal, error) {
	s, err := a.accountProposals()
	if err != nil {
		return nil, err
	}
	return s.List(a.ctx, proposal.Filter{PR: pr, Status: status})
}

// DiscardProposal drops a proposed reply without posting it; its agent sees a discarded event.
//
// Error prefixes: "auth:", "db:", "github:", "notfound:", "conflict:" — it is being posted.
func (a *App) DiscardProposal(id string) error {
	s, err := a.accountProposals()
	if err != nil {
		return err
	}
	return s.Discard(a.ctx, id)
}

// PostProposal posts body, the reply as the user left it, to the thread proposal id is on, and resolves the thread
// when resolve is set. It first looks for the replies of earlier posts whose outcome is unknown, so a retry never
// posts twice. When only resolving failed, the proposal is posted and Warning says so.
//
// Error prefixes: "auth:", "db:", "notfound:", "validation:", "conflict:", "github:".
func (a *App) PostProposal(id, body string, resolve bool) (model.PostedProposal, error) {
	store, err := a.accountProposals()
	if err != nil {
		return model.PostedProposal{}, err
	}
	p, err := store.Get(a.ctx, id)
	if err != nil {
		return model.PostedProposal{}, err
	}
	var out model.PostedProposal
	err = a.Reviews().With(model.PRID{Owner: p.Owner, Repo: p.Repo, Number: p.Number}, func(s *review.Session) error {
		// Loading a big pull request takes a while, so it is done before the claim starts running.
		if err := s.HasThread(p.ThreadID); err != nil {
			return err
		}
		if err := a.postProposal(store, s, id, body, resolve); err != nil {
			return err
		}
		if resolve {
			if err := s.ResolveThread(p.ThreadID); err != nil {
				logger.L.Warn("proposals: reply posted but its thread not resolved", "proposal", id, "err", err)
				out.Warning = "The reply was posted, but the conversation couldn’t be resolved."
			}
		}
		return nil
	})
	if err != nil {
		return model.PostedProposal{}, err
	}
	out.Proposal, err = store.Get(a.ctx, id)
	return out, err
}

// postProposal posts body for proposal id under a claim, and records how it went.
func (a *App) postProposal(store *proposal.Store, s *review.Session, id, body string, resolve bool) error {
	claim, err := store.Begin(a.ctx, id, body, resolve)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(a.ctx, replyTimeout)
	defer cancel()
	reply, uncertain, err := sendReply(ctx, s, claim, body)
	if err != nil {
		if ferr := store.Fail(a.ctx, id, claim.Token, ghapi.Explain(err), uncertain); ferr != nil {
			logger.L.Warn("proposals: failed post not recorded", "proposal", id, "err", ferr)
		}
		return err
	}
	if err := store.Complete(a.ctx, id, claim.Token, reply.HTMLURL); err != nil {
		// Its claim runs out, and the next post finds the reply on GitHub rather than sending it again.
		logger.L.Warn("proposals: posted reply not recorded", "proposal", id, "url", reply.HTMLURL, "err", err)
		return fmt.Errorf("db: the reply was posted, but gitura couldn’t record it: %w", err)
	}
	return nil
}

// sendReply returns the reply one of claim's earlier posts left on GitHub, else posts body; uncertain reports whether
// a failed one may still have got there.
func sendReply(ctx context.Context, s *review.Session, claim proposal.Claim, body string) (reply model.ReviewCommentDTO, uncertain bool, err error) {
	thread := claim.Proposal.ThreadID
	for _, earlier := range claim.Earlier {
		own := earlier.ProposalID == claim.Proposal.ID
		if !own && !review.SameText(earlier.Body, body) {
			// What another proposal left is a reply of its own, not a draft of this one.
			continue
		}
		// A later attempt may have edited the reply the first one left, so each text is looked for since the first.
		reply, ok, err := s.FindReply(ctx, thread, earlier.Body, claim.Earlier[0].StartedAt)
		if err != nil {
			return model.ReviewCommentDTO{}, true, err
		}
		if !ok {
			continue
		}
		if review.SameText(reply.Body, body) {
			return reply, false, nil
		}
		// The user changed the text since that attempt.
		if err := s.EditReply(ctx, reply.ID, reply.Body, body); err != nil {
			return model.ReviewCommentDTO{}, true, err
		}
		return reply, false, nil
	}
	reply, err = s.Reply(ctx, thread, body)
	return reply, review.Uncertain(err), err
}
