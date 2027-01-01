# Badges & Group Awards

The Doratou badge system rewards user participation automatically via domain events without monetary rewards, token payouts, or score deductions when items are deleted after being recorded.

- **Permanent profile badges (`user_badges`):** 9 categories with 5 uppercase tiers (`NONE`, `BRONZE`, `SILVER`, `GOLD`, `DIAMOND`). Definitions and exponential thresholds live in `internal/domain/entity/badge.go`.
- **Per-group closing awards (`group_awards`):** 8 single-winner titles computed idempotently when a group transitions to `CLOSED`.
- **Start policy:** Applies from deployment forward with no historical backfill and no group-wide announcement notification on closure.

## Permanent Badge Rules

| `badge_key` | Persian Title | Bronze | Silver | Gold | Diamond | Source Trigger (`EventBus`) |
| :--- | :--- | :---: | :---: | :---: | :---: | :--- |
| `GROUP_REGULAR` | پایه‌ثابت | 10 | 35 | 150 | 750 | `GroupClosed` per active member at close time |
| `GROUP_MANAGER` | مدیر | 6 | 20 | 80 | 400 | `GroupClosed` for `OwnerUserID` |
| `FAST_SETTLER` | خوش‌حساب | 25 | 90 | 360 | 1800 | `SettlementResponded` (`SUCCESS`, `0 <= confirmed_at - created_at <= 24h`) |
| `EXPENSE_LOGGER` | دونگ‌نویس | 100 | 400 | 2000 | 13000 | `ExpenseCreated` |
| `CHECKLIST_HELPER` | تدارکات‌چی | 35 | 130 | 650 | 3600 | `ChecklistUpdated` (`Action == "claimed"`, shared `GROUP` items only) |
| `GALLERY_PHOTOGRAPHER` | پاپاراتزی | 100 | 400 | 2000 | 12000 | `GalleryMediaAdded` (`Kind == "IMAGE"` only; videos and previews excluded) |
| `POLL_PARTICIPANT` | مردمی | 50 | 200 | 900 | 5500 | `PollCreated` + `PollVoted` (deduped by `(user_id, POLL_PARTICIPANT, POLL_VOTE, poll_id)`) |
| `SOCIAL_CONNECTOR` | رفیقِ رفیق‌ها | 40 | 140 | 600 | 3000 | `FriendRequestResponded` (`ACCEPTED`, credited to both requester and responder) |
| `LUCKY_WINNER` | خوش‌شانس | 15 | 50 | 220 | 1200 | `LuckyDrawCompleted` when `Winner.Type == USER` |

## Per-Group Closing Awards Rules

Only active group members (`status = 'ACTIVE' AND left_at IS NULL`) at closure time are eligible.

| `award_key` | Persian Title | Winning Rule | Minimum Eligibility | Tie-Breakers | `metric_value` Unit |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `GROUP_SPONSOR` | مادرخرجِ اکیپ | Highest sum paid as expense creator | `>= 2` group expenses and winner paid `> 0` | Higher expense count -> earliest `MAX(created_at)` -> lower `member_id` | Total Toman paid |
| `GROUP_FAST_SETTLER` | خوش‌حساب | Earliest `MAX(confirmed_at)` among settled debtors | Active debtor with `>= 1` `SUCCESS` outgoing settlement and ledger `NetToman >= 0` | Higher total confirmed settlement amount -> lower `member_id` | Seconds from `groups.created_at` |
| `GROUP_ACCOUNTANT` | حسابدار | Highest expense count | Winner logged `>= 3` expenses | More expenses with non-deleted receipts -> earliest `MAX(created_at)` -> lower `member_id` | Expense count |
| `GROUP_ALL_ROUNDER` | همه‌کاره‌ی اکیپ | Most claimed shared `GROUP` checklist items | Winner claimed `>= 2` items | Earliest `MAX(updated_at)` -> lower `member_id` | Claimed item count |
| `GROUP_PHOTOGRAPHER` | عکاس‌باشیِ سفر | Most uploaded `GALLERY_IMAGE` items | Winner uploaded `>= 5` images | Earliest `MAX(created_at)` -> lower `member_id` | Image count |
| `GROUP_DEMOCRAT` | دموکراتِ اکیپ | Highest `created_polls + distinct_voted_polls` | `>= 2` polls in group and score `> 0` | Higher distinct voted polls -> earliest last activity -> lower `member_id` | `created + voted` count |
| `GROUP_LUCKY_ONE` | خوش‌شانسِ اکیپ | Most completed `USER` lucky draw wins | `>= 1` completed draw and winner won `>= 1` | Earliest `MAX(completed_at)` -> lower `member_id` | Win count |
| `GROUP_SPECIAL_GUEST` | مهمونِ ویژه | Lowest direct spend among settled participants | `>= 3` active members, `>= 2` group expenses, `NetToman >= 0`, participated via expense or share `> 0` | Higher total expense share received -> earliest `joined_at` -> lower `member_id` | Direct Toman paid |

## Notification Contract (`badge.tier_upgraded`)

- Emitted strictly post-commit only when `RecordProgress` advances `current_tier` (e.g. `NONE` -> `BRONZE`, `BRONZE` -> `SILVER`).
- Supported on **`WEBSOCKET`** (and persisted in `notifications`) with `Toggleable: true`. Not supported on `TELEGRAM`.
- Example `data` payload:

```json
{
  "badge_key": "GROUP_REGULAR",
  "badge_title_fa": "پایه‌ثابت",
  "old_tier": "NONE",
  "new_tier": "BRONZE",
  "progress_count": 3,
  "upgraded_at": "2027-01-02T12:00:00Z"
}
```

## Endpoint Map

| Method | Path | Rate Limiter | Purpose |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/badges/catalog` | `rl.Read` | Static domain catalog for badges and group awards |
| `GET` | `/api/v1/users/me/badges` | `rl.Read` | Authenticated user's progress on all 9 permanent badges |
| `GET` | `/api/v1/users/:id/badges` | `rl.LookupPoW` | Target active user's progress on all 9 permanent badges |
| `GET` | `/api/v1/groups/:groupID/awards` | `rl.Read` | Closed group award winners (`409 GROUP_NOT_CLOSED` otherwise) |
| `GET` | `/api/v1/admin/groups/:groupID/awards` | `rl.Admin` | Admin read-only access to closed group award winners (`groupadmin.Read`) |

See `bruno/Badges` and `bruno/Admin Groups/33. Get Group Awards.bru` for runnable requests, field tables, sample payloads, and error codes.

## Database, Concurrency & Validation

Run `go run ./cmd/migrate up` to apply `migrations/20270102120000_create_badges_and_awards.sql`.

- `badge_progress_events` enforces idempotency via `UNIQUE (user_id, badge_key, source_type, source_id)`.
- `user_badges` updates `progress_count` and evaluates tier promotion inside a single atomic GORM/PostgreSQL transaction (`INSERT ... ON CONFLICT DO UPDATE ... RETURNING`) without a separate read-then-write race window.
- `group_awards` acquires a transaction-scoped advisory lock (`pg_advisory_xact_lock`) per group and saves winners idempotently with `ON CONFLICT (group_id, award_key) DO NOTHING`.

Optional PostgreSQL integration verification (requires a localhost PostgreSQL admin URL):

```powershell
$env:DORATOU_BADGE_TEST_ADMIN_URL="postgres://postgres:postgres@127.0.0.1:5432/postgres?sslmode=disable"
go test -v -count=1 ./internal/application/service -run "TestBadge"
```
