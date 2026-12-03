package handler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/malarscouterna/scoutrustning/api/internal/auth"
	"github.com/malarscouterna/scoutrustning/api/internal/crypto"
	"github.com/malarscouterna/scoutrustning/api/internal/db"
	"github.com/malarscouterna/scoutrustning/api/internal/domains"
	"github.com/malarscouterna/scoutrustning/api/internal/linkcheck"
	"github.com/malarscouterna/scoutrustning/api/internal/notifications"
)

type GroupSettingsHandler struct {
	Q        *db.Queries
	Pool     *pgxpool.Pool
	Perms    *PermissionCache
	DemoMode bool
	// PersonaIDs is the demo-mode allowlist of user IDs from dev-personas.json.
	// Contacts filters people to this set in demo mode so visitors never see a
	// real member's name or email. Teams are left as they are.
	PersonaIDs map[string]bool
	Links      *linkcheck.Checker
	// AdminTo is the deployment's ADMIN_EMAIL - the platform/system contact,
	// distinct from any group-level address. Exposed to managers in Get only.
	AdminTo string
	// ListSpacesFn is called to validate a service account key and list spaces.
	// Defaults to notifications.ListGChatSpaces when nil.
	ListSpacesFn func(ctx context.Context, saJSON []byte, adminEmail string) ([]notifications.GChatSpace, error)
}

func (h *GroupSettingsHandler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/gchat-spaces", h.ListGChatSpaces) // any authenticated group member
	r.Get("/contacts", h.Contacts)            // any authenticated group member
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireRole("equipment_manager"))
		r.Get("/", h.Get)
		r.Put("/", h.Update)
		r.Post("/gchat-key", h.UploadGChatKey)
		r.Delete("/gchat-key", h.DeleteGChatKey)
		r.Get("/broken-links", h.BrokenLinks)
		r.Post("/broken-links/{id}/ack", h.AcknowledgeBrokenLink)
		r.Delete("/broken-links/{id}/ack", h.UnacknowledgeBrokenLink)
		r.Post("/check-links", h.CheckLinks)
	})
	return r
}

type groupSettingsResponse struct {
	NotificationEmailFrom string   `json:"notification_email_from"`
	SmtpHost              string   `json:"smtp_host"`
	SmtpPort              int32    `json:"smtp_port"`
	SmtpTls               string   `json:"smtp_tls"`
	SmtpUser              string   `json:"smtp_user"`
	SmtpKeySet            bool     `json:"smtp_key_set"`
	SmtpKeyMasked         string   `json:"smtp_key_masked"`
	SystemSmtpConfigured  bool     `json:"system_smtp_configured"`
	SystemSmtpFrom        string   `json:"system_smtp_from"`
	GchatConfigured       bool     `json:"gchat_configured"`
	GchatAdminEmail       string   `json:"gchat_admin_email"`
	DefaultApprovalLevel  string   `json:"default_approval_level"`
	DefaultAccessUnknown  string   `json:"default_access_unknown"`
	DefaultAccessTroop    string   `json:"default_access_troop"`
	DefaultAccessRole     string   `json:"default_access_role"`
	ImageUploadRole       string   `json:"image_upload_role"`
	BookingRole           string   `json:"booking_role"`
	ArticleEditRole       string   `json:"article_edit_role"`
	IssueResolveRole      string   `json:"issue_resolve_role"`
	ManagerNotesRole      string   `json:"manager_notes_role"`
	PersonalBookingRole   string   `json:"personal_booking_role"`
	DefaultLanguage       string   `json:"default_language"`
	DraftArchiveDays      int32    `json:"draft_archive_days"`
	RejectedArchiveDays   int32    `json:"rejected_archive_days"`
	NotificationChannels  []string `json:"notification_channels"`
	LogoURL               string   `json:"logo_url"`        // empty string when no logo uploaded
	LogoSquareURL         string   `json:"logo_square_url"` // empty string when no square logo uploaded
	AdminEmail            string   `json:"admin_email"`     // platform/system contact, never group-level
	DemoMode              bool     `json:"demo_mode"`

	// Custom notification domain. Managed by platform admins via CLI/token API;
	// group managers only see the state. Empty base_url means "use APP_BASE_URL".
	BaseURL          string     `json:"base_url"`
	BaseURLStatus    string     `json:"base_url_status"` // unset | pending | active | failing
	BaseURLEffective string     `json:"base_url_effective"`
	BaseURLCheckedAt *time.Time `json:"base_url_checked_at"`
	BaseURLLastError string     `json:"base_url_last_error"`
}

