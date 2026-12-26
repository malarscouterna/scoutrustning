package handler

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
)

// archiveConflict is a booking that stops an article from being archived.
type archiveConflict struct {
	ArticleID    string `json:"article_id"`
	ArticleName  string `json:"article_name"`
	BookingID    string `json:"booking_id"`
	BookingDates string `json:"booking_dates"`
	BookingTeam  string `json:"booking_team"`
}

// archiveArticles archives the articles after moving the bookings that hold them
// onto equivalent units. Bookings without a replacement are returned as
// conflicts, and then nothing is archived.
func (h *ArticleHandler) archiveArticles(ctx context.Context, claims auth.Claims, ids []pgtype.UUID) (int64, []archiveConflict, error) {
	tx, q, err := beginAssignment(ctx, h.Pool, h.Q, claims.GroupID)
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	held, err := q.ListActiveBookingConflicts(ctx, db.ListActiveBookingConflictsParams{
		Ids: ids, GroupID: claims.GroupID,
	})
	if err != nil {
		return 0, nil, err
	}

	var conflicts []archiveConflict
	replaced := map[pgtype.UUID]bool{}
	for _, c := range held {
		if replaced[c.ArticleID] {
			continue
		}
		article, err := q.GetArticle(ctx, db.GetArticleParams{ID: c.ArticleID, GroupID: claims.GroupID})
		if err != nil {
			return 0, nil, err
		}
		replacement, err := q.FindReplacementArticle(ctx, db.FindReplacementArticleParams{
			GroupID:        claims.GroupID,
			CommercialName: article.CommercialName,
			LocationID:     article.LocationID,
			Statuses:       []string{"ok", "reported_usable"},
			ExcludeIds:     ids,
			StartDate:      c.BookingStartDate,
			EndDate:        c.BookingEndDate,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			conflicts = append(conflicts, archiveConflict{
				ArticleID:    formatUUID(c.ArticleID),
				ArticleName:  c.ArticleName,
				BookingID:    formatUUID(c.BookingID),
				BookingDates: c.BookingStartDate.Time.Format("2006-01-02") + " — " + c.BookingEndDate.Time.Format("2006-01-02"),
				BookingTeam:  c.BookingTeam,
			})
			continue
		}
		if err != nil {
			return 0, nil, err
		}
		if _, err := q.SwapBookingItemArticleByArticle(ctx, db.SwapBookingItemArticleByArticleParams{
			NewArticleID: replacement,
			OldArticleID: c.ArticleID,
			BookingID:    c.BookingID,
			GroupID:      claims.GroupID,
		}); err != nil {
			slog.Error("failed to swap article in booking", "error", err)
			return 0, nil, err
		}
		replaced[c.ArticleID] = true
	}

	if len(conflicts) > 0 {
		return 0, conflicts, tx.Commit(ctx)
	}
	n, err := q.BulkUpdateArticleStatus(ctx, db.BulkUpdateArticleStatusParams{
		Status: "archived", Ids: ids, GroupID: claims.GroupID,
	})
	if err != nil {
		return 0, nil, err
	}
	return n, nil, tx.Commit(ctx)
}
