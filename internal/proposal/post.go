package proposal

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/agentstore"
	imodel "app/internal/model"
	"app/models"
)

// ClaimTTL is how long a post holds its claim; an older one belongs to a program that quit or crashed while
// posting, so another may take it over. A post must finish well within it.
const ClaimTTL = 3 * time.Minute

// maxErrorBytes caps the reason kept for a failed post.
const maxErrorBytes = 2000

var errStaleClaim = errors.New("conflict: this post no longer holds the reply; it was taken over or finished meanwhile")

// Claim is the right to post a proposal, which Complete or Fail ends.
type Claim struct {
	Proposal imodel.ReplyProposal
	Token    string
	// Earlier are earlier posts to this thread, for this proposal or one before it, that may have reached GitHub,
	// oldest first; a proposal's posts of the same text are one, with the first one's start. Look on the thread for a
	// reply with any of their texts since the first one's start before sending again: a later post may have edited the
	// reply an earlier one left, whose creation then predates the text it has. Only a reply left by this proposal may be
	// edited into the new text.
	Earlier []models.ReplyAttempt
}

// Begin claims proposal id for posting body, the text the user pressed Post on, resolving the thread too when
// resolve is set. It logs nothing: Complete and Fail do. It refuses a proposal that isn't open, except one whose
// claim outlived ClaimTTL, which it takes over.
func (s *Store) Begin(ctx context.Context, id, body string, resolve bool) (Claim, error) {
	if err := s.checkBody("body", body); err != nil {
		return Claim{}, err
	}
	ctx, err := s.pin(ctx)
	if err != nil {
		return Claim{}, err
	}
	var c Claim
	var row models.ReplyProposal
	err = db.TransactionWithAttempts(ctx, txAttempts, func(ctx context.Context) error {
		var err error
		if row, err = s.lockedRow(ctx, id); err != nil {
			return err
		}
		if s.claimed(row) || !slices.Contains(liveStatuses, row.Status) {
			return fmt.Errorf("conflict: this reply is already %s", row.Status)
		}
		now := agentstore.Stamp(s.now())
		c = Claim{Token: rand.Text()}
		if c.Earlier, err = s.startAttempt(ctx, row, body, now); err != nil {
			return err
		}
		row.Body, row.Resolve, row.Status, row.Error, row.UpdatedAt = body, resolve, StatusPosting, "", now
		return s.update(ctx, id, db.Values{
			"body": body, "resolve": resolve, "status": StatusPosting, "error": "", "claim_token": c.Token, "claimed_at": now, "updated_at": now,
		})
	})
	if err != nil {
		return Claim{}, err
	}
	s.changed(prOf(row))
	c.Proposal = toProposal(row)
	return c, nil
}

// startAttempt records that body is about to be sent for proposal r, and returns the earlier attempts on its thread.
func (s *Store) startAttempt(ctx context.Context, r models.ReplyProposal, body string, now time.Time) ([]models.ReplyAttempt, error) {
	earlier, err := s.attempts(ctx, r.PR, r.ThreadID).OrderBy("id").Get(ctx)
	if err != nil || slices.ContainsFunc(earlier, func(a models.ReplyAttempt) bool { return a.ProposalID == r.ID && a.Body == body }) {
		return earlier, err
	}
	a := models.ReplyAttempt{UserID: s.user, Account: s.account(ctx), PR: r.PR, ThreadID: r.ThreadID, ProposalID: r.ID, Body: body, StartedAt: now}
	if err := model.Create(ctx, &a); err != nil {
		return nil, err
	}
	return earlier, s.pruneAttempts(ctx)
}

// Complete ends the claim token holds on proposal id with the reply posted at url. It refuses a token that no
// longer holds the claim.
func (s *Store) Complete(ctx context.Context, id, token, url string) error {
	return s.endClaim(ctx, id, token, true, db.Values{"status": StatusPosted, "url": url},
		models.ReplyProposalEvent{Kind: KindPosted, URL: url})
}

// Fail ends the claim token holds on proposal id without a post, opening the proposal again with message as its
// error. uncertain says this post, or an earlier one Begin reported, may still have reached GitHub: the next
// Begin on the thread, for this proposal or another, then reports them. It refuses a token that no longer holds the claim.
func (s *Store) Fail(ctx context.Context, id, token, message string, uncertain bool) error {
	message = cmp.Or(clip(message), "The reply couldn’t be posted.")
	return s.endClaim(ctx, id, token, !uncertain, db.Values{"status": StatusOpen, "error": message},
		models.ReplyProposalEvent{Kind: KindFailed, Error: message})
}