func (h *GroupSettingsHandler) Get(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())

	settings, err := h.Q.GetGroupSettings(r.Context(), claims.GroupID)
	if err != nil {
		// No settings yet — return defaults
		WriteJSON(w, http.StatusOK, groupSettingsResponse{
			DefaultApprovalLevel: "none",
			DefaultAccessUnknown: "view",
			DefaultAccessTroop:   "book",
			DefaultAccessRole:    "book",
			ImageUploadRole:      "book",
			BookingRole:          "book",
			ArticleEditRole:      "manager",
			IssueResolveRole:     "manager",
			ManagerNotesRole:     "manager",
			PersonalBookingRole:  "book",
			DefaultLanguage:      "sv",
			DraftArchiveDays:     3,
			RejectedArchiveDays:  7,
			NotificationChannels: []string{"email"},
			SystemSmtpConfigured: os.Getenv("SMTP_DEFAULT_HOST") != "",
			SystemSmtpFrom:       os.Getenv("SMTP_DEFAULT_FROM"),
			AdminEmail:           h.AdminTo,
			DemoMode:             h.DemoMode,
			BaseURLStatus:        "unset",
			BaseURLEffective:     canonicalBaseURL(),
		})
		return
	}

	resp := settingsToResponse(settings)
	resp.AdminEmail = h.AdminTo
	resp.DemoMode = h.DemoMode
	WriteJSON(w, http.StatusOK, resp)
}

type managerContactMember struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Picture *string `json:"picture"`
	Email   string  `json:"email"`
}

type managerContactTeam struct {
	ID                string                 `json:"id"`
	Name              string                 `json:"name"`
	Type              string                 `json:"type"`
	NotificationEmail string                 `json:"notification_email"`
	Members           []managerContactMember `json:"members"`
}

type managerContactsResponse struct {
	Teams []managerContactTeam `json:"teams"`
}

// Contacts lists the group's equipment managers grouped per manager team so any
// member can reach a specific person directly. Every manager-level team is
// included, even without a shared address or members. Deliberately excludes the
// platform contact (ADMIN_EMAIL) - that only appears in manager settings and on
// the public /join page.
func (h *GroupSettingsHandler) Contacts(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())

	rows, err := h.Q.ListManagerTeamsWithMembers(r.Context(), claims.GroupID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list manager contacts")
		return
	}

	resp := managerContactsResponse{Teams: []managerContactTeam{}}
	teamIndex := make(map[string]int)
	for _, row := range rows {
		teamID := formatUUID(row.TeamID)
		idx, ok := teamIndex[teamID]
		if !ok {
			idx = len(resp.Teams)
			teamIndex[teamID] = idx
			resp.Teams = append(resp.Teams, managerContactTeam{
				ID:                teamID,
				Name:              row.TeamName,
				Type:              row.TeamType,
				NotificationEmail: row.TeamNotificationEmail.String,
				Members:           []managerContactMember{},
			})
		}
		if !row.UserID.Valid {
			continue
		}
		// Demo mode: only expose seeded personas, never a real member's
		// name/email. Mirrors UserHandler's allowlist filtering and fails
		// closed - an unreadable persona file leaves PersonaIDs empty, which
		// must hide everyone rather than expose the whole group. Teams stay
		// unfiltered.
		if h.DemoMode && !h.PersonaIDs[row.UserID.String] {
			continue
		}
		member := managerContactMember{
			ID:    row.UserID.String,
			Name:  row.UserName.String,
			Email: row.UserEmail,
		}
		if row.UserPicture.Valid && row.UserPicture.String != "" {
			picture := row.UserPicture.String
			member.Picture = &picture
		}
		resp.Teams[idx].Members = append(resp.Teams[idx].Members, member)
	}
	WriteJSON(w, http.StatusOK, resp)
}

