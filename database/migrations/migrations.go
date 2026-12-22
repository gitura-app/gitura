// Package migrations lists gitura's database migrations, which run on SQLite, Postgres and MySQL alike.
package migrations

import "go.laravel.com/db"

// All lists every migration in the order it runs.
var All = []db.Migration{
	{Name: "2026_12_09_000000_create_users_table", Run: createUsersTable},
	{Name: "2026_12_09_000001_create_inbox_tables", Run: createInboxTables},
	{Name: "2026_12_09_000002_import_legacy_inbox", Run: importLegacyInbox},
	{Name: "2026_12_10_000100_create_guide_tables", Run: createGuideTables},
	{Name: "2026_12_10_000101_import_legacy_guides", Run: importLegacyGuides},
	{Name: "2026_12_10_000200_create_grill_tables", Run: createGrillTables},
	{Name: "2026_12_10_000201_import_legacy_grills", Run: importLegacyGrills},
	{Name: "2026_12_10_000300_create_pr_tables", Run: createPRTables},
	{Name: "2026_12_10_000301_import_legacy_pr_state", Run: importLegacyPRState},
	{Name: "2026_12_10_000400_add_preferences_to_users_table", Run: addPreferencesToUsersTable},
	{Name: "2026_12_11_000100_create_oauth_tables", Run: createOAuthTables},
	{Name: "2026_12_11_000200_add_waitlisted_at_to_users_table", Run: addWaitlistedAtToUsersTable},
	{Name: "2026_12_12_000100_add_bridge_replies", Run: addBridgeReplies},
	{Name: "2026_12_14_000100_add_scope_to_oauth_tables", Run: addScopeToOAuthTables},
	{Name: "2026_12_15_000100_create_push_subscriptions_table", Run: createPushSubscriptionsTable},
	{Name: "2026_12_21_000100_add_settled_to_grill_sessions", Run: addSettledToGrillSessions},
	{Name: "2026_12_22_000100_add_origin_to_inbox_items", Run: addOriginToInboxItems},
	{Name: "2026_12_22_000200_create_reply_proposals_tables", Run: createReplyProposalsTables},
}