// clip trims message to maxErrorBytes of valid UTF-8.
func clip(message string) string {
	message = strings.TrimSpace(strings.ToValidUTF8(message, ""))
	if len(message) <= maxErrorBytes {
		return message
	}
	return strings.ToValidUTF8(message[:maxErrorBytes], "") + "…"
}

// endClaim applies v to proposal id and logs e, when token holds its claim. known says what became of every attempt
// on its thread is known, so none is worth looking for again.
func (s *Store) endClaim(ctx context.Context, id, token string, known bool, v db.Values, e models.ReplyProposalEvent) error {
	// The post belongs to the account that began it, whoever is signed in by the time it ends.
	claimed, err := model.Query[models.ReplyProposal]().WhereEq("user_id", s.user).WhereEq("id", id).First(ctx)
	if db.IsNotFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return s.settle(pinned(ctx, claimed.Account), id, v, func(ctx context.Context, r models.ReplyProposal) (models.ReplyProposalEvent, error) {
		if r.Status != StatusPosting || r.ClaimToken != token {
			return e, errStaleClaim
		}
		if e.Kind == KindPosted {
			e.Body = r.Body
		}
		if !known {
			return e, nil
		}
		_, err := s.attempts(ctx, r.PR, r.ThreadID).Delete(ctx)
		return e, err
	})
}

// Discard finishes proposal id without posting it, for the user. A finished one is left alone, and one being
// posted is refused.
func (s *Store) Discard(ctx context.Context, id string) error {
	return s.drop(ctx, id, StatusDiscarded, KindDiscarded)
}

// Withdraw is Discard for the agent that no longer wants its reply posted.
func (s *Store) Withdraw(ctx context.Context, id string) error {
	return s.drop(ctx, id, StatusWithdrawn, KindWithdrawn)
}

func (s *Store) drop(ctx context.Context, id, status, kind string) error {
	err := s.settle(ctx, id, db.Values{"status": status}, func(_ context.Context, r models.ReplyProposal) (models.ReplyProposalEvent, error) {
		if s.claimed(r) {
			return models.ReplyProposalEvent{}, errors.New("conflict: this reply is being posted")
		}
		if !slices.Contains(liveStatuses, r.Status) {
			return models.ReplyProposalEvent{}, errFinished
		}
		return models.ReplyProposalEvent{Kind: kind}, nil
	})
	if errors.Is(err, errFinished) {
		return nil
	}
	return err
}

// errFinished stops drop from changing a finished proposal.
var errFinished = errors.New("this reply proposal is finished")

// settle applies v to proposal id, ending any claim, and logs the event check returns for it, unless check refuses.
func (s *Store) settle(ctx context.Context, id string, v db.Values, check func(context.Context, models.ReplyProposal) (models.ReplyProposalEvent, error)) error {
	ctx, err := s.pin(ctx)
	if err != nil {
		return err
	}
	var row models.ReplyProposal
	err = db.TransactionWithAttempts(ctx, txAttempts, func(ctx context.Context) error {
		var err error
		if row, err = s.lockedRow(ctx, id); err != nil {
			return err
		}
		e, err := check(ctx, row)
		if err != nil {
			return err
		}
		now := agentstore.Stamp(s.now())
		if _, err := s.appendEvent(ctx, row, e, now); err != nil {
			return err
		}
		v["claim_token"], v["claimed_at"], v["updated_at"] = "", nil, now
		if err := s.update(ctx, id, v); err != nil {
			return err
		}
		return s.pruneFinished(ctx)
	})
	if err == nil {
		s.changed(prOf(row))
	}
	return err
}

func (s *Store) update(ctx context.Context, id string, v db.Values) error {
	_, err := s.proposals(ctx).WhereEq("id", id).Update(ctx, v)
	return err
}

// claimed reports whether r is being posted, by a program that has not outlived ClaimTTL.
func (s *Store) claimed(r models.ReplyProposal) bool {
	return r.Status == StatusPosting && r.ClaimedAt != nil && s.now().Sub(*r.ClaimedAt) <= ClaimTTL
}