type groupSettingsRequest struct {
	NotificationEmailFrom string  `json:"notification_email_from"`
	SmtpHost              string  `json:"smtp_host"`
	SmtpPort              int32   `json:"smtp_port"`
	SmtpTls               string  `json:"smtp_tls"`
	SmtpUser              string  `json:"smtp_user"`
	SmtpKey               *string `json:"smtp_key"`
	DefaultApprovalLevel  string  `json:"default_approval_level"`
	DefaultAccessUnknown  string  `json:"default_access_unknown"`
	DefaultAccessTroop    string  `json:"default_access_troop"`
	DefaultAccessRole     string  `json:"default_access_role"`
	ImageUploadRole       string  `json:"image_upload_role"`
	BookingRole           string  `json:"booking_role"`
	ArticleEditRole       string  `json:"article_edit_role"`
	IssueResolveRole      string  `json:"issue_resolve_role"`
	ManagerNotesRole      string  `json:"manager_notes_role"`
	PersonalBookingRole   string  `json:"personal_booking_role"`
	DefaultLanguage       string  `json:"default_language"`
	// Pointers, unlike the other fields here: each save on the settings page only sends its
	// own section, and 0 is a meaningful value (disables auto-archiving for that stage) rather
	// than "unset" - so a section that doesn't mention these must leave them untouched, not
	// silently reset them to 0. Same nil-means-"don't change" pattern as SmtpKey above.
	DraftArchiveDays    *int32 `json:"draft_archive_days"`
	RejectedArchiveDays *int32 `json:"rejected_archive_days"`
}

