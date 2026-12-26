# OpenAPI Coverage Matrix

Inventory of Seerr OpenAPI endpoints classified by Terraform provider support and scope.

## Coverage Summary

- **Total OpenAPI Paths**: 169
- **Total Endpoints (Methods)**: 218
- **Covered Paths**: 87 (51.5%)
- **Intentionally Out of Scope**: 82 (48.5%)
- **Uncovered Settings/User Backlog**: 0 (0.0%)

## Classification Legend

- `covered`: Endpoint is fully mapped to a Terraform resource or data source.
- `uncovered`: Configuration or user endpoint suitable for future Terraform provider coverage (backlog candidate).
- `intentionally-out-of-scope`: Interactive search/browse, transient test action, session auth, or runtime log/cache flush endpoint out of scope for infrastructure-as-code management.

## Path Coverage Matrix

| Path | Methods | Classification | Mapped Resource / Notes |
|---|---|---|---|
| `/auth/jellyfin` | POST | `intentionally-out-of-scope` | Interactive Jellyfin login |
| `/auth/jellyfin/quickconnect/authenticate` | POST | `intentionally-out-of-scope` | Interactive login |
| `/auth/jellyfin/quickconnect/check` | GET | `intentionally-out-of-scope` | Interactive login |
| `/auth/jellyfin/quickconnect/initiate` | POST | `intentionally-out-of-scope` | Interactive login |
| `/auth/local` | POST | `intentionally-out-of-scope` | Interactive login endpoint |
| `/auth/logout` | POST | `intentionally-out-of-scope` | Session logout action |
| `/auth/me` | GET | `intentionally-out-of-scope` | Session authentication status |
| `/auth/plex` | POST | `intentionally-out-of-scope` | Interactive Plex OAuth login endpoint |
| `/auth/reset-password` | POST | `intentionally-out-of-scope` | Interactive password reset |
| `/auth/reset-password/{guid}` | POST | `intentionally-out-of-scope` | Interactive password reset |
| `/backdrops` | GET | `intentionally-out-of-scope` | TMDB/media UI backdrop lookup |
| `/blacklist` | GET, POST | `intentionally-out-of-scope` | Legacy alias for blocklist |
| `/blacklist/{tmdbId}` | DELETE, GET | `intentionally-out-of-scope` | Legacy alias for blocklist |
| `/blocklist` | GET, POST | `covered` | `seerr_blocklist` - Blocklist resource & data source |
| `/blocklist/collection/{collectionId}` | DELETE, POST | `covered` | `seerr_blocklist` - Blocklist collection resource |
| `/blocklist/{tmdbId}` | DELETE, GET | `covered` | `seerr_blocklist` - Blocklist item resource |
| `/certifications/movie` | GET | `intentionally-out-of-scope` | TMDB certifications lookup |
| `/certifications/tv` | GET | `intentionally-out-of-scope` | TMDB certifications lookup |
| `/collection/{collectionId}` | GET | `intentionally-out-of-scope` | TMDB collection details query |
| `/discover/genreslider/movie` | GET | `intentionally-out-of-scope` | Interactive genre slider lookup |
| `/discover/genreslider/tv` | GET | `intentionally-out-of-scope` | Interactive genre slider lookup |
| `/discover/keyword/{keywordId}/movies` | GET | `intentionally-out-of-scope` | Interactive keyword movie lookup |
| `/discover/movies` | GET | `intentionally-out-of-scope` | Interactive movie discovery endpoint |
| `/discover/movies/genre/{genreId}` | GET | `intentionally-out-of-scope` | Interactive movie lookup |
| `/discover/movies/language/{language}` | GET | `intentionally-out-of-scope` | Interactive movie lookup |
| `/discover/movies/studio/{studioId}` | GET | `intentionally-out-of-scope` | Interactive movie lookup |
| `/discover/movies/upcoming` | GET | `intentionally-out-of-scope` | Interactive upcoming movies endpoint |
| `/discover/trending` | GET | `intentionally-out-of-scope` | Interactive trending media endpoint |
| `/discover/tv` | GET | `intentionally-out-of-scope` | Interactive TV discovery endpoint |
| `/discover/tv/genre/{genreId}` | GET | `intentionally-out-of-scope` | Interactive TV lookup |
| `/discover/tv/language/{language}` | GET | `intentionally-out-of-scope` | Interactive TV lookup |
| `/discover/tv/network/{networkId}` | GET | `intentionally-out-of-scope` | Interactive TV lookup |
| `/discover/tv/upcoming` | GET | `intentionally-out-of-scope` | Interactive upcoming TV endpoint |
| `/discover/watchlist` | GET | `intentionally-out-of-scope` | Interactive watchlist discovery |
| `/genres/movie` | GET | `intentionally-out-of-scope` | TMDB genres lookup |
| `/genres/tv` | GET | `intentionally-out-of-scope` | TMDB genres lookup |
| `/issue` | GET, POST | `covered` | `seerr_issue` - Issue resource & data source |
| `/issue/count` | GET | `covered` | `seerr_issues` - Issue counts data source |
| `/issue/{issueId}` | DELETE, GET | `covered` | `seerr_issue` - Issue item resource |
| `/issue/{issueId}/comment` | POST | `covered` | `seerr_issue_comment` - Issue comment creation |
| `/issue/{issueId}/{status}` | POST | `intentionally-out-of-scope` | Issue status update action |
| `/issueComment/{commentId}` | DELETE, GET, PUT | `covered` | `seerr_issue_comment` - Issue comment item resource |
| `/keyword/{keywordId}` | GET | `intentionally-out-of-scope` | TMDB keyword details |
| `/languages` | GET | `intentionally-out-of-scope` | TMDB languages list |
| `/media` | GET | `covered` | `seerr_media` - Media list data source; seerr_media_item and seerr_media_status reads page through it |
| `/media/{mediaId}` | DELETE | `intentionally-out-of-scope` | Media item deletion (Seerr has no single-item GET; seerr_media_item reads through /media) |
| `/media/{mediaId}/file` | DELETE | `intentionally-out-of-scope` | Media file info |
| `/media/{mediaId}/watch_data` | GET | `intentionally-out-of-scope` | Media watch stats query |
| `/media/{mediaId}/{status}` | POST | `covered` | `seerr_media_status` - Media availability status action resource |
| `/movie/{movieId}` | GET | `intentionally-out-of-scope` | TMDB movie details query |
| `/movie/{movieId}/ratings` | GET | `intentionally-out-of-scope` | TMDB movie ratings query |
| `/movie/{movieId}/ratingscombined` | GET | `intentionally-out-of-scope` | TMDB movie combined ratings query |
| `/movie/{movieId}/recommendations` | GET | `intentionally-out-of-scope` | TMDB movie recommendations query |
| `/movie/{movieId}/similar` | GET | `intentionally-out-of-scope` | TMDB movie similar query |
| `/network/{networkId}` | GET | `intentionally-out-of-scope` | TMDB network details |
| `/overrideRule` | GET, POST | `covered` | `seerr_override_rule` - Override rule resource |
| `/overrideRule/advancedRequest` | POST | `intentionally-out-of-scope` | Interactive override rule evaluation for user media requests |
| `/overrideRule/{ruleId}` | DELETE, PUT | `covered` | `seerr_override_rule` - Override rule item resource |
| `/person/{personId}` | GET | `intentionally-out-of-scope` | TMDB person details query |
| `/person/{personId}/combined_credits` | GET | `intentionally-out-of-scope` | TMDB person credits query |
| `/regions` | GET | `intentionally-out-of-scope` | TMDB regions list |
| `/request` | GET, POST | `covered` | `seerr_request` - Media request resource & data source |
| `/request/count` | GET | `covered` | `seerr_requests` - Media request counts data source |
| `/request/{requestId}` | DELETE, GET, PUT | `covered` | `seerr_request` - Media request item resource |
| `/request/{requestId}/retry` | POST | `covered` | `seerr_request_retry` - Request retry resource |
| `/request/{requestId}/{status}` | POST | `covered` | `seerr_request_approval` - Request approval resource |
| `/search` | GET | `intentionally-out-of-scope` | Interactive search endpoint |
| `/search/company` | GET | `intentionally-out-of-scope` | Interactive TMDB company search |
| `/search/keyword` | GET | `intentionally-out-of-scope` | Interactive TMDB keyword search |
| `/service/radarr` | GET | `covered` | `seerr_radarr_service` - Radarr service reachability data source |
| `/service/radarr/{radarrId}` | GET | `covered` | `seerr_radarr_service` - Radarr service instance and profiles data source |
| `/service/sonarr` | GET | `covered` | `seerr_sonarr_service` - Sonarr service reachability data source |
| `/service/sonarr/lookup/{tmdbId}` | GET | `intentionally-out-of-scope` | Sonarr series lookup by TMDB ID |
| `/service/sonarr/{sonarrId}` | GET | `covered` | `seerr_sonarr_service` - Sonarr service instance and profiles data source |
| `/settings/about` | GET | `covered` | `seerr_about` - System diagnostics and about data source |
| `/settings/cache` | GET | `intentionally-out-of-scope` | Runtime cache status & flush controls |
| `/settings/cache/dns/{dnsEntry}/flush` | POST | `intentionally-out-of-scope` | Runtime DNS cache flush endpoint |
| `/settings/cache/{cacheId}/flush` | POST | `intentionally-out-of-scope` | Runtime cache flush endpoint |
| `/settings/discover` | GET, POST | `covered` | `seerr_discover_slider` - Discover slider resource & data source |
| `/settings/discover/add` | POST | `covered` | `seerr_discover_slider` - Discover slider add action |
| `/settings/discover/reset` | GET | `covered` | `seerr_discover_slider` - Discover slider reset helper |
| `/settings/discover/{sliderId}` | DELETE, PUT | `covered` | `seerr_discover_slider` - Discover slider item resource |
| `/settings/initialize` | POST | `intentionally-out-of-scope` | First-run initial setup wizard endpoint |
| `/settings/jellyfin` | GET, POST | `covered` | `seerr_jellyfin_settings` - Jellyfin settings resource & data source |
| `/settings/jellyfin/library` | GET | `covered` | `seerr_jellyfin_library_settings` - Jellyfin library enable/disable settings |
| `/settings/jellyfin/library/sync` | POST | `covered` | `seerr_jellyfin_library_sync` - Jellyfin library sync trigger |
| `/settings/jellyfin/library/{libraryId}` | PUT | `covered` | `seerr_jellyfin_library_settings` - Jellyfin individual library setting |
| `/settings/jellyfin/sync` | GET, POST | `covered` | `seerr_jellyfin_library_sync` - Jellyfin library sync trigger |
| `/settings/jellyfin/users` | GET | `intentionally-out-of-scope` | Transient user lookup for Jellyfin server configuration |
| `/settings/jobs` | GET | `covered` | `seerr_jobs` - Jobs data source |
| `/settings/jobs/{jobId}/cancel` | POST | `covered` | `seerr_job_run` - Job cancel action on destroy |
| `/settings/jobs/{jobId}/run` | POST | `covered` | `seerr_job_run` - Job trigger action resource |
| `/settings/jobs/{jobId}/schedule` | POST | `covered` | `seerr_job_schedule` - Job schedule resource |
| `/settings/logs` | GET | `intentionally-out-of-scope` | Runtime application logs endpoint |
| `/settings/main` | GET, POST | `covered` | `seerr_main_settings` - Main settings resource & data source |
| `/settings/main/regenerate` | POST | `intentionally-out-of-scope` | API key regeneration helper on main settings endpoint |
| `/settings/metadatas` | GET, PUT | `covered` | `seerr_metadata_settings` - Metadata settings resource & data source |
| `/settings/metadatas/test` | POST | `intentionally-out-of-scope` | Transient test endpoint for metadata provider |
| `/settings/network` | GET, POST | `covered` | `seerr_network_settings` - Network settings resource & data source |
| `/settings/notifications/discord` | GET, POST | `covered` | `seerr_notification_discord` - Discord notification agent resource & data source |
| `/settings/notifications/discord/test` | POST | `covered` | `seerr_notification_agent_test` - Notification agent test action resource |
| `/settings/notifications/email` | GET, POST | `covered` | `seerr_notification_email` - Email notification agent resource & data source |
| `/settings/notifications/email/test` | POST | `covered` | `seerr_notification_agent_test` - Notification agent test action resource |
| `/settings/notifications/gotify` | GET, POST | `covered` | `seerr_notification_gotify` - Gotify notification agent resource & data source |
| `/settings/notifications/gotify/test` | POST | `covered` | `seerr_notification_agent_test` - Notification agent test action resource |
| `/settings/notifications/ntfy` | GET, POST | `covered` | `seerr_notification_ntfy` - Ntfy notification agent resource & data source |
| `/settings/notifications/ntfy/test` | POST | `covered` | `seerr_notification_agent_test` - Notification agent test action resource |
| `/settings/notifications/pushbullet` | GET, POST | `covered` | `seerr_notification_pushbullet` - Pushbullet notification agent resource & data source |
| `/settings/notifications/pushbullet/test` | POST | `covered` | `seerr_notification_agent_test` - Notification agent test action resource |
| `/settings/notifications/pushover` | GET, POST | `covered` | `seerr_notification_pushover` - Pushover notification agent resource & data source |
| `/settings/notifications/pushover/sounds` | GET | `covered` | `seerr_pushover_sounds` - Pushover notification sounds data source |
| `/settings/notifications/pushover/test` | POST | `covered` | `seerr_notification_agent_test` - Notification agent test action resource |
| `/settings/notifications/slack` | GET, POST | `covered` | `seerr_notification_slack` - Slack notification agent resource & data source |
| `/settings/notifications/slack/test` | POST | `covered` | `seerr_notification_agent_test` - Notification agent test action resource |
| `/settings/notifications/telegram` | GET, POST | `covered` | `seerr_notification_telegram` - Telegram notification agent resource & data source |
| `/settings/notifications/telegram/test` | POST | `covered` | `seerr_notification_agent_test` - Notification agent test action resource |
| `/settings/notifications/webhook` | GET, POST | `covered` | `seerr_notification_webhook` - Webhook notification agent resource & data source |
| `/settings/notifications/webhook/test` | POST | `covered` | `seerr_notification_agent_test` - Notification agent test action resource |
| `/settings/notifications/webpush` | GET, POST | `covered` | `seerr_notification_webpush` - Webpush notification agent resource & data source |
| `/settings/notifications/webpush/test` | POST | `covered` | `seerr_notification_agent_test` - Notification agent test action resource |
| `/settings/plex` | GET, POST | `covered` | `seerr_plex_settings` - Plex settings resource & data source |
| `/settings/plex/devices/servers` | GET | `covered` | `seerr_plex_devices` - Transient device discovery endpoint for Plex |
| `/settings/plex/library` | GET | `covered` | `seerr_plex_library_settings` - Plex library enable/disable settings |
| `/settings/plex/library/sync` | POST | `covered` | `seerr_plex_library_sync` - Plex library sync trigger |
| `/settings/plex/library/{libraryId}` | PUT | `covered` | `seerr_plex_library_settings` - Plex individual library setting |
| `/settings/plex/sync` | GET, POST | `covered` | `seerr_plex_library_sync` - Plex library sync trigger |
| `/settings/plex/users` | GET | `intentionally-out-of-scope` | Transient user lookup for Plex server configuration |
| `/settings/public` | GET | `covered` | `seerr_public_settings` - Public settings data source |
| `/settings/radarr` | GET, POST | `covered` | `seerr_radarr_server` - Radarr server resource & data source |
| `/settings/radarr/test` | POST | `covered` | `seerr_radarr_server_test` - Radarr server connection test action resource |
| `/settings/radarr/{radarrId}` | DELETE, PUT | `covered` | `seerr_radarr_server` - Radarr server instance resource |
| `/settings/radarr/{radarrId}/profiles` | GET | `covered` | `seerr_radarr_quality_profile` - Radarr quality profiles data source |
| `/settings/sonarr` | GET, POST | `covered` | `seerr_sonarr_server` - Sonarr server resource & data source |
| `/settings/sonarr/test` | POST | `covered` | `seerr_sonarr_server_test` - Sonarr server connection test action resource |
| `/settings/sonarr/{sonarrId}` | DELETE, PUT | `covered` | `seerr_sonarr_server` - Sonarr server instance resource |
| `/settings/tautulli` | GET, POST | `covered` | `seerr_tautulli_settings` - Tautulli settings resource & data source |
| `/status` | GET | `intentionally-out-of-scope` | Service health & version status endpoint |
| `/status/appdata` | GET | `intentionally-out-of-scope` | App data path info endpoint |
| `/studio/{studioId}` | GET | `intentionally-out-of-scope` | TMDB studio details |
| `/tv/{tvId}` | GET | `intentionally-out-of-scope` | TMDB TV details query |
| `/tv/{tvId}/ratings` | GET | `intentionally-out-of-scope` | TMDB TV ratings query |
| `/tv/{tvId}/recommendations` | GET | `intentionally-out-of-scope` | TMDB TV recommendations query |
| `/tv/{tvId}/season/{seasonNumber}` | GET | `intentionally-out-of-scope` | TMDB TV season details |
| `/tv/{tvId}/similar` | GET | `intentionally-out-of-scope` | TMDB TV similar query |
| `/user` | GET, POST, PUT | `covered` | `seerr_user` - User list/create resource & data source |
| `/user/import-from-jellyfin` | POST | `covered` | `seerr_user_import_jellyfin` - Jellyfin user import resource & data source |
| `/user/import-from-plex` | POST | `covered` | `seerr_user_import_plex` - Plex user import resource & data source |
| `/user/jellyfin/{jellyfinUserId}` | GET | `intentionally-out-of-scope` | Jellyfin user lookup |
| `/user/registerPushSubscription` | POST | `intentionally-out-of-scope` | Browser push notification registration |
| `/user/{userId}` | DELETE, GET, PUT | `covered` | `seerr_user` - User resource & data source |
| `/user/{userId}/pushSubscription/{endpoint}` | DELETE, GET | `intentionally-out-of-scope` | Browser push notification item |
| `/user/{userId}/pushSubscriptions` | GET | `intentionally-out-of-scope` | Browser push notifications list |
| `/user/{userId}/quota` | GET | `covered` | `seerr_user_quota` - User quota resource & data source |
| `/user/{userId}/requests` | GET | `covered` | `seerr_user_requests` - Per-user request history data source |
| `/user/{userId}/settings/linked-accounts/jellyfin` | DELETE, POST | `covered` | `seerr_user` - Jellyfin account linking on user resource |
| `/user/{userId}/settings/linked-accounts/jellyfin/quickconnect` | POST | `intentionally-out-of-scope` | Jellyfin QuickConnect linking |
| `/user/{userId}/settings/linked-accounts/plex` | DELETE, POST | `covered` | `seerr_user` - Plex account linking on user resource |
| `/user/{userId}/settings/main` | GET, POST | `covered` | `seerr_user` - User main settings |
| `/user/{userId}/settings/notifications` | GET, POST | `covered` | `seerr_user_notification_settings` - User notification settings resource & data source |
| `/user/{userId}/settings/notifications/pushover/sounds` | GET | `covered` | `seerr_pushover_sounds` - Pushover notification sounds data source (user_id) |
| `/user/{userId}/settings/password` | GET, POST | `intentionally-out-of-scope` | Interactive password update action |
| `/user/{userId}/settings/permissions` | GET, POST | `covered` | `seerr_user_permissions` - User permissions resource & data source |
| `/user/{userId}/watch_data` | GET | `intentionally-out-of-scope` | Per-user watch data query |
| `/user/{userId}/watchlist` | GET | `covered` | `seerr_user_watchlist_settings` - User watchlist settings resource & data source |
| `/watchlist` | POST | `intentionally-out-of-scope` | User watchlist items endpoint |
| `/watchlist/{tmdbId}` | DELETE | `intentionally-out-of-scope` | Watchlist item query |
| `/watchproviders/movies` | GET | `intentionally-out-of-scope` | Watch providers query |
| `/watchproviders/regions` | GET | `intentionally-out-of-scope` | Watch provider regions query |
| `/watchproviders/tv` | GET | `intentionally-out-of-scope` | Watch providers query |

## Refreshing the Snapshot & Inventory

To update the OpenAPI snapshot from upstream Seerr and re-validate coverage:

```bash
# Download the latest seerr-api.yml snapshot
curl -fsSL https://raw.githubusercontent.com/seerr-team/seerr/develop/seerr-api.yml -o tools/openapi/seerr-api.yml

# Run the OpenAPI coverage audit and generate openapi-coverage.md
go test -v ./tools/openapi/...
```
