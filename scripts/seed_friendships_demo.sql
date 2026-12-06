-- Run manually against the isolated Doratou demo database with psql.
BEGIN;

DO $$
BEGIN
    IF current_database() <> 'doratou_finance_demo' THEN
        RAISE EXCEPTION 'This fixture requires the doratou_finance_demo database';
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM users
        WHERE email = 'owner@test.com' AND status = 'ACTIVE'
          AND deleted_at IS NULL AND password_hash IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'Seeded Alice account is missing or inactive';
    END IF;
END $$;

INSERT INTO users (name, email, password_hash, is_email_verified, friend_code, created_at, updated_at)
SELECT fixture.name, fixture.email, alice.password_hash, TRUE,
       generate_short_user_friend_code(),
       CURRENT_TIMESTAMP - INTERVAL '80 days', CURRENT_TIMESTAMP
FROM users AS alice
CROSS JOIN (VALUES
    ('نیلوفر احمدی', 'niloufar.ahmadi@demo.example.test'),
    ('پارسا رضایی', 'parsa.rezaei@demo.example.test'),
    ('نگار یوسفی', 'negar.yousefi@demo.example.test'),
    ('فرهاد سعیدی', 'farhad.saeidi@demo.example.test'),
    ('الهام کریمی', 'elham.karimi@demo.example.test'),
    ('کاوه رستمی', 'kaveh.rostami@demo.example.test'),
    ('نازنین حیدری', 'nazanin.heydari@demo.example.test')
) AS fixture(name, email)
WHERE alice.email = 'owner@test.com' AND alice.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM users AS existing
      WHERE existing.email = fixture.email AND existing.deleted_at IS NULL
  )
ON CONFLICT DO NOTHING;

WITH cases(email, incoming, relationship_status, request_age, response_age, deletion_age) AS (
    VALUES
        ('sara@test.com',                         TRUE,  'ACCEPTED', INTERVAL '21 days', INTERVAL '19 days', NULL),
        ('niloufar.ahmadi@demo.example.test',      FALSE, 'ACCEPTED', INTERVAL '12 days', INTERVAL '11 days', NULL),
        ('mahsa@test.com',                        TRUE,  'PENDING',  INTERVAL '2 days',  NULL,               NULL),
        ('parsa.rezaei@demo.example.test',         TRUE,  'PENDING',  INTERVAL '4 hours', NULL,               NULL),
        ('nima@test.com',                         FALSE, 'PENDING',  INTERVAL '1 day',   NULL,               NULL),
        ('negar.yousefi@demo.example.test',        FALSE, 'PENDING',  INTERVAL '8 hours', NULL,               NULL),
        ('farhad.saeidi@demo.example.test',        FALSE, 'REJECTED', INTERVAL '18 hours', INTERVAL '6 hours', NULL),
        ('sina@test.com',                         TRUE,  'REJECTED', INTERVAL '3 days',  INTERVAL '1 day',  NULL),
        ('elham.karimi@demo.example.test',         FALSE, 'PENDING',  INTERVAL '7 hours', NULL,               INTERVAL '2 hours'),
        ('kaveh.rostami@demo.example.test',        TRUE,  'ACCEPTED', INTERVAL '32 days', INTERVAL '31 days', INTERVAL '5 days')
)
INSERT INTO friendships (
    requester_user_id, receiver_user_id, status,
    created_at, requested_at, responded_at, updated_at, deleted_at
)
SELECT CASE WHEN cases.incoming THEN other.id ELSE alice.id END,
       CASE WHEN cases.incoming THEN alice.id ELSE other.id END,
       cases.relationship_status::friendship_status,
       CURRENT_TIMESTAMP - cases.request_age,
       CURRENT_TIMESTAMP - cases.request_age,
       CURRENT_TIMESTAMP - cases.response_age,
       CURRENT_TIMESTAMP - COALESCE(cases.deletion_age, cases.response_age, cases.request_age),
       CURRENT_TIMESTAMP - cases.deletion_age
FROM cases
JOIN users AS other ON other.email = cases.email AND other.status = 'ACTIVE' AND other.deleted_at IS NULL
CROSS JOIN users AS alice
WHERE alice.email = 'owner@test.com' AND alice.deleted_at IS NULL
ON CONFLICT DO NOTHING;

COMMIT;