func (h *GroupSettingsHandler) Update(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())

	var req groupSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if h.DemoMode && (req.SmtpHost != "" || req.SmtpUser != "" || req.SmtpKey != nil || req.NotificationEmailFrom != "") {
		WriteError(w, http.StatusForbidden, "smtp_not_allowed_in_demo")
		return
	}

	approvalLevel := req.DefaultApprovalLevel
	if approvalLevel == "" {
		approvalLevel = "none"
	}
	validLevels := map[string]bool{"none": true, "low": true, "high": true}
	if !validLevels[approvalLevel] {
		WriteError(w, http.StatusBadRequest, "invalid default_approval_level")
		return
	}

	imageUploadRole := req.ImageUploadRole
	if imageUploadRole == "" {
		imageUploadRole = "book"
	}
	if !validAccessLevel(imageUploadRole) {
		WriteError(w, http.StatusBadRequest, "invalid image_upload_role")
		return
	}

	// Validate access defaults
	defaultAccessUnknown := req.DefaultAccessUnknown
	if defaultAccessUnknown == "" {
		defaultAccessUnknown = "view"
	}
	defaultAccessTroop := req.DefaultAccessTroop
	if defaultAccessTroop == "" {
		defaultAccessTroop = "book"
	}
	defaultAccessRole := req.DefaultAccessRole
	if defaultAccessRole == "" {
		defaultAccessRole = "book"
	}
	if !validAccessLevel(defaultAccessUnknown) || !validAccessLevel(defaultAccessTroop) || !validAccessLevel(defaultAccessRole) {
		WriteError(w, http.StatusBadRequest, "invalid default_access level")
		return
	}

	// Validate configurable permission levels with minimum bounds
	permFields := map[string]*string{
		"booking_role":          &req.BookingRole,
		"article_edit_role":     &req.ArticleEditRole,
		"issue_resolve_role":    &req.IssueResolveRole,
		"manager_notes_role":    &req.ManagerNotesRole,
		"personal_booking_role": &req.PersonalBookingRole,
	}
	permDefaults := map[string]string{
		"booking_role": "book", "article_edit_role": "manager",
		"issue_resolve_role": "manager", "manager_notes_role": "manager",
		"personal_booking_role": "book",
	}
	for key, val := range permFields {
		if *val == "" {
			*val = permDefaults[key]
		}
		if !ValidatePermissionLevel(key, *val) {
			WriteErrorWithParams(w, http.StatusBadRequest, "invalid_setting", map[string]string{"field": key})
			return
		}
	}

	defaultLanguage := req.DefaultLanguage
	if defaultLanguage == "" {
		defaultLanguage = "sv"
	}
	validLanguages := map[string]bool{"sv": true, "en": true}
	if !validLanguages[defaultLanguage] {
		WriteError(w, http.StatusBadRequest, "invalid default_language")
		return
	}

	existing, existingErr := h.Q.GetGroupSettings(r.Context(), claims.GroupID)

	draftArchiveDays := int32(3)
	if existingErr == nil {
		draftArchiveDays = existing.DraftArchiveDays
	}
	if req.DraftArchiveDays != nil {
		if *req.DraftArchiveDays < 0 {
			WriteError(w, http.StatusBadRequest, "invalid draft_archive_days")
			return
		}
		draftArchiveDays = *req.DraftArchiveDays
	}
	rejectedArchiveDays := int32(7)
	if existingErr == nil {
		rejectedArchiveDays = existing.RejectedArchiveDays
	}
	if req.RejectedArchiveDays != nil {
		if *req.RejectedArchiveDays < 0 {
			WriteError(w, http.StatusBadRequest, "invalid rejected_archive_days")
			return
		}
		rejectedArchiveDays = *req.RejectedArchiveDays
	}

	// Handle SMTP key: nil = don't change, empty string = clear, non-empty = encrypt and store
	var smtpKeyEncrypted []byte
	var smtpKeyMasked string
	if req.SmtpKey != nil {
		if *req.SmtpKey != "" {
			encrypted, err := crypto.Encrypt([]byte(*req.SmtpKey))
			if err != nil {
				WriteError(w, http.StatusInternalServerError, "failed to encrypt smtp key")
				return
			}
			smtpKeyEncrypted = encrypted
			smtpKeyMasked = crypto.MaskKey(*req.SmtpKey)
		}
		// empty string = clear (smtpKeyEncrypted and smtpKeyMasked stay zero values)
	} else if existingErr == nil {
		// nil = preserve existing
		smtpKeyEncrypted = existing.SmtpKeyEncrypted
		smtpKeyMasked = existing.SmtpKeyMasked
	}

	smtpPort := req.SmtpPort
	if smtpPort == 0 {
		smtpPort = 587
	}
	smtpTls := req.SmtpTls
	if smtpTls == "" {
		smtpTls = "starttls"
	}

	tx, err := h.Pool.Begin(r.Context())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to start transaction")
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	txQ := db.New(tx)

	if _, err := txQ.UpsertGroupSettings(r.Context(), db.UpsertGroupSettingsParams{
		GroupID:               claims.GroupID,
		NotificationEmailFrom: req.NotificationEmailFrom,
		SmtpKeyEncrypted:      smtpKeyEncrypted,
		SmtpKeyMasked:         smtpKeyMasked,
		DefaultApprovalLevel:  approvalLevel,
		DefaultAccessUnknown:  defaultAccessUnknown,
		DefaultAccessTroop:    defaultAccessTroop,
		DefaultAccessRole:     defaultAccessRole,
		ImageUploadRole:       imageUploadRole,
		BookingRole:           req.BookingRole,
		ArticleEditRole:       req.ArticleEditRole,
		IssueResolveRole:      req.IssueResolveRole,
		ManagerNotesRole:      req.ManagerNotesRole,
		PersonalBookingRole:   req.PersonalBookingRole,
		DefaultLanguage:       defaultLanguage,
		DraftArchiveDays:      draftArchiveDays,
		RejectedArchiveDays:   rejectedArchiveDays,
	}); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to save settings")
		return
	}

	settings, err := txQ.UpdateSmtpSettings(r.Context(), db.UpdateSmtpSettingsParams{
		GroupID:               claims.GroupID,
		NotificationEmailFrom: req.NotificationEmailFrom,
		SmtpHost:              req.SmtpHost,
		SmtpPort:              smtpPort,
		SmtpTls:               smtpTls,
		SmtpUser:              req.SmtpUser,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to save smtp settings")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to commit settings")
		return
	}

	h.Perms.Invalidate(claims.GroupID)

	resp := settingsToResponse(settings)
	resp.AdminEmail = h.AdminTo
	WriteJSON(w, http.StatusOK, resp)
}

