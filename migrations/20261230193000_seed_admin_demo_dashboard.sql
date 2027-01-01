-- +goose Up
-- +goose StatementBegin
DO $demo$
DECLARE
    seeded_at CONSTANT timestamptz := CURRENT_TIMESTAMP;
    seed_namespace CONSTANT text := 'admin-demo.dorato.test';
    seed_marker CONSTANT text := 'admin-demo-20261230';
    user_ids bigint[] := array_fill(NULL::bigint, ARRAY[24]);
    group_ids bigint[] := array_fill(NULL::bigint, ARRAY[9]);
    account_id bigint;
    group_id_created bigint;
    owner_member_id bigint;
    member_ids bigint[];
    record_id bigint;
    option_ids bigint[];
    demo_ali_id bigint;
    event_time timestamptz;
    group_created timestamptz;
    resolved_time timestamptz;
    purchased_at timestamptz;
    premium_expires_at timestamptz;
    spend_id bigint;
    raw_tokens bigint;
    charged_tokens bigint;
    balance bigint;
    share_amount bigint;
    candidates jsonb;
    item record;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended(seed_marker, 0));
    IF EXISTS (
        SELECT 1 FROM wallet_transactions
        WHERE idempotency_key = seed_marker || '-purchase-3'
    ) THEN
        RETURN;
    END IF;

    -- Reserve a separate namespace and never update an account matched by email.
    IF EXISTS (SELECT 1 FROM users WHERE lower(email) LIKE '%@' || seed_namespace) THEN
        RAISE EXCEPTION 'Admin demo account namespace is already in use';
    END IF;

    FOR item IN SELECT * FROM (VALUES
        (1, 'sahar.karimi', 'سحر کریمی', 57, 34),
        (2, 'arash.moradi', 'آرش مرادی', 52, 16),
        (3, 'leila.esmaili', 'لیلا اسماعیلی', 48, 4),
        (4, 'omid.naderi', 'امید نادری', 42, NULL),
        (5, 'tina.najafi', 'تینا نجفی', 38, 21),
        (6, 'nima.amiri', 'نیما امیری', 33, 11),
        (7, 'saba.yousefi', 'صبا یوسفی', 30, 2),
        (8, 'mostafa.azizi', 'مصطفی عزیزی', 27, 24),
        (9, 'mina.hosseini', 'مینا حسینی', 24, 6),
        (10, 'shahin.rahimi', 'شاهین رحیمی', 22, 3),
        (11, 'armita.sadeghi', 'آرمیتا صادقی', 20, 13),
        (12, 'farhad.salimi', 'فرهاد سلیمی', 19, NULL),
        (13, 'pegah.farhadi', 'پگاه فرهادی', 17, 1),
        (14, 'arman.motamedi', 'آرمان معتمدی', 15, 5),
        (15, 'shirin.norouzi', 'شیرین نوروزی', 13, 1),
        (16, 'pouya.abbasi', 'پویا عباسی', 12, 8),
        (17, 'romina.jafari', 'رومینا جعفری', 10, 2),
        (18, 'amin.kazemi', 'امین کاظمی', 9, 3),
        (19, 'mahnaz.ebrahimi', 'مهناز ابراهیمی', 7, 1),
        (20, 'pedram.malek', 'پدرام ملک', 5, 0),
        (21, 'elham.soltani', 'الهام سلطانی', 4, 0),
        (22, 'babak.samani', 'بابک سامانی', 3, NULL),
        (23, 'nastaran.rasouli', 'نسترن رسولی', 2, NULL),
        (24, 'mohsen.davari', 'محسن داوری', 1, NULL)
    ) AS u(slot, alias, name, age_days, login_days) ORDER BY slot LOOP
        event_time := seeded_at - item.age_days * interval '1 day' + (item.slot % 4) * interval '1 hour';
        INSERT INTO users (name, email, password_hash, friend_code, registration_method, status,
                           blocked_at, last_login_at, created_at, updated_at)
        VALUES (item.name, item.alias || '@' || seed_namespace, '!', generate_short_user_friend_code(),
                'EMAIL', CASE WHEN item.slot IN (4, 23) THEN 'INACTIVE'::user_status ELSE 'ACTIVE'::user_status END,
                CASE WHEN item.slot IN (4, 23) THEN seeded_at - interval '12 hours' END,
                seeded_at - item.login_days * interval '1 day' - (item.slot % 5 + 1) * interval '1 hour',
                event_time, event_time)
        RETURNING id INTO account_id;
        user_ids[item.slot] := account_id;
    END LOOP;

    -- Historical mock checkouts use their own price snapshots and wallet balances.
    FOR item IN SELECT * FROM (VALUES
        (3, 150, 1000, 0, NULL), (5, 25, 1000, 8, 'TOKEN_25'), (6, 50, 1000, 12, 'TOKEN_50'),
        (7, 180, 1000, 0, NULL), (9, 50, 1100, 12, 'TOKEN_50'), (10, 100, 1100, 20, 'TOKEN_100'),
        (11, 25, 1100, 8, 'TOKEN_25'), (13, 250, 1100, 0, NULL), (14, 50, 1200, 12, 'TOKEN_50'),
        (15, 50, 1200, 12, 'TOKEN_50'), (16, 10, 1200, 0, 'TOKEN_10'), (17, 100, 1200, 20, 'TOKEN_100'),
        (19, 50, 1200, 12, 'TOKEN_50'), (20, 25, 1200, 8, 'TOKEN_25')
    ) AS p(buyer, quantity, unit_price, discount, package_id) LOOP
        account_id := user_ids[item.buyer];
        SELECT created_at + interval '4 hours' INTO purchased_at FROM users WHERE id = account_id;
        INSERT INTO wallet_transactions (user_id, type, status, description, token_amount, balance_after,
                                         amount_toman, base_unit_price_toman, discount_percent, package_id,
                                         idempotency_key, created_at)
        VALUES (account_id, 'PURCHASE', 'SUCCEEDED', 'خرید آزمایشی توکن', item.quantity, item.quantity,
                item.quantity * item.unit_price * (100 - item.discount) / 100, item.unit_price, item.discount,
                item.package_id, seed_marker || '-purchase-' || item.buyer, purchased_at);
        UPDATE users SET wallet = item.quantity, updated_at = GREATEST(updated_at, purchased_at) WHERE id = account_id;
    END LOOP;

    FOR item IN SELECT * FROM (VALUES
        (1, 3, 'یک هفته در ماسوله', 'خریدهای اقامت و برنامهٔ پیاده‌روی دور روستا.', 32, 'CLOSED', 22, 9, 100, ARRAY[3,1,2,4,5]),
        (2, 5, 'عکاسی صبح جمعه', 'قرارهای صبح زود برای عکاسی در خیابان‌های قدیمی شهر.', 25, 'ACTIVE', NULL, 0, 0, ARRAY[5,1,4,6,7,8]),
        (3, 7, 'تور دوچرخه‌سواری زنجان', 'برنامهٔ مسیر، توقف‌ها و اقامت بین راه.', 21, 'CLOSED', 7, 13, 200, ARRAY[7,2,6,8,9,10]),
        (4, 10, 'کوهنوردی پنجشنبه‌ها', 'هماهنگی مسیرهای سبک، ماشین‌ها و وسایل گروهی.', 14, 'ACTIVE', NULL, 0, 0, ARRAY[10,5,9,11,12,13,14]),
        (5, 13, 'قطار شبانه به یزد', 'رزرو اقامت بافت قدیم و برنامهٔ گشت‌های گروهی.', 11, 'ACTIVE', NULL, 17, 300, ARRAY[13,7,11,12,15,16]),
        (6, 15, 'کارگاه سفال جمعه', 'ثبت‌نام کارگاه و جمع‌کردن سهم مواد اولیه و کوره.', 8, 'SETTLING', NULL, 0, 0, ARRAY[15,9,12,16,17,18]),
        (7, 17, 'شب فیلم و پیتزا', 'انتخاب فیلم، سفارش شام و هماهنگی ساعت دورهمی.', 6, 'ACTIVE', NULL, 0, 0, ARRAY[17,8,13,14,18,19]),
        (8, 20, 'پیاده‌روی کنار دریاچه', 'برنامهٔ نیم‌روزهٔ پیاده‌روی و صبحانهٔ مشترک.', 4, 'ACTIVE', NULL, 0, 0, ARRAY[20,12,17,19,21]),
        (9, 21, 'باشگاه کتاب عصر سه‌شنبه', 'رأی‌گیری برای کتاب بعدی و هماهنگی جلسهٔ اول.', 2, 'ACTIVE', NULL, 0, 0, ARRAY[21,18,20])
    ) AS g(slot, owner, title, description, age_days, group_state, closed_days,
           premium_days, storage_mib, members) ORDER BY slot LOOP
        group_created := seeded_at - item.age_days * interval '1 day';
        resolved_time := seeded_at - item.closed_days * interval '1 day';
        purchased_at := group_created + interval '1 day';
        premium_expires_at := purchased_at + item.premium_days * interval '1 day';
        account_id := user_ids[item.owner];
        INSERT INTO groups (title, description, created_by_user_id, created_at, updated_at)
        VALUES (item.title, item.description, account_id, group_created, group_created)
        RETURNING id INTO group_id_created;
        group_ids[item.slot] := group_id_created;

        INSERT INTO group_members (group_id, user_id, joined_at)
        SELECT group_id_created, u.id,
               GREATEST(u.created_at, group_created + (member.position - 1) * interval '2 hours')
        FROM unnest(item.members) WITH ORDINALITY AS member(slot, position)
        JOIN users u ON u.id = user_ids[member.slot];

        IF item.premium_days > 0 THEN
            -- Snapshot the default premium tariff at the time of this demo purchase.
            raw_tokens := 10 + 2 * cardinality(item.members) * item.premium_days + 7 * (item.storage_mib / 100);
            charged_tokens := raw_tokens - CASE
                WHEN raw_tokens >= 120 THEN raw_tokens * 30 / 100
                WHEN raw_tokens > 30 THEN floor(raw_tokens * 0.30 * (1 - exp(-(raw_tokens - 30) / 20.0)) / (1 - exp(-90 / 20.0)))::bigint
                ELSE 0 END;
            UPDATE users SET wallet = wallet - charged_tokens, updated_at = GREATEST(updated_at, purchased_at)
            WHERE id = account_id RETURNING wallet INTO balance;
            INSERT INTO wallet_transactions (user_id, type, status, description, token_amount, balance_after,
                                             group_id, group_title, idempotency_key, created_at)
            VALUES (account_id, 'SPEND', 'SUCCEEDED', 'فعال‌سازی آزمایشی پرمیوم اکیپ', charged_tokens, balance,
                    group_id_created, item.title, seed_marker || '-premium-' || item.slot, purchased_at)
            RETURNING id INTO spend_id;
            INSERT INTO group_premium_quotes (id, group_id, owner_id, plan_version, expires_at, price_tokens,
                                              member_limit, extra_days, added_storage_bytes, added_hamyar_uses,
                                              wallet_transaction_id, is_initial, added_members, token_price_toman, pricing_version)
            SELECT gen_random_uuid(), group_id_created, account_id, 0, purchased_at + interval '10 minutes',
                   charged_tokens, cardinality(item.members), item.premium_days, item.storage_mib * 1048576,
                   0, spend_id, TRUE, cardinality(item.members), w.base_unit_price_toman, 3
            FROM wallet_transactions w WHERE w.user_id = account_id AND w.type = 'PURCHASE';

            UPDATE groups
            SET is_premium = TRUE, premium_until = premium_expires_at,
                premium_member_limit = cardinality(item.members), premium_storage_bytes = item.storage_mib * 1048576,
                initial_hamyar_uses = 4, hamyar_uses_remaining = 3, plan_version = 1, updated_at = purchased_at
            WHERE id = group_id_created;

            INSERT INTO trip_suggestions (group_id, created_by_user_id, latitude, longitude, start_date, end_date,
                                          people_count, input, summary, model, created_at, updated_at)
            SELECT group_id_created, account_id, trip.lat, trip.lon, (purchased_at AT TIME ZONE 'Asia/Tehran')::date + 1,
                   (purchased_at AT TIME ZONE 'Asia/Tehran')::date + trip.days,
                   cardinality(item.members), jsonb_build_object('city_name', trip.city, 'trip_type', trip.kind),
                   trip.summary, 'demo', purchased_at + interval '2 hours', purchased_at + interval '2 hours 1 minute'
            FROM (VALUES
                (1, 37.155, 48.990, 7, 'ماسوله', 'cultural_historical', 'بازدید از بازار ماسوله، پیاده‌روی کوتاه در مسیر آبشار و یک روز آزاد برای استراحت.'),
                (3, 36.674, 48.484, 10, 'زنجان', 'road_trip', 'حرکت صبح زود، تقسیم مسیر به توقف‌های کوتاه و پیش‌بینی یک روز استراحت وسط سفر.'),
                (5, 31.898, 54.369, 4, 'یزد', 'city_tour', 'گشت پیادهٔ بافت قدیم یزد، یک عصر در باغ دولت‌آباد و بازدید از بازار در صبح روز آخر.')
            ) AS trip(slot, lat, lon, days, city, kind, summary) WHERE trip.slot = item.slot;
        END IF;

        IF item.group_state = 'CLOSED' THEN
            UPDATE groups SET status = 'SETTLING', archived_at = resolved_time, updated_at = resolved_time
            WHERE id = group_id_created;
            UPDATE groups SET status = 'CLOSED', closed_at = resolved_time, updated_at = resolved_time
            WHERE id = group_id_created;
        END IF;
    END LOOP;

    -- Memberships and expenses predate the transition. The existing trigger sets the receipt deadline and quota.
    UPDATE groups SET status = 'SETTLING', archived_at = seeded_at - interval '2 days', updated_at = seeded_at - interval '2 days'
    WHERE id = group_ids[6];

    FOR item IN SELECT * FROM (VALUES
        (4, 7, 'کرایهٔ ماشین تا ابتدای مسیر', 1320000),
        (4, 3, 'چای و صبحانهٔ مسیر', 645000),
        (5, 5, 'بیعانهٔ اقامتگاه یزد', 6800000),
        (5, 2, 'خرید بلیت رفت', 5400000),
        (6, 5, 'مواد اولیه و هزینهٔ کوره', 1920000),
        (7, 2, 'سفارش پیتزا برای شب فیلم', 1470000),
        (8, 1, 'خرید نان و پنیر برای صبحانه', 410000)
    ) AS e(group_slot, days_ago, title, total) ORDER BY days_ago DESC LOOP
        event_time := seeded_at - item.days_ago * interval '1 day' - interval '2 hours';
        group_id_created := group_ids[item.group_slot];
        SELECT array_agg(m.id ORDER BY (m.user_id = g.created_by_user_id) DESC, m.id)
        INTO member_ids FROM groups g JOIN group_members m ON m.group_id = g.id WHERE g.id = group_id_created;
        owner_member_id := member_ids[1];
        INSERT INTO expenses (group_id, title, total_amount_toman, created_by_member_id, occurred_at, created_at, updated_at)
        VALUES (group_id_created, item.title, item.total, owner_member_id, event_time, event_time, event_time)
        RETURNING id INTO record_id;
        INSERT INTO expense_shares (expense_id, group_id, member_id, share_amount_toman, split_value, created_at, updated_at)
        SELECT record_id, group_id_created, m.id, item.total / cardinality(member_ids)
               + CASE WHEN m.position <= item.total % cardinality(member_ids) THEN 1 ELSE 0 END,
               1, event_time, event_time
        FROM unnest(member_ids) WITH ORDINALITY AS m(id, position);

        IF item.group_slot = 6 THEN
            share_amount := item.total / cardinality(member_ids);
            INSERT INTO settlements (group_id, from_member_id, to_member_id, amount_toman, status, note,
                                     paid_at, created_at, updated_at, confirmed_at, balance_legs)
            VALUES
                (group_id_created, member_ids[2], owner_member_id, share_amount, 'SUCCESS', 'سهم مواد اولیه و پخت رو واریز کردم.',
                 event_time + interval '2 days', event_time + interval '2 days 20 minutes', event_time + interval '2 days 2 hours',
                 event_time + interval '2 days 2 hours',
                 jsonb_build_array(jsonb_build_object('from_member_id', member_ids[2], 'to_member_id', owner_member_id, 'amount_toman', share_amount))),
                (group_id_created, member_ids[3], owner_member_id, share_amount / 2, 'PENDING', 'نصف سهم کارگاه امروز پرداخت شد.',
                 seeded_at - interval '8 hours', seeded_at - interval '7 hours 50 minutes', seeded_at - interval '7 hours 50 minutes', NULL, NULL);
        END IF;
    END LOOP;

    FOR item IN SELECT * FROM (VALUES
        (2, 13, 'قرار عکاسی کجا باشه؟', 'لاله‌زار', 'میدان مشق', TRUE),
        (4, 5, 'این هفته کدوم مسیر رو بریم؟', 'کلکچال', 'دارآباد', TRUE),
        (5, 4, 'برای گشت عصر برنامه‌مون چی باشه؟', 'باغ دولت‌آباد', 'بازار خان', FALSE),
        (7, 2, 'برای دورهمی چه فیلمی ببینیم؟', 'کمدی', 'معمایی', TRUE),
        (9, 1, 'برای جلسهٔ اول کدوم کتاب رو بخونیم؟', 'سووشون', 'سمفونی مردگان', FALSE)
    ) AS p(group_slot, days_ago, question, first_choice, second_choice, closed) LOOP
        event_time := seeded_at - item.days_ago * interval '1 day';
        group_id_created := group_ids[item.group_slot];
        SELECT array_agg(m.id ORDER BY (m.user_id = g.created_by_user_id) DESC, m.id)
        INTO member_ids FROM groups g JOIN group_members m ON m.group_id = g.id WHERE g.id = group_id_created;
        resolved_time := CASE WHEN item.closed THEN event_time + interval '7 hours' END;
        INSERT INTO polls (group_id, created_by_member_id, question, visibility, status, closed_at, created_at, updated_at)
        VALUES (group_id_created, member_ids[1], item.question, 'PUBLIC',
                CASE WHEN item.closed THEN 'INACTIVE'::poll_status ELSE 'ACTIVE'::poll_status END,
                resolved_time, event_time, COALESCE(resolved_time, event_time))
        RETURNING id INTO record_id;
        WITH new_options AS (
            INSERT INTO poll_options (poll_id, title, created_at, updated_at) VALUES
                (record_id, item.first_choice, event_time, event_time),
                (record_id, item.second_choice, event_time, event_time) RETURNING id
        )
        SELECT array_agg(id ORDER BY id) INTO option_ids FROM new_options;
        INSERT INTO poll_votes (poll_id, member_id, option_id, created_at, updated_at)
        SELECT record_id, member_id, option_ids[CASE WHEN position % 3 = 0 THEN 2 ELSE 1 END],
               event_time + position * interval '40 minutes', event_time + position * interval '40 minutes'
        FROM unnest(member_ids[1:4]) WITH ORDINALITY AS m(member_id, position);
    END LOOP;

    FOR item IN SELECT * FROM (VALUES
        (4, 3, 'اولین توقف صبحانه کجا باشه؟', 'کنار چشمه', 'ابتدای مسیر'),
        (5, 2, 'برنامهٔ بعد از شام یزد چی باشه؟', 'قدم‌زدن در بافت قدیم', 'چای در اقامتگاه'),
        (7, 1, 'از کدوم پیتزا شروع کنیم؟', 'مخلوط', 'سبزیجات')
    ) AS d(group_slot, days_ago, title, first_choice, second_choice) LOOP
        event_time := seeded_at - item.days_ago * interval '1 day';
        group_id_created := group_ids[item.group_slot];
        SELECT m.id INTO owner_member_id FROM groups g JOIN group_members m ON m.group_id = g.id
        WHERE g.id = group_id_created AND m.user_id = g.created_by_user_id;
        candidates := jsonb_build_array(
            jsonb_build_object('type', 'TEXT', 'value', item.first_choice, 'weight', 50),
            jsonb_build_object('type', 'TEXT', 'value', item.second_choice, 'weight', 50));
        INSERT INTO lucky_draws (group_id, created_by_member_id, title, candidates, draw_type,
                                 status, result_index, completed_at, created_at, updated_at)
        VALUES (group_id_created, owner_member_id, item.title, candidates, 'EQUAL', 'COMPLETED',
                item.group_slot % 2, event_time + interval '25 minutes', event_time, event_time + interval '25 minutes');
    END LOOP;

    FOR item IN SELECT * FROM (VALUES
        (4, 3, 5, 9, 'برداشتن جعبهٔ کمک‌های اولیه', 'GROUP'),
        (4, 3, 10, NULL, 'کفش مناسب مسیر سنگی', 'PERSONAL'),
        (5, 2, 13, 12, 'گرفتن آدرس دقیق اقامتگاه', 'GROUP'),
        (5, 2, 11, NULL, 'هماهنگی ساعت رسیدن به ایستگاه', 'GROUP'),
        (7, 1, 17, 19, 'آوردن کابل اتصال لپ‌تاپ به تلویزیون', 'GROUP'),
        (8, 1, 20, 17, 'برداشتن زیرانداز برای کنار دریاچه', 'GROUP')
    ) AS c(group_slot, days_ago, creator, assignee, title, kind) LOOP
        event_time := seeded_at - item.days_ago * interval '1 day';
        group_id_created := group_ids[item.group_slot];
        INSERT INTO checklist_items (group_id, title, type, created_by_member_id, assigned_to_member_id, created_at, updated_at)
        SELECT group_id_created, item.title, item.kind::checklist_item_type, creator.id, assignee.id, event_time, event_time
        FROM group_members creator LEFT JOIN group_members assignee
            ON assignee.group_id = group_id_created AND assignee.user_id = user_ids[item.assignee]
        WHERE creator.group_id = group_id_created AND creator.user_id = user_ids[item.creator];
    END LOOP;

    -- Only reuse Ali's account when the existing presentation migration identifies it.
    SELECT w.user_id INTO demo_ali_id FROM wallet_transactions w JOIN users u ON u.id = w.user_id
    WHERE w.idempotency_key = 'dorato-presentation-demo-20261207-purchase-01' AND u.deleted_at IS NULL;

    FOR item IN SELECT * FROM (VALUES
        (5, 8, NULL, NULL, 'TECHNICAL', 'OTHER', 9, 'بعد از عوض کردن عکس پروفایل، بالای صفحه عکس جدید میاد ولی کنار اسمم هنوز عکس قبلیه.', 'نسخهٔ قدیمی عکس در بخشی از صفحه در حافظهٔ مرورگر می‌ماند. اصلاح شد و با تازه‌کردن صفحه عکس جدید نمایش داده می‌شود.'),
        (6, 4, 2, 1, 'USER', 'SPAM', 3, 'لطفاً پیام‌های تبلیغ کلاس عکاسی رو بررسی کنید. دو بار از آرش خواستیم لینک رو توی توضیحات نظرسنجی نذاره.', 'مورد ثبت‌شده بررسی شد و دربارهٔ تکرار لینک تبلیغاتی تذکر داده شد.'),
        (8, 3, 2, NULL, 'GROUP', 'OTHER', 27, 'توضیحات اکیپ یک لینک قدیمی برای ثبت‌نام داره که دیگه باز نمی‌شه و بعدش بچه‌ها گیج می‌شن.', 'لینک قدیمی با هماهنگی مالک اکیپ از توضیحات برداشته شد.'),
        (9, 2, NULL, NULL, 'TECHNICAL', 'OTHER', NULL, 'وقتی تاریخ رسید رو توی مرورگر گوشی تغییر می‌دم و می‌رم مرحلهٔ بعد، تاریخ دوباره برمی‌گرده روی امروز.', NULL),
        (10, 3, 4, NULL, 'GROUP', 'INAPPROPRIATE_CONTENT', 14, 'توضیحات اکیپ دیروز برای شوخی عوض شد و یک کلمهٔ نامناسب توش موند. لطفاً بررسی کنید.', 'توضیحات بررسی شد و متن مورد اشاره با هماهنگی مالک اصلاح شد.'),
        (11, 3, 5, 12, 'USER', 'PRIVACY_VIOLATION', 7, 'شمارهٔ تماس یکی از همراه‌ها بدون اجازه توی متن یکی از گزینه‌های نظرسنجی نوشته شده بود.', 'اطلاعات تماس از صفحه برداشته شد. نتیجهٔ بررسی در اختیار گزارش‌دهنده قرار گرفت.'),
        (12, 2, 6, NULL, 'GROUP', 'OTHER', NULL, 'برای هزینهٔ کارگاه یک توضیح قدیمی روی صفحه هست که با مبلغ جدید جور درنمیاد. لطفاً بررسی کنید.', NULL),
        (13, 1, 7, 14, 'USER', 'HARASSMENT', NULL, 'عنوان یکی از گزینه‌های رأی‌گیری چند بار با اسم من و عبارت توهین‌آمیز وارد شده. می‌شه بررسی کنید؟', NULL),
        (14, 9, NULL, NULL, 'TECHNICAL', 'OTHER', 5, 'با اینترنت ضعیف، بار اول عکس رسید آپلود نمی‌شه اما دکمهٔ ثبت هم تا بستن فرم غیرفعال می‌مونه.', 'رفتار فرم بازتولید شد. در نسخهٔ اصلاح‌شده بعد از خطای آپلود می‌توانید دوباره تلاش کنید.'),
        (15, 5, 6, 16, 'USER', 'OTHER', 18, 'توضیح سهم کارگاه با چیزی که حضوری توافق کردیم فرق داره. لطفاً راه ویرایش یا اصلاحش رو بگید.', 'برای اصلاح مبلغ، موضوع با ثبت‌کنندهٔ هزینه مطرح شد. تسویه فقط پس از تطبیق مبلغ انجام شود.'),
        (16, 4, 6, 17, 'USER', 'FRAUD', NULL, 'یک شمارهٔ کارت متفاوت برای هزینهٔ کارگاه فرستاده شده، ولی صاحب کارگاه می‌گه این شماره مال او نیست.', NULL),
        (17, 2, 8, NULL, 'GROUP', 'PRIVACY_VIOLATION', 6, 'نقطهٔ قرار در توضیحات به آدرس منزل یکی از بچه‌ها تغییر کرده. قرار نبود آدرس منزل داخل اکیپ بماند.', 'آدرس شخصی حذف و محل قرار با نام عمومی دریاچه جایگزین شد.'),
        (18, 1, NULL, NULL, 'TECHNICAL', 'OTHER', 4, 'روی آیفون بعد از برگشت از جزئیات یک هزینه، فیلتر «ثبت‌شده توسط من» می‌پره و لیست از اول باز می‌شه.', 'مورد به تیم فرانت منتقل شد و حفظ فیلتر هنگام برگشت در نسخهٔ بعدی بررسی می‌شود.'),
        (19, 1, 7, NULL, 'GROUP', 'SPAM', NULL, 'دو تا گزینهٔ تکراری با آدرس پیج فروشگاهی داخل نظرسنجی دورهمی اضافه شده. لطفاً بررسی کنید.', NULL),
        (20, 2, 8, 12, 'USER', 'OTHER', 11, 'اسم قرار توی بخش هزینه‌ها منتشر شده ولی لینک مسیر اشتباهه. توضیح درست رو از فرهاد گرفتم، می‌خوام نسخهٔ قبلی اصلاح شه.', 'گزارش بررسی شد و لینک صحیح را می‌توانید در توضیحات به‌روز اکیپ ببینید.'),
        (21, 0, 9, NULL, 'GROUP', 'OTHER', NULL, 'عنوان اکیپ نمایش داده می‌شه اما توضیح اینکه جلسهٔ اول کجا برگزار می‌شه روی موبایل نصفه است.', NULL),
        (NULL, 5, NULL, NULL, 'TECHNICAL', 'OTHER', 8, 'وقتی از نمودار بدهی برمی‌گردم، جای اسکرول صفحه عوض می‌شه و دوباره باید ردیف رسیدم رو پیدا کنم.', 'گزارش به تیم فرانت منتقل شد. جزئیات مورد ثبت شده است و رسید شما سر جایش باقی می‌ماند.'),
        (NULL, 1, NULL, NULL, 'TECHNICAL', 'OTHER', NULL, 'تاریخچهٔ کیف پول رو که باز می‌کنم و تب مصرف رو می‌زنم، با بستن پنجره و بازکردن دوباره فیلتر روی همه می‌ره.', NULL)
    ) AS r(reporter, days_ago, group_slot, target, report_type, reason, response_hours, description, response) LOOP
        account_id := COALESCE(user_ids[item.reporter], demo_ali_id);
        IF account_id IS NULL THEN
            CONTINUE;
        END IF;
        -- Spread timestamps and keep every response before the seed time.
        event_time := seeded_at - item.days_ago * interval '1 day' - (COALESCE(item.reporter, 1) % 7 + 4) * interval '1 hour';
        resolved_time := event_time + item.response_hours * interval '1 hour';
        INSERT INTO admin_reports (reporter_user_id, reported_user_id, reported_group_id, report_type, reason,
                                   description, status, response, resolved_at, created_at, updated_at)
        SELECT account_id, user_ids[item.target], group_ids[item.group_slot], item.report_type, item.reason::report_reason,
               item.description, CASE WHEN resolved_time IS NULL THEN 'PENDING' ELSE 'RESOLVED' END,
               item.response, resolved_time, event_time, COALESCE(resolved_time, event_time)
        WHERE NOT EXISTS (
            SELECT 1 FROM admin_reports existing
            WHERE existing.reporter_user_id = account_id AND existing.description = item.description
        );
    END LOOP;
END;
$demo$;
-- +goose StatementEnd

-- +goose Down
-- Keep presentation data on schema rollback, including any later replies or activity.
SELECT 1;
