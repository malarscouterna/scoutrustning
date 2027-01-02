-- name: GetGroupSettings :one
SELECT * FROM group_settings
WHERE group_id = @group_id;

-- name: GetGroupSettingsForUpdate :one
SELECT * FROM group_settings
WHERE group_id = @group_id
FOR UPDATE;

-- name: UpsertGroupSettings :one
INSERT INTO group_settings (
    group_id,
    default_approval_level, default_access_unknown, default_access_troop,
    default_access_role, image_upload_role, booking_role, article_edit_role,
    issue_resolve_role, manager_notes_role, personal_booking_role, default_language,
    draft_archive_days, rejected_archive_days, package_manage_role
)
VALUES (
    @group_id,
    @default_approval_level, @default_access_unknown, @default_access_troop,
    @default_access_role, @image_upload_role, @booking_role, @article_edit_role,
    @issue_resolve_role, @manager_notes_role, @personal_booking_role, @default_language,
    @draft_archive_days, @rejected_archive_days, @package_manage_role
)
ON CONFLICT (group_id) DO UPDATE SET
    default_approval_level = @default_approval_level,
    default_access_unknown = @default_access_unknown,
    default_access_troop = @default_access_troop,
    default_access_role = @default_access_role,
    image_upload_role = @image_upload_role,
    booking_role = @booking_role,
    article_edit_role = @article_edit_role,
    issue_resolve_role = @issue_resolve_role,
    manager_notes_role = @manager_notes_role,
    personal_booking_role = @personal_booking_role,
    default_language = @default_language,
    draft_archive_days = @draft_archive_days,
    rejected_archive_days = @rejected_archive_days,
    package_manage_role = @package_manage_role,
    updated_at = now()
RETURNING *;

-- name: UpsertGroupSMTPConfig :one
INSERT INTO group_settings (
    group_id, notification_email_from, notification_from_name,
    smtp_host, smtp_port, smtp_tls, smtp_user,
    smtp_key_encrypted, smtp_key_masked
)
VALUES (
    @group_id, @notification_email_from, @notification_from_name,
    @smtp_host, @smtp_port, @smtp_tls, @smtp_user,
    @smtp_key_encrypted, @smtp_key_masked
)
ON CONFLICT (group_id) DO UPDATE SET
    notification_email_from = @notification_email_from,
    notification_from_name = @notification_from_name,
    smtp_host = @smtp_host,
    smtp_port = @smtp_port,
    smtp_tls = @smtp_tls,
    smtp_user = @smtp_user,
    smtp_key_encrypted = @smtp_key_encrypted,
    smtp_key_masked = @smtp_key_masked,
    updated_at = now()
RETURNING *;

-- name: CreateGroupSettingsDefaults :one
INSERT INTO group_settings (group_id)
VALUES (@group_id)
ON CONFLICT (group_id) DO NOTHING
RETURNING *;

-- name: GetGroupNotificationDefaults :one
SELECT notification_defaults, default_gruppkanal_channels FROM group_settings
WHERE group_id = @group_id;

-- name: SetGroupNotificationDefaults :exec
UPDATE group_settings SET
    notification_defaults = @notification_defaults,
    default_gruppkanal_channels = @default_gruppkanal_channels,
    updated_at = now()
WHERE group_id = @group_id;

-- name: SetGroupLogo :exec
UPDATE group_settings SET logo_file_id = @logo_file_id, updated_at = now()
WHERE group_id = @group_id;

-- name: ClearGroupLogo :exec
UPDATE group_settings SET logo_file_id = NULL, updated_at = now()
WHERE group_id = @group_id;

-- name: GetGroupLogoFileID :one
SELECT logo_file_id FROM group_settings WHERE group_id = @group_id;

-- name: SetGroupLogoSquare :exec
UPDATE group_settings SET logo_square_file_id = @logo_square_file_id, updated_at = now()
WHERE group_id = @group_id;

-- name: ClearGroupLogoSquare :exec
UPDATE group_settings SET logo_square_file_id = NULL, updated_at = now()
WHERE group_id = @group_id;

-- name: GetGroupLogoSquareFileID :one
SELECT logo_square_file_id FROM group_settings WHERE group_id = @group_id;

-- name: SetGchatCredentials :exec
UPDATE group_settings SET
    gchat_service_account_json_encrypted = @gchat_service_account_json_encrypted,
    gchat_admin_email = @gchat_admin_email,
    updated_at = now()
WHERE group_id = @group_id;

-- name: ClearGchatCredentials :exec
UPDATE group_settings SET
    gchat_service_account_json_encrypted = NULL,
    gchat_admin_email = '',
    updated_at = now()
WHERE group_id = @group_id;

-- name: GetGchatCredentials :one
SELECT gchat_service_account_json_encrypted, gchat_admin_email FROM group_settings
WHERE group_id = @group_id;

-- name: UpdateEnabledChannels :exec
UPDATE group_settings SET enabled_channels = @enabled_channels, updated_at = now()
WHERE group_id = @group_id;

-- name: SetGroupBaseURL :one
UPDATE group_settings SET
    base_url = @base_url,
    base_url_verified_at = NULL,
    base_url_checked_at = NULL,
    base_url_last_error = '',
    base_url_failures = 0,
    updated_at = now()
WHERE group_id = @group_id
RETURNING *;

-- name: ClearGroupBaseURL :execrows
UPDATE group_settings SET
    base_url = '',
    base_url_verified_at = NULL,
    base_url_checked_at = NULL,
    base_url_last_error = '',
    base_url_failures = 0,
    updated_at = now()
WHERE group_id = @group_id;

-- name: UpdateGroupBaseURLVerification :execrows
UPDATE group_settings SET
    base_url_verified_at = @base_url_verified_at,
    base_url_checked_at = @base_url_checked_at,
    base_url_last_error = @base_url_last_error,
    base_url_failures = @base_url_failures,
    updated_at = now()
WHERE group_id = @group_id AND base_url = @base_url;

-- name: ListGroupsWithBaseURL :many
-- Deliberately cross-tenant: the background verifier scans every group with a
-- custom domain. Each follow-up read/write is scoped by group_id.
SELECT group_id FROM group_settings
WHERE base_url <> '';

-- name: ClearAllGchatSpacesForGroup :exec
UPDATE teams SET gchat_space_id = NULL, gchat_space_changed_at = now()
WHERE group_id = @group_id AND gchat_space_id IS NOT NULL;

-- name: CountArticlesForLocation :one
SELECT count(*) FROM articles
WHERE group_id = @group_id AND location_id = @location_id;

-- name: CountArticlesForCategory :one
SELECT count(*) FROM articles
WHERE group_id = @group_id AND category_id = @category_id;
