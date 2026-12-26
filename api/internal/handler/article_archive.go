package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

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

// writeArchiveConflicts refuses a single article or count change that would
// archive an article a booking still needs.
func writeArchiveConflicts(w http.ResponseWriter, conflicts []archiveConflict) {
	WriteJSON(w, http.StatusConflict, map[string]any{
		"error":     "article_has_active_bookings",
		"conflicts": conflicts,
	})
}

// archiveArticles runs one archiving change under the assignment lock: it
// releases the articles from their bookings and then calls archive, which sets
// the status. When conflicts are returned, nothing at all is changed.
func (h *ArticleHandler) archiveArticles(ctx context.Context, claims auth.Claims, ids []pgtype.UUID, archive func(q *db.Queries) error) ([]archiveConflict, error) {
	tx, q, err := beginAssignment(ctx, h.Pool, h.Q, claims.GroupID)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	conflicts, err := releaseForArchive(ctx, q, claims, ids)
	if err != nil || len(conflicts) > 0 {
		return conflicts, err // rolled back
	}
	if err := archive(q); err != nil {
		return nil, err
	}
	return nil, tx.Commit(ctx)
}

// releaseForArchive deals with every reserving booking that holds one of the
// articles about to be archived: the booking gets an equivalent unit where one
// is free. Without one, a draft or rejected booking loses the item, while a
// submitted, confirmed, approved or picked up booking blocks the archive and is
// returned as a conflict, in which case the caller must roll back. q must be
// bound to a transaction holding the group's assignment lock.
func releaseForArchive(ctx context.Context, q *db.Queries, claims auth.Claims, ids []pgtype.UUID) ([]archiveConflict, error) {
	held, err := q.ListActiveBookingConflicts(ctx, db.ListActiveBookingConflictsParams{
		Ids: ids, GroupID: claims.GroupID,
	})
	if err != nil {
		return nil, err
	}

	var conflicts []archiveConflict
	for _, c := range held {
		article, err := q.GetArticle(ctx, db.GetArticleParams{ID: c.ArticleID, GroupID: claims.GroupID})
		if err != nil {
			return nil, err
		}
		replacementID, err := q.FindReplacementArticle(ctx, db.FindReplacementArticleParams{
			GroupID:    claims.GroupID,
			ScopeKey:   linkScopeKey(article.CommercialName, article.CommonName),
			LocationID: article.LocationID,
			Statuses:   []string{"ok", "reported_usable"},
			ExcludeIds: ids,
			StartDate:  c.BookingStartDate,
			EndDate:    c.BookingEndDate,
		})
		switch {
		case err == nil:
			err = swapForArchived(ctx, q, claims, c, replacementID)
		case !errors.Is(err, pgx.ErrNoRows):
		case c.BookingStatus == "draft" || c.BookingStatus == "rejected":
			err = removeArchived(ctx, q, claims, c)
		default:
			err = nil
			conflicts = append(conflicts, archiveConflict{
				ArticleID:    formatUUID(c.ArticleID),
				ArticleName:  c.ArticleName,
				BookingID:    formatUUID(c.BookingID),
				BookingDates: c.BookingStartDate.Time.Format("2006-01-02") + " — " + c.BookingEndDate.Time.Format("2006-01-02"),
				BookingTeam:  c.BookingTeam,
			})
		}
		if err != nil {
			return nil, err
		}
	}
	return conflicts, nil
}

// swapForArchived moves a booking from an article being archived to another
// unit and records it in the booking thread.
func swapForArchived(ctx context.Context, q *db.Queries, claims auth.Claims, c db.ListActiveBookingConflictsRow, replacementID pgtype.UUID) error {
	replacement, err := q.GetArticle(ctx, db.GetArticleParams{ID: replacementID, GroupID: claims.GroupID})
	if err != nil {
		return err
	}
	if _, err := q.SwapBookingItemArticleByArticle(ctx, db.SwapBookingItemArticleByArticleParams{
		NewArticleID: replacementID,
		OldArticleID: c.ArticleID,
		BookingID:    c.BookingID,
		GroupID:      claims.GroupID,
	}); err != nil {
		return err
	}
	_, err = q.CreateBookingEvent(ctx, db.CreateBookingEventParams{
		GroupID: claims.GroupID, BookingID: c.BookingID, ActorID: claims.MemberID,
		EventType: "swap",
		Message:   "Bytte automatiskt ut " + c.ArticleName + " mot " + replacement.CommonName + " eftersom " + c.ArticleName + " arkiverades.",
		Metadata:  []byte("{}"),
	})
	return err
}

// removeArchived drops an article being archived from a draft or rejected
// booking and says so in the booking thread.
func removeArchived(ctx context.Context, q *db.Queries, claims auth.Claims, c db.ListActiveBookingConflictsRow) error {
	if err := q.RemoveBookingItem(ctx, db.RemoveBookingItemParams{
		ID: c.BookingItemID, GroupID: claims.GroupID, BookingID: c.BookingID,
	}); err != nil {
		return err
	}
	metadata, err := json.Marshal(itemsChangedCounts{Removed: 1, Archived: true})
	if err != nil {
		return err
	}
	_, err = q.CreateBookingEvent(ctx, db.CreateBookingEventParams{
		GroupID: claims.GroupID, BookingID: c.BookingID, ActorID: claims.MemberID,
		EventType: "items_changed",
		Message:   "Tog bort " + c.ArticleName + " eftersom föremålet arkiverades och inget likvärdigt exemplar är ledigt.",
		Metadata:  metadata,
	})
	return err
}
