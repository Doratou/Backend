-- +goose Up
-- +goose StatementBegin
-- Presentation fixture. Run this migration on the database intended for the demo.
DO $demo$
DECLARE
    demo_day timestamptz := date_trunc('day', CURRENT_TIMESTAMP, 'Asia/Tehran');
    north_created timestamptz := demo_day - interval '13 days' + interval '18 hours';
    purchase_key CONSTANT text := 'dorato-presentation-demo-20261207-purchase-01';
    main_email CONSTANT text := 'ali_rezai@gmail.com';
    demo_emails CONSTANT text[] := ARRAY[
        main_email, 'sara.mohammadi@dorato.test', 'reza.mousavi@dorato.test', 'maryam.ahmadi@dorato.test',
        'niloofar.ghasemi@dorato.test', 'mohammad.jafari@dorato.test', 'hossein.karimi@dorato.test',
        'negin.hosseini@dorato.test', 'kian.sadeghi@dorato.test', 'yasaman.moradi@dorato.test',
        'mehdi.fathi@dorato.test', 'parsa.nikpour@dorato.test', 'mona.kazemi@dorato.test',
        'amir.naderi@dorato.test', 'parisa.nouri@dorato.test', 'shayan.rahimi@dorato.test',
        'nazanin.tavakoli@dorato.test', 'armin.abbasi@dorato.test', 'setareh.yousefi@dorato.test',
        'pooya.soltani@dorato.test', 'elaheh.rashidi@dorato.test', 'behzad.amini@dorato.test',
        'roya.akbari@dorato.test', 'ashkan.sharifi@dorato.test', 'hasti.farhadi@dorato.test',
        'farzad.khalili@dorato.test', 'ava.ebrahimi@dorato.test', 'ramin.jalali@dorato.test',
        'shima.naseri@dorato.test', 'navid.samani@dorato.test', 'taraneh.maleki@dorato.test',
        'sina.davari@dorato.test', 'bahar.keshavarz@dorato.test', 'iman.hakimi@dorato.test',
        'shirin.nabavi@dorato.test', 'milad.bahrami@dorato.test', 'mahsa.asadi@dorato.test'
    ];
    demo_names CONSTANT text[] := ARRAY[
        'علی رضایی', 'سارا محمدی', 'رضا موسوی', 'مریم احمدی', 'نیلوفر قاسمی',
        'محمد جعفری', 'حسین کریمی', 'نگار حسینی', 'کیان صادقی', 'یاسمن مرادی',
        'مهدی فتحی', 'پارسا نیک‌پور', 'مونا کاظمی', 'امیر نادری', 'پریسا نوری',
        'شایان رحیمی', 'نازنین توکلی', 'آرمین عباسی', 'ستاره یوسفی', 'پویا سلطانی',
        'الهه رشیدی', 'بهزاد امینی', 'رؤیا اکبری', 'اشکان شریفی', 'هستی فرهادی',
        'فرزاد خلیلی', 'آوا ابراهیمی', 'رامین جلالی', 'شیما ناصری', 'نوید سامانی',
        'ترانه ملکی', 'سینا داوری', 'بهار کشاورز', 'ایمان حکیمی', 'شیرین نبوی',
        'میلاد بهرامی', 'مهسا اسدی'
    ];
    -- Generated with pkg/hasher, with an independent bcrypt salt per demo account.
    demo_password_hashes CONSTANT text[] := ARRAY[
        '$2a$10$CdpOG6xTK00onZuHSZinJueArugS8WwbHu/IDlAerk6MvK7ZOxXka',
        '$2a$10$8YypQdgOjO7KbNd3IROcauCwPtz11QLUDYqx/Ior3dm5YyPIByA0.',
        '$2a$10$2xGU0jIHrPKJXGxoty5iuOZt7yVrqH3TzFR4B/7.hfFQSfDPmpCA6',
        '$2a$10$bL1xJNsM64IajVdmHE4SuOtpgGLA5V36AwxalLztSrvoDoVPu9hF.',
        '$2a$10$fKahseJQ.OY7OtGweV81n.HOdeQ892YEtTddxCZ5Hjs/wO6wBJI.K',
        '$2a$10$zvc4.ie8Tr81FAn3WNv8C.rUh3GU4K8/k7d3ELT5tvrfVKq..PgTq',
        '$2a$10$rZkIrlSmTPfKv8qNBHXFxOO5638FQ9Lg/6Apt.L47T5MLRwVIZq1e',
        '$2a$10$av7l0YugbJW0lPAp06NYbu6kfC5wrPfsRPxA4dkW9S3yhZc7XZuMG',
        '$2a$10$RwDf7nS2TJv/9ulDRpfTqOc4E5h845.0aIx9BQDBN.F67WbYDxjeS',
        '$2a$10$9SMZXXy5Vs8itD9Zuy5GN.tpDG89IV2yqAVzUgsxL72qEItMh8NPS',
        '$2a$10$1P0HrdGmXXbfbsuJJPfSTeFO8o6OdUcQHvl3imhSPNskrSpg0yo6q',
        '$2a$10$3OME0s2PosavYpuTt/fe.OzhDDKocaVtsj2Y2YoQjGPrpF4vrL1gK',
        '$2a$10$Wh2Ou4MDy353riviZC7esulUWqF6qFhPWx6nITbgcBwlg9px4pnnK',
        '$2a$10$/52XssWvbrVba.V6urmisOjIOyVWMyyJvL7MpoTtMhTnlb39BPEge',
        '$2a$10$IGCWmJv/1J6umJzs4ugy6OmWft4bLgTDeAyI4v08g7HmwqXOwaV7e',
        '$2a$10$p2cU4f1DdZKgcy0i5Z1FOuC.g/6EQWiUGVXRaMooTXqbvpIBgJhoq',
        '$2a$10$HwPlCz55ujzxzJH7TSLyKuuCkeToef/bN1MAI6AK755ugdwpRZnQ2',
        '$2a$10$miYsQlswnYzkIJ16xxPhhu4L4RUuIBhO5n9sZX6XfUPlm2oNvXRqa',
        '$2a$10$ZKxDR5NV2PeurAVm0HZkzOFJJPXZdE/qYVz6G5d0xOG7L6QRQlfMy',
        '$2a$10$LNh8KJErU5AkMc8ARvodp.RyUwMk/qKrLXUUd7dBUA5WjBLoHxjzW',
        '$2a$10$WxCeoVW9XmE/ordpcwhyZOxCQx1gL9.dyWhAXcysYZKPOIKEv2SkC',
        '$2a$10$bWONF4oUbFMvgsvV/Lio9uSu4Rd2zXMOV00sFrGhqytP50M6JEbJy',
        '$2a$10$sA50u4UWTPYvuWio/bQ/ceJazmYyePOII3n6x0XulO6vF3SBGtjHW',
        '$2a$10$M2ltltQdzAYzJjhpCWah9O54s4YrssFa13tPDyoOvZDRZ92WZhSXO',
        '$2a$10$21Lrbpd9pDB.pmivl.Jxte4iwEjwI3bLtheTcrKr1/SVoCe7IH/pi',
        '$2a$10$u3e7O6TWm0DG9bgA1RrfJ.84InpgMX943cRbNzLHEGSsajtQ9KKCm',
        '$2a$10$KX7i6JRjRlAaXse2jrymneV52xM1uNPm3xAqmytIvc3RP3j4Mpr1W',
        '$2a$10$L38uXa2p0my7qJerJihNQ.wGlJXTOUaew/kTwcsMmqOOuy6X./Fmq',
        '$2a$10$awZEdetrAqEnh/RjBsTZgeF.IrpnoRafLEUO6kTclxXAgIiySBUya',
        '$2a$10$V/gNifNpFbn1TcCB7x9GP.BvtfnQc3OWfxZefx39TkC.bbqo/Eb9q',
        '$2a$10$1.12E1ZXtOwqOus75zzQj.08SITlYqMIfwfYtY/Q7aVOPebRs70h.',
        '$2a$10$qnTItVmjZ8.J3ayWUwcFJu.4v0DFPAwvG3UEN9o49HyjOVgrH75I6',
        '$2a$10$jOihfPVWoFoBxPiiZhCq0.ToiAX34BOPCv8RXcqo/r7TVaWjx0XrG',
        '$2a$10$lR86GTfLuLerP8cCz8CUT.ZvRfNGRAaUlyN1IUDXlUdEjPDqNzvIu',
        '$2a$10$DJ.nTXcX4itrDMAxelDJpOXhNNZkYzm45o4wuFr0JyP1UU91HhL1y',
        '$2a$10$BlxOgsfi52pzZUpipikUGu5KDFATLxxWBrbPp8tN44QCWClWeKwLW',
        '$2a$10$3iG6ApSSdxbOVFlN.WwO7evn3IBPc7ENwhEt26123ZeyamskbvoXy'
    ];
    user_ids bigint[] := array_fill(NULL::bigint, ARRAY[cardinality(demo_emails)]);
    north_members bigint[] := array_fill(NULL::bigint, ARRAY[13]);
    raffle_options jsonb;
    raffle_index integer;
    ticket integer;
    group_id_created bigint;
    north_id bigint;
    row_id bigint;
    demo_user_id bigint;
    group_created timestamptz;
    event_time timestamptz;
    response_time timestamptz;
    request_time timestamptz;
    amount bigint;
    direct_debt bigint;
    sender_id bigint;
    recipient_id bigint;
    slot integer;
    member_position integer;
    conflict_email text;
    fixture record;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended(purchase_key, 0));

    -- The first wallet purchase identifies a completed, atomic seed on reruns.
    IF EXISTS (
        SELECT 1 FROM wallet_transactions transaction
        JOIN users account ON account.id = transaction.user_id
        WHERE transaction.idempotency_key = purchase_key AND transaction.type = 'PURCHASE'
          AND account.email = main_email
    ) THEN
        RETURN;
    END IF;

    SELECT email INTO conflict_email
    FROM users
    WHERE lower(email) = ANY(demo_emails)
    LIMIT 1;
    IF FOUND THEN
        RAISE EXCEPTION 'Cannot seed Dorato presentation data. Email already belongs to an existing account: %', conflict_email;
    END IF;

    FOR slot IN 1..cardinality(demo_emails) LOOP
        event_time := demo_day - interval '100 days' + slot * interval '20 hours';
        INSERT INTO users (name, email, password_hash, friend_code, is_email_verified, created_at, updated_at)
        VALUES (demo_names[slot], demo_emails[slot], demo_password_hashes[slot],
                generate_short_user_friend_code(), slot <> 1, event_time, event_time)
        RETURNING id INTO demo_user_id;
        user_ids[slot] := demo_user_id;
    END LOOP;

    -- Slots 2–23 are friends, 24–30 are outgoing requests, and 31–37 are incoming.
    FOR slot IN 2..cardinality(user_ids) LOOP
        IF slot <= 23 THEN
            request_time := demo_day - interval '58 days' + slot * interval '1 day';
            response_time := request_time + ((slot * 7) % 46 + 2) * interval '1 hour';
            sender_id := CASE WHEN slot % 2 = 0 THEN user_ids[1] ELSE user_ids[slot] END;
            recipient_id := CASE WHEN slot % 2 = 0 THEN user_ids[slot] ELSE user_ids[1] END;
        ELSE
            request_time := demo_day - (38 - slot) * interval '10 hours' - interval '5 hours';
            response_time := NULL;
            sender_id := CASE WHEN slot <= 30 THEN user_ids[1] ELSE user_ids[slot] END;
            recipient_id := CASE WHEN slot <= 30 THEN user_ids[slot] ELSE user_ids[1] END;
        END IF;
        INSERT INTO friendships (requester_user_id, receiver_user_id, status, requested_at, responded_at, created_at, updated_at)
        VALUES (sender_id, recipient_id,
                CASE WHEN slot <= 23 THEN 'ACCEPTED'::friendship_status ELSE 'PENDING'::friendship_status END,
                request_time, response_time, request_time, COALESCE(response_time, request_time));
    END LOOP;

    FOR fixture IN SELECT * FROM (VALUES
        ('اکیپ سفر شمال ۱۴۰۵', 'سه شب رامسر؛ برنامهٔ ماشین‌ها، خریدهای ویلا و حساب سفر رو اینجا جمع کنیم.', 13, ARRAY[1,2,3,4,5,6,7,8,9,10,11,12,13]),
        ('تیم پروژهٔ دانشگاه', 'تقسیم کار ارائه و هماهنگی برای تحویل پروژهٔ آخر ترم.', 26, ARRAY[1,4,6,9,14,16,19,21]),
        ('دورهمی آخر هفته', 'هماهنگی شام، بازی و قرارهای جمعه شب.', 18, ARRAY[1,2,4,7,8,10,15,17,20]),
        ('تولد سارا', 'جای جشن و خرید کیک و هدیه رو اینجا هماهنگ کنیم.', 8, ARRAY[1,2,5,8,10,13,15,21,23]),
        ('سفر کویر', 'هماهنگی وسیله‌ها، کمپ و مسیر شب‌مانی توی مرنجاب.', 22, ARRAY[1,3,5,7,9,11,12,16,22]),
        ('فوتسال پنجشنبه‌ها', 'هماهنگی رزرو سالن و نفرات برای بازی هفتگی.', 31, ARRAY[1,3,6,7,11,12,14,18,19])
    ) AS g(title, description, days_old, people) LOOP
        group_created := demo_day - fixture.days_old * interval '1 day' + interval '18 hours';
        INSERT INTO groups (title, description, created_by_user_id, created_at, updated_at)
        VALUES (fixture.title, fixture.description, user_ids[1], group_created, group_created)
        RETURNING id INTO group_id_created;

        member_position := 0;
        FOREACH slot IN ARRAY fixture.people LOOP
            member_position := member_position + 1;
            event_time := group_created + CASE WHEN slot = 1 THEN interval '0 hours'
                ELSE interval '3 hours' + (member_position - 2) * interval '4 hours' END;
            INSERT INTO group_members (group_id, user_id, joined_at)
            VALUES (group_id_created, user_ids[slot], event_time)
            RETURNING id INTO row_id;
            IF fixture.days_old = 13 THEN
                north_id := group_id_created;
                north_members[slot] := row_id;
                IF slot <> 1 THEN
                    INSERT INTO group_member_invites (group_id, sender_user_id, recipient_user_id, status, created_at, responded_at)
                    VALUES (north_id, user_ids[1], user_ids[slot], 'ACCEPTED', event_time - interval '75 minutes', event_time);
                END IF;
            END IF;
        END LOOP;
    END LOOP;

    -- Each element in ballots corresponds to one member's selected option ordinals.
    FOR fixture IN SELECT * FROM (VALUES
        (3, 1, 'برای سفر با ماشین بریم یا قطار؟', 'PUBLIC', false, true,
         ARRAY['ماشین‌های خودمون','قطار تا رشت','مینی‌بوس دربست'], ARRAY['1','1','1','2','1','1',NULL,'2','1','3','1',NULL,'2']),
        (4, 2, 'کدوم ویلا رو رزرو کنیم؟', 'PRIVATE', false, true,
         ARRAY['ویلای رامسر نزدیک ساحل','کلبهٔ جنگلی جواهرده','خانهٔ محلی تنکابن'], ARRAY['1','1','1','3','2',NULL,'1','1','2','1',NULL,'3','1']),
        (5, 4, 'برای صبحانه چه چیزهایی بخریم؟', 'PUBLIC', true, true,
         ARRAY['نان محلی و پنیر','تخم‌مرغ','عسل و کره','گردو و خرما'], ARRAY['1,2','1,3','2','1,3,4','1,4',NULL,'2,4','1','2,3','1,3',NULL,'1,2','3']),
        (6, 3, 'جمعه ساعت چند راه بیفتیم؟', 'PUBLIC', false, true,
         ARRAY['۵:۳۰ صبح','۶:۳۰ صبح','بعد از ۸ صبح'], ARRAY['2','2','1','2',NULL,'1','2','3','2','2','1','2',NULL]),
        (7, 5, 'شب اول برای شام چی درست کنیم؟', 'PRIVATE', true, true,
         ARRAY['جوجه روی زغال','میرزاقاسمی','ماهی کبابی','غذای سبک آماده'], ARRAY['1,2',NULL,'1,3','2','1,2','1','1,3','2,4',NULL,'1,2','1,3','3','2']),
        (10, 8, 'برای آخرین روز کجا بریم؟', 'PUBLIC', true, false,
         ARRAY['تله‌کابین رامسر','پیاده‌روی ساحلی','بازار محلی','آبشار سیاسرت'], ARRAY['2,3','1,2',NULL,'2,3','2',NULL,'4','1,2','1',NULL,'2,4',NULL,'3']),
        (11, 6, 'عکس دسته‌جمعی سفر رو کجا بگیریم؟', 'PRIVATE', false, false,
         ARRAY['اسکله وقت غروب','حیاط ویلا','کنار تابلوی رامسر'], ARRAY['1','1',NULL,'2','1',NULL,'3',NULL,'1',NULL,'1',NULL,'2'])
    ) AS p(day_offset, creator, question, visibility, multiple, closed, options, ballots) LOOP
        event_time := north_created + fixture.day_offset * interval '1 day' - interval '6 hours';
        response_time := CASE WHEN fixture.closed THEN event_time + interval '1 day' END;
        INSERT INTO polls (group_id, created_by_member_id, question, visibility, allow_multiple_choices,
                           status, closed_at, created_at, updated_at)
        VALUES (north_id, north_members[fixture.creator], fixture.question, fixture.visibility::poll_visibility,
                fixture.multiple, CASE WHEN fixture.closed THEN 'INACTIVE'::poll_status ELSE 'ACTIVE'::poll_status END,
                response_time, event_time, COALESCE(response_time, event_time))
        RETURNING id INTO row_id;

        WITH new_options AS (
            INSERT INTO poll_options (poll_id, title, created_at, updated_at)
            SELECT row_id, title, event_time, event_time
            FROM unnest(fixture.options) WITH ORDINALITY AS opt(title, position) ORDER BY position
            RETURNING id, title
        )
        INSERT INTO poll_votes (poll_id, member_id, option_id, created_at, updated_at)
        SELECT row_id, north_members[ballot.member_slot], opt.id,
               event_time + ballot.member_slot * interval '32 minutes',
               event_time + ballot.member_slot * interval '32 minutes'
        FROM unnest(fixture.ballots) WITH ORDINALITY AS ballot(choices, member_slot)
        CROSS JOIN LATERAL unnest(string_to_array(ballot.choices, ',')) AS selected(choice)
        JOIN new_options opt ON opt.title = fixture.options[selected.choice::integer];
    END LOOP;

    -- Numbered candidates reference users. String candidates are free-form options.
    FOR fixture IN SELECT * FROM (VALUES
        (5, 2, 'صبحانه رو چه کسی از نانوایی بگیره؟', 'EQUAL', true, '[1, 3, 7, 10]'::jsonb, NULL::integer[]),
        (6, 7, 'بازی شب اول رو قرعه بزنیم', 'WEIGHTED', true, '["پانتومیم", "مافیا", "اسم‌فامیل"]'::jsonb, ARRAY[4500,3500,2000]),
        (7, 4, 'چه کسی مسئول خرید یخ و نوشیدنی باشه؟', 'EQUAL', true, '[4, 5, 8, 11, 12]'::jsonb, NULL),
        (8, 3, 'مسیر برگشت رو چه کسی رانندگی کنه؟', 'WEIGHTED', true, '[1, 3, 6, 7]'::jsonb, ARRAY[2000,3500,3000,1500]),
        (9, 9, 'برای بعد از شام چه برنامه‌ای بگذاریم؟', 'EQUAL', true, '[9, "پیاده‌روی کنار ساحل", 10, "بازی گروهی در ویلا"]'::jsonb, NULL),
        (10, 5, 'چه کسی ظرف‌ها رو جمع کنه؟', 'WEIGHTED', true, '[5, 8, 11, 13]'::jsonb, ARRAY[2500,3500,2000,2000]),
        (12, 1, 'آخر سفر چه کسی عکس گروهی رو بگیره؟', 'WEIGHTED', false, '[8, 9, 12, "از صاحب ویلا کمک بگیریم"]'::jsonb, ARRAY[3500,3000,2500,1000])
    ) AS d(day_offset, creator, title, mode, completed, options, weights) LOOP
        event_time := north_created + fixture.day_offset * interval '1 day' - interval '4 hours';
        response_time := CASE WHEN fixture.completed THEN event_time + interval '2 hours' END;
        SELECT jsonb_agg(jsonb_build_object(
            'type', CASE jsonb_typeof(value) WHEN 'number' THEN 'USER' ELSE 'TEXT' END,
            'value', CASE jsonb_typeof(value) WHEN 'number' THEN to_jsonb(user_ids[(value #>> '{}')::integer]) ELSE value END,
            'weight', (CASE WHEN fixture.mode = 'WEIGHTED' THEN fixture.weights[position]
                            ELSE 10000 / jsonb_array_length(fixture.options) +
                                CASE WHEN position <= 10000 % jsonb_array_length(fixture.options) THEN 1 ELSE 0 END
                       END / 100.0)::numeric(5,2)
        ) ORDER BY position)
        INTO raffle_options FROM jsonb_array_elements(fixture.options) WITH ORDINALITY AS option(value, position);

        raffle_index := NULL;
        IF fixture.completed AND fixture.mode = 'EQUAL' THEN
            raffle_index := floor(random() * jsonb_array_length(raffle_options))::integer;
        ELSIF fixture.completed THEN
            ticket := floor(random() * 10000)::integer;
            SELECT position - 1 INTO raffle_index
            FROM (SELECT position, sum(weight) OVER (ORDER BY position) AS upper_bound
                  FROM unnest(fixture.weights) WITH ORDINALITY AS w(weight, position)) AS bands
            WHERE upper_bound > ticket ORDER BY position LIMIT 1;
        END IF;
        INSERT INTO lucky_draws (group_id, created_by_member_id, title, candidates, draw_type,
                                 status, result_index, completed_at, created_at, updated_at)
        VALUES (north_id, north_members[fixture.creator], fixture.title, raffle_options, fixture.mode::lucky_draw_type,
                CASE WHEN fixture.completed THEN 'COMPLETED'::lucky_draw_status ELSE 'DRAFT'::lucky_draw_status END,
                raffle_index, response_time, event_time, COALESCE(response_time, event_time));
    END LOOP;

    FOR fixture IN SELECT * FROM (VALUES
        (3, 'رزرو ویلای رامسر و گرفتن شمارهٔ میزبان', 1, 2, false, NULL::integer[]),
        (3, 'هماهنگی ماشین‌ها و محل سوار شدن', 3, 3, false, NULL),
        (4, 'خرید نان محلی، پنیر و عسل برای صبحانه', 2, 1, false, NULL),
        (4, 'تهیهٔ تنقلات و میوه برای مسیر', 5, 5, false, NULL),
        (4, 'برداشتن اسپیکر و کابل شارژش', 9, 9, false, NULL),
        (5, 'خرید گوشت و مواد جوجه‌کباب', 4, 3, false, NULL),
        (5, 'آماده‌کردن جعبهٔ کمک‌های اولیه', 13, 4, false, NULL),
        (5, 'هماهنگی ساعت حرکت و فرستادن لوکیشن', 6, 6, false, NULL),
        (6, 'خرید آب معدنی برای ماشین‌ها', 7, 7, false, NULL),
        (6, 'برداشتن کارت بازی و توپ والیبال', 10, 5, false, NULL),
        (7, 'گرفتن زغال و سیخ کباب', 11, 11, false, NULL),
        (8, 'کپی گرفتن از آدرس ویلا و مسیر آفلاین', 8, 1, false, NULL),
        (8, 'آوردن یخدان کوچک', 12, 12, false, NULL),
        (10, 'خرید یخ برای مسیر برگشت', 11, NULL, false, NULL),
        (10, 'خبر گرفتن از ساعت تحویل ویلا', 2, NULL, false, NULL),
        (11, 'جداکردن وسایل بازی برای ماشین دوم', 9, NULL, false, NULL),
        (11, 'پیداکردن جای مناسب برای عکس دسته‌جمعی', 10, NULL, false, NULL),
        (12, 'جمع‌آوری بطری‌ها و کیسه‌های زباله', 4, NULL, false, NULL),
        (5, 'لباس گرم و بادگیر', 2, NULL, true, ARRAY[1,2,5,8]),
        (5, 'مسواک و حوله', 4, NULL, true, ARRAY[2,4,7,9,13]),
        (6, 'شارژر موبایل و پاوربانک', 1, NULL, true, ARRAY[1,3,4,6,11]),
        (6, 'کارت شناسایی و داروهای شخصی', 13, NULL, true, ARRAY[2,5,13]),
        (9, 'دمپایی و ضدآفتاب', 8, NULL, true, ARRAY[1,8,10,12])
    ) AS c(day_offset, title, creator, assignee, personal, completed_by) LOOP
        event_time := north_created + fixture.day_offset * interval '1 day' - interval '5 hours';
        INSERT INTO checklist_items (group_id, title, type, created_by_member_id, assigned_to_member_id, created_at, updated_at)
        VALUES (north_id, fixture.title, CASE WHEN fixture.personal THEN 'PERSONAL'::checklist_item_type ELSE 'GROUP'::checklist_item_type END,
                north_members[fixture.creator], north_members[fixture.assignee], event_time,
                CASE WHEN fixture.assignee IS NULL THEN event_time ELSE event_time + interval '90 minutes' END)
        RETURNING id INTO row_id;
        INSERT INTO checklist_personal_completions (item_id, member_id)
        SELECT row_id, north_members[who] FROM unnest(fixture.completed_by) AS completed(who);
    END LOOP;

    -- Toman shares are rounded by largest remainder, with the member ID breaking ties.
    FOR fixture IN SELECT * FROM (VALUES
        (3, 2, 'بیعانهٔ اجارهٔ ویلای رامسر', 'رزرو سه شب برای تمام اعضای سفر.', 6500000, 'EQUAL', ARRAY[1,2,3,4,5,6,7,8,9,10,11,12,13], NULL::integer[]),
        (4, 3, 'پیش‌خرید مواد جوجه‌کباب', 'خرید مرغ و ادویه از قصابی محله.', 2480000, 'EQUAL', ARRAY[3,4,1,5,6,7,8,9,10,11,12,13], NULL),
        (4, 4, 'رزرو پارکینگ نزدیک ساحل', 'برای ماشین‌هایی که شب اول می‌رسند.', 440000, 'EQUAL', ARRAY[4,1,5,8], NULL),
        (5, 1, 'صبحانهٔ مسیر رفت', 'نان و پنیر، گردو و فلاسک چای.', 560005, 'EQUAL', ARRAY[1,5,6,7,9,10,12], NULL),
        (5, 5, 'خرید کارت و وسایل بازی', 'کارت بازی، توپ و پمپ برای حیاط ویلا.', 510000, 'EQUAL', ARRAY[5,6,7,8,11,13], NULL),
        (6, 6, 'بنزین ماشین دوم', 'باک قبل از حرکت از تهران پر شد.', 780000, 'WEIGHTED', ARRAY[6,7,8,9,10,12], ARRAY[2,1,1,1,1,1]),
        (6, 7, 'آب و نوشیدنی بین‌راهی', 'چند بسته آب و دو بسته آبمیوه.', 360000, 'EQUAL', ARRAY[7,9,10,11,12], NULL),
        (7, 8, 'ورودی ساحل و پارک خودرو', 'ماشین سوم و بچه‌هایی که زودتر رسیدند.', 380000, 'EXACT', ARRAY[8,9,10,12], ARRAY[140000,80000,80000,80000]),
        (7, 9, 'کلوچهٔ محلی برای عصرانه', 'دو جعبه کلوچه برای جمع داخل ویلا.', 425000, 'EQUAL', ARRAY[9,10,11,12,13], NULL),
        (7, 10, 'ماست محلی و مخلفات شام', 'خرید عصر از لبنیاتی کنار ویلا.', 280000, 'EQUAL', ARRAY[10,11,12,13], NULL),
        (7, 11, 'یخ و کیسهٔ فریزر', 'برای ظرف میوه و نوشیدنی‌های ماشین سوم.', 150000, 'EQUAL', ARRAY[11,12,13], NULL),
        (7, 12, 'ادویه و آب‌لیمو', 'برای آماده‌کردن شام شب اول.', 120000, 'EQUAL', ARRAY[12,13], NULL),
        (8, 3, 'ناهار کنار دریا', 'هزینهٔ غذا بر اساس اندازهٔ سفارش هر نفر تقسیم شد.', 4800000, 'WEIGHTED', ARRAY[3,4,1,5,6,7,8,9,10,11,12,13], ARRAY[2,1,2,1,2,1,1,1,1,1,1,1]),
        (8, 1, 'مواد شوینده و دستمال ویلا', 'خرید سریع از فروشگاه کنار جاده.', 315000, 'EQUAL', ARRAY[1,6,7,8,11,13], NULL),
        (8, 2, 'بنزین و عوارض ماشین اول', 'سهم‌ها با توجه به مسیر سوارشدن تعیین شد.', 640000, 'PERCENTAGE', ARRAY[2,1,3,7,11,12], ARRAY[2500,2000,1500,1500,1500,1000]),
        (8, 4, 'پارکینگ تله‌کابین', 'هزینهٔ یک ماشین و ورودی مجموعه.', 520000, 'EQUAL', ARRAY[4,1,5,7,10,12], NULL),
        (9, 1, 'میوه و تنقلات بعد از شنا', 'هندوانه، تخمه و آبمیوه بعد از ساحل.', 525000, 'EQUAL', ARRAY[1,5,8,9,10,13], NULL),
        (9, 7, 'زغال و هیزم شب دوم', 'زغال برای کباب و هیزم آتشدان ویلا.', 430000, 'EQUAL', ARRAY[7,8,9,10,11,12,13], NULL),
        (9, 5, 'کافهٔ رامسر', 'سهم هر نفر طبق سفارش خودش ثبت شد.', 1170000, 'EXACT', ARRAY[5,6,8,9,10,12], ARRAY[240000,180000,210000,160000,200000,180000]),
        (9, 3, 'کرایهٔ قایق تفریحی', 'هزینه فقط بین کسانی تقسیم شد که سوار شدند.', 1980000, 'EQUAL', ARRAY[3,5,9,11,13], NULL),
        (10, 2, 'ماندهٔ اجارهٔ ویلا', 'تسویهٔ سهم اقامت با میزبان پیش از تحویل.', 9100000, 'EQUAL', ARRAY[1,2,3,4,5,6,7,8,9,10,11,12,13], NULL),
        (10, 6, 'عوارض مسیر رفت و برگشت', 'پرداخت عوارض الکترونیکی ماشین دوم.', 248000, 'EQUAL', ARRAY[6,7,8,10,11,12], NULL),
        (11, 4, 'بنزین برای برگشت از رامسر', 'پرکردن باک قبل از برگشت به تهران.', 695000, 'PERCENTAGE', ARRAY[4,1,5,6,10,13], ARRAY[2500,1500,1500,1500,1500,1500]),
        (11, 1, 'شیرینی و چای آخر سفر', 'خرید مشترک برای توقف آخر توی مسیر.', 475000, 'EQUAL', ARRAY[1,5,7,8,9,10,11,12,13], NULL)
    ) AS e(day_offset, payer, title, description, total, split_type, people, split_values) LOOP
        event_time := north_created + fixture.day_offset * interval '1 day' - interval '8 hours';
        INSERT INTO expenses (group_id, title, description, total_amount_toman, created_by_member_id, split_type,
                              occurred_at, created_at, updated_at)
        VALUES (north_id, fixture.title, fixture.description, fixture.total, north_members[fixture.payer],
                fixture.split_type::expense_split_type, event_time - interval '20 minutes', event_time, event_time)
        RETURNING id INTO row_id;

        WITH inputs AS (
            SELECT north_members[who] AS member_id,
                   COALESCE(fixture.split_values[position], 1)::bigint AS split_value
            FROM unnest(fixture.people) WITH ORDINALITY AS member(who, position)
        ), shares AS (
            SELECT *, fixture.total::bigint * split_value AS numerator, sum(split_value) OVER ()::bigint AS denominator FROM inputs
        ), portions AS (
            SELECT *, CASE WHEN fixture.split_type = 'EXACT' THEN split_value ELSE numerator / denominator END AS base_amount
            FROM shares
        )
        INSERT INTO expense_shares (expense_id, group_id, member_id, share_amount_toman, split_value, created_at, updated_at)
        SELECT row_id, north_id, member_id,
               base_amount + CASE WHEN row_number() OVER (ORDER BY numerator % denominator DESC, member_id)
                                      <= fixture.total - sum(base_amount) OVER () THEN 1 ELSE 0 END,
               split_value, event_time, event_time
        FROM portions;
    END LOOP;

    -- These expenses have acyclic net obligations. Each confirmed receipt reduces a
    -- direct outstanding edge, so the app's ledger records one posting per payment.
    FOR fixture IN SELECT * FROM (VALUES
        (1, 1, 2, 40, 'SUCCESS', 'بخشی از سهم اجارهٔ ویلا رو کارت‌به‌کارت کردم.'),
        (2, 5, 1, 100, 'SUCCESS', 'سهم خریدهایی که علی برای جمع کرده بود، کامل تسویه شد.'),
        (3, 6, 3, 65, 'SUCCESS', 'بخشی از سهم ناهار و جوجه رو واریز کردم.'),
        (4, 8, 4, 45, 'SUCCESS', 'سهم پارکینگ رو فرستادم؛ بقیه بعد از برگشت.'),
        (5, 9, 2, 20, 'SUCCESS', 'قسط اول سهم اقامت.'),
        (6, 11, 7, 100, 'SUCCESS', 'سهم خرید زغال و نوشیدنی کامل پرداخت شد.'),
        (7, 1, 3, 55, 'PENDING', 'بخشی از سهم ناهار و خرید شام رو واریز کردم.'),
        (8, 10, 1, 60, 'PENDING', 'سهم صبحانه و عصرانه رو کارت‌به‌کارت کردم.'),
        (9, 7, 4, 65, 'PENDING', 'بخشی از سهم پارکینگ تله‌کابین.'),
        (10, 13, 9, 100, 'REJECT', 'واریز بابت کلوچهٔ عصرانه؛ هنوز در حساب گیرنده ننشسته بود.'),
        (11, 12, 2, 25, 'REJECT', 'رسید بابت بخشی از اجاره؛ مبلغ واریز با رسید مطابقت نداشت.')
    ) AS s(sequence, payer, recipient, percent, outcome, note) ORDER BY sequence LOOP
        sender_id := north_members[fixture.payer];
        recipient_id := north_members[fixture.recipient];
        SELECT COALESCE(sum(sh.share_amount_toman), 0)::bigint INTO direct_debt
        FROM expense_shares sh JOIN expenses expense ON expense.id = sh.expense_id
        WHERE sh.group_id = north_id AND sh.member_id = sender_id AND expense.created_by_member_id = recipient_id;
        IF direct_debt <= 0 THEN
            RAISE EXCEPTION 'Presentation receipt % lacks a matching expense share', fixture.sequence;
        END IF;
        amount := greatest(1, direct_debt * fixture.percent / 100);
        event_time := north_created + interval '12 days' - interval '8 hours' + fixture.sequence * interval '20 minutes';
        response_time := CASE WHEN fixture.outcome <> 'PENDING' THEN event_time + interval '12 minutes' END;
        INSERT INTO settlements (group_id, from_member_id, to_member_id, amount_toman, status, note,
                                 paid_at, created_at, updated_at, confirmed_at, rejected_at, balance_legs)
        VALUES (north_id, sender_id, recipient_id, amount, fixture.outcome::settlement_status, fixture.note,
                event_time - interval '3 minutes', event_time, COALESCE(response_time, event_time),
                CASE WHEN fixture.outcome = 'SUCCESS' THEN response_time END,
                CASE WHEN fixture.outcome = 'REJECT' THEN response_time END,
                CASE WHEN fixture.outcome = 'SUCCESS' THEN jsonb_build_array(jsonb_build_object(
                    'from_member_id', sender_id, 'to_member_id', recipient_id, 'amount_toman', amount)) END);
    END LOOP;

    -- Mock purchases keep the account wallet and the transaction history in sync.
    INSERT INTO wallet_transactions (user_id, type, status, description, token_amount, balance_after,
                                     amount_toman, base_unit_price_toman, discount_percent, package_id,
                                     idempotency_key, created_at)
    VALUES (user_ids[1], 'PURCHASE', 'SUCCEEDED', 'خرید بستهٔ ۱۰ توکنی', 10, 10, 50000, 5000, 0, 'TOKEN_10',
            purchase_key, demo_day - interval '21 days'),
           (user_ids[1], 'PURCHASE', 'FAILED', 'خرید ناموفق بستهٔ ۲۵ توکنی', 25, 10, 115000, 5000, 8, 'TOKEN_25',
            'dorato-presentation-demo-20261207-purchase-02', demo_day - interval '9 days'),
           (user_ids[1], 'PURCHASE', 'SUCCEEDED', 'خرید بستهٔ ۵۰ توکنی', 50, 60, 220000, 5000, 12, 'TOKEN_50',
            'dorato-presentation-demo-20261207-purchase-03', demo_day - interval '4 days');
    UPDATE users SET wallet = 60, updated_at = demo_day - interval '4 days' WHERE id = user_ids[1];
END;
$demo$;
-- +goose StatementEnd

-- +goose Down
-- Accounts and groups may have real user activity after seeding. Keep their data.
SELECT 1;
