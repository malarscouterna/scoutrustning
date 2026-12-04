package handler

import (
	"context"
	"errors"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/domains"
	"github.com/malarscouterna/scoutrustning/api/internal/i18n"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
)

// buildTestEmailMessage renders the standard test notification for a user.
// Shared by POST /me/test-email and the group-settings SMTP test endpoint so
// both show the same branding and links.
func buildTestEmailMessage(
	ctx context.Context,
	q *db.Queries,
	claims auth.Claims,
	baseURL string,
) (notifications.Message, error) {
	lang := "sv"
	to := claims.Email
	if user, err := q.GetUser(ctx, db.GetUserParams{ID: claims.MemberID, GroupID: claims.GroupID}); err == nil {
		if user.Language.Valid && i18n.Supported(user.Language.String) {
			lang = user.Language.String
		}
		if user.NotificationEmail.Valid {
			to = user.NotificationEmail.String
		}
	}
	if to == "" {
		return notifications.Message{}, errors.New("no recipient email")
	}

	if baseURL == "" {
		baseURL = "http://localhost:5173"
	}
	baseURL = domains.Effective(ctx, q, claims.GroupID, baseURL)
	group, _ := q.GetGroup(ctx, claims.GroupID)
	logoURL := notifications.GroupLogoURL(ctx, q, claims.GroupID, baseURL)
	htmlBody, textBody := notifications.RenderTestEmail(lang, claims.Name, group.Name, logoURL, baseURL)
	return notifications.Message{
		GroupID:  claims.GroupID,
		To:       to,
		Subject:  i18n.T(lang, "email_subject_test_email"),
		Body:     htmlBody,
		TextBody: textBody,
	}, nil
}