// UploadGChatKey accepts the service account JSON as the request body, validates it by
// listing spaces, stores it encrypted, and appends "gchat" to enabled_channels.
func (h *GroupSettingsHandler) UploadGChatKey(w http.ResponseWriter, r *http.Request) {
	if h.DemoMode {
		WriteError(w, http.StatusForbidden, "gchat_not_allowed_in_demo")
		return
	}
	claims, _ := auth.ClaimsFromContext(r.Context())

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "failed to read body")
		return
	}

	// The body must be a JSON object with two fields: key_json and admin_email.
	var payload struct {
		KeyJSON    json.RawMessage `json:"key_json"`
		AdminEmail string          `json:"admin_email"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || len(payload.KeyJSON) == 0 {
		WriteError(w, http.StatusBadRequest, "invalid JSON key file")
		return
	}
	keyBytes, err := payload.KeyJSON.MarshalJSON()
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid JSON key file")
		return
	}
	adminEmail := payload.AdminEmail

	// Validate by listing spaces.
	listSpaces := h.ListSpacesFn
	if listSpaces == nil {
		listSpaces = notifications.ListGChatSpaces
	}
	slog.Info("gchat: attempting connection", "admin_email", adminEmail, "key_bytes_len", len(keyBytes))
	spaces, err := listSpaces(r.Context(), keyBytes, adminEmail)
	if err != nil {
		slog.Error("gchat: connection failed", "err", err, "admin_email", adminEmail)
		WriteError(w, http.StatusBadRequest, "gchat_key_invalid: "+err.Error())
		return
	}

	encrypted, err := crypto.Encrypt(keyBytes)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to encrypt key")
		return
	}

	if err := h.Q.SetGchatCredentials(r.Context(), db.SetGchatCredentialsParams{
		GchatServiceAccountJsonEncrypted: encrypted,
		GchatAdminEmail:                  adminEmail,
		GroupID:                          claims.GroupID,
	}); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to save credentials")
		return
	}

	// Append "gchat" to enabled_channels if not already present.
	gs, _ := h.Q.GetGroupSettings(r.Context(), claims.GroupID)
	channels := gs.EnabledChannels
	if !slices.Contains(channels, "gchat") {
		channels = append(channels, "gchat")
		_ = h.Q.UpdateEnabledChannels(r.Context(), db.UpdateEnabledChannelsParams{
			EnabledChannels: channels,
			GroupID:         claims.GroupID,
		})
	}

	WriteJSON(w, http.StatusOK, map[string]interface{}{
		"gchat_configured":  true,
		"gchat_admin_email": adminEmail,
		"spaces":            spaces,
	})
}

// DeleteGChatKey removes GChat credentials, removes "gchat" from enabled_channels,
// and clears all team space mappings for the group.
func (h *GroupSettingsHandler) DeleteGChatKey(w http.ResponseWriter, r *http.Request) {
	if h.DemoMode {
		WriteError(w, http.StatusForbidden, "gchat_not_allowed_in_demo")
		return
	}
	claims, _ := auth.ClaimsFromContext(r.Context())

	_ = h.Q.ClearAllGchatSpacesForGroup(r.Context(), claims.GroupID)
	_ = h.Q.ClearGchatCredentials(r.Context(), claims.GroupID)

	gs, _ := h.Q.GetGroupSettings(r.Context(), claims.GroupID)
	channels := make([]string, 0, len(gs.EnabledChannels))
	for _, ch := range gs.EnabledChannels {
		if ch != "gchat" {
			channels = append(channels, ch)
		}
	}
	_ = h.Q.UpdateEnabledChannels(r.Context(), db.UpdateEnabledChannelsParams{
		EnabledChannels: channels,
		GroupID:         claims.GroupID,
	})

	w.WriteHeader(http.StatusNoContent)
}

// ListGChatSpaces returns spaces accessible to the stored service account.
func (h *GroupSettingsHandler) ListGChatSpaces(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())

	creds, err := h.Q.GetGchatCredentials(r.Context(), claims.GroupID)
	if err != nil || len(creds.GchatServiceAccountJsonEncrypted) == 0 {
		WriteError(w, http.StatusBadRequest, "gchat not configured")
		return
	}
	saJSON, err := crypto.Decrypt(creds.GchatServiceAccountJsonEncrypted)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to decrypt credentials")
		return
	}

	listSpaces := h.ListSpacesFn
	if listSpaces == nil {
		listSpaces = notifications.ListGChatSpaces
	}
	spaces, err := listSpaces(r.Context(), saJSON, creds.GchatAdminEmail)
	if err != nil {
		WriteError(w, http.StatusBadGateway, "failed to list spaces: "+err.Error())
		return
	}

	// Mark spaces already linked to a team as bot_is_member — the bot was added when the link
	// was created, so the DB is the authoritative source even if the bot token listing fails.
	if teams, dbErr := h.Q.ListTeamsWithGchatInfo(r.Context(), claims.GroupID); dbErr == nil {
		linked := make(map[string]bool, len(teams))
		for _, t := range teams {
			if t.GchatSpaceID.Valid && t.GchatSpaceID.String != "" {
				linked[t.GchatSpaceID.String] = true
			}
		}
		for i := range spaces {
			if linked[spaces[i].Name] {
				spaces[i].BotIsMember = true
			}
		}
	}

	WriteJSON(w, http.StatusOK, spaces)
}

func canonicalBaseURL() string {
	if v := os.Getenv("APP_BASE_URL"); v != "" {
		return v
	}
	return "http://localhost:5173"
}

func settingsToResponse(s db.GroupSetting) groupSettingsResponse {
	cfg := domains.FromGroupSetting(s)
	resp := groupSettingsResponse{
		NotificationEmailFrom: s.NotificationEmailFrom,
		SmtpHost:              s.SmtpHost,
		SmtpPort:              s.SmtpPort,
		SmtpTls:               s.SmtpTls,
		SmtpUser:              s.SmtpUser,
		SmtpKeySet:            len(s.SmtpKeyEncrypted) > 0,
		SystemSmtpConfigured:  os.Getenv("SMTP_DEFAULT_HOST") != "",
		SystemSmtpFrom:        os.Getenv("SMTP_DEFAULT_FROM"),
		GchatConfigured:       len(s.GchatServiceAccountJsonEncrypted) > 0,
		GchatAdminEmail:       s.GchatAdminEmail,
		DefaultApprovalLevel:  s.DefaultApprovalLevel,
		DefaultAccessUnknown:  s.DefaultAccessUnknown,
		DefaultAccessTroop:    s.DefaultAccessTroop,
		DefaultAccessRole:     s.DefaultAccessRole,
		ImageUploadRole:       s.ImageUploadRole,
		BookingRole:           s.BookingRole,
		ArticleEditRole:       s.ArticleEditRole,
		IssueResolveRole:      s.IssueResolveRole,
		ManagerNotesRole:      s.ManagerNotesRole,
		PersonalBookingRole:   s.PersonalBookingRole,
		DefaultLanguage:       s.DefaultLanguage,
		DraftArchiveDays:      s.DraftArchiveDays,
		RejectedArchiveDays:   s.RejectedArchiveDays,
		NotificationChannels:  s.EnabledChannels,
		BaseURL:               cfg.BaseURL,
		BaseURLStatus:         cfg.Status(),
		BaseURLEffective:      cfg.Effective(canonicalBaseURL()),
		BaseURLLastError:      cfg.LastError,
	}
	if cfg.CheckedAt.Valid {
		checkedAt := cfg.CheckedAt.Time
		resp.BaseURLCheckedAt = &checkedAt
	}
	if s.LogoFileID.Valid {
		resp.LogoURL = "/api/v1/public/groups/" + s.GroupID + "/logo?v=" + formatUUID(s.LogoFileID)
	}
	if s.LogoSquareFileID.Valid {
		resp.LogoSquareURL = "/api/v1/public/groups/" + s.GroupID + "/logo-square?v=" + formatUUID(s.LogoSquareFileID)
	}
	resp.SmtpKeyMasked = s.SmtpKeyMasked
	return resp
}

// BrokenLinks lists links that currently fail, excluding links a manager has
// approved for their current failure kind.
func (h *GroupSettingsHandler) BrokenLinks(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	rows, err := h.Q.ListBrokenArticleLinks(r.Context(), claims.GroupID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list broken links")
		return
	}
	views := make([]brokenArticleLinkView, 0, len(rows))
	for _, row := range rows {
		view := brokenArticleLinkView{
			ID:           formatUUID(row.ID),
			Label:        row.Label,
			URL:          row.Url,
			Visibility:   row.Visibility,
			ArticleName:  row.ArticleName,
			LastError:    row.LastError,
			FailureKind:  row.FailureKind,
			Acknowledged: row.Acknowledged.Valid && row.Acknowledged.Bool,
		}
		if row.LastHttpStatus.Valid {
			code := row.LastHttpStatus.Int32
			view.LastHTTPStatus = &code
		}
		if row.ArticleID.Valid {
			articleID := formatUUID(row.ArticleID)
			view.ArticleID = &articleID
		}
		if row.LastCheckedAt.Valid {
			view.LastCheckedAt = row.LastCheckedAt.Time
		}
		views = append(views, view)
	}
	WriteJSON(w, http.StatusOK, views)
}

// AcknowledgeBrokenLink marks the current failure as expected ("working for
// members"). It re-appears automatically if the link later fails differently.
func (h *GroupSettingsHandler) AcknowledgeBrokenLink(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	affected, err := h.Q.AcknowledgeArticleLink(r.Context(), db.AcknowledgeArticleLinkParams{
		UserID: claims.MemberID, ID: id, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to update link")
		return
	}
	if affected == 0 {
		WriteError(w, http.StatusNotFound, "link not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// CheckLinks runs the checker now for every link in the group.
func (h *GroupSettingsHandler) CheckLinks(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	if h.Links == nil {
		WriteError(w, http.StatusServiceUnavailable, "link checking not configured")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	stats, err := linkcheck.RunGroup(ctx, h.Q, h.Links, claims.GroupID, 200)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to check links")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"checked":   stats.Checked,
		"broken":    stats.Broken,
		"total":     stats.Total,
		"truncated": stats.Truncated,
	})
}

// UnacknowledgeBrokenLink undoes "mark as working" so the failure is shown as
// active again.
func (h *GroupSettingsHandler) UnacknowledgeBrokenLink(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFromContext(r.Context())
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	affected, err := h.Q.UnacknowledgeArticleLink(r.Context(), db.UnacknowledgeArticleLinkParams{
		ID: id, GroupID: claims.GroupID,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to update link")
		return
	}
	if affected == 0 {
		WriteError(w, http.StatusNotFound, "link not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
