-- +goose Up
-- +goose StatementBegin
DO $demo$
DECLARE
    group_id_seeded bigint;
    group_created_at timestamptz;
    member_ids bigint[];
    original_expense_ids bigint[];
    transaction_time timestamptz := CURRENT_TIMESTAMP;
    expense_time timestamptz;
    expense_id_created bigint;
    niloofar_payment bigint;
    mehdi_payment bigint;
    fixture record;
BEGIN
    -- Match the cohort and group from the original presentation seed.
    SELECT g.id, g.created_at INTO group_id_seeded, group_created_at
    FROM groups g
    JOIN wallet_transactions purchase ON purchase.user_id = g.created_by_user_id
    WHERE purchase.idempotency_key = 'dorato-presentation-demo-20261207-purchase-01'
      AND g.title = 'اکیپ سفر شمال ۱۴۰۵'
      AND g.created_at = purchase.created_at + interval '8 days 18 hours'
      AND g.status = 'ACTIVE' AND g.deleted_at IS NULL
    FOR UPDATE OF g;
    IF NOT FOUND THEN
        RETURN;
    END IF;

    SELECT array_agg(member.id ORDER BY entry.position) INTO member_ids
    FROM unnest(ARRAY[
        'ali_rezai@gmail.com', 'sara.mohammadi@dorato.test', 'reza.mousavi@dorato.test',
        'maryam.ahmadi@dorato.test', 'niloofar.ghasemi@dorato.test', 'mohammad.jafari@dorato.test',
        'hossein.karimi@dorato.test', 'negin.hosseini@dorato.test', 'kian.sadeghi@dorato.test',
        'yasaman.moradi@dorato.test', 'mehdi.fathi@dorato.test', 'parsa.nikpour@dorato.test',
        'mona.kazemi@dorato.test'
    ]) WITH ORDINALITY AS entry(email, position)
    LEFT JOIN users u ON u.email = entry.email AND u.deleted_at IS NULL
    LEFT JOIN group_members member ON member.group_id = group_id_seeded AND member.user_id = u.id
        AND member.status = 'ACTIVE' AND member.left_at IS NULL;

    -- Only replace the unchanged seed expenses. User-entered expenses are outside this set.
    SELECT array_agg(e.id) INTO original_expense_ids
    FROM (VALUES
        (3, 'بیعانهٔ اجارهٔ ویلای رامسر'),
        (4, 'پیش‌خرید مواد جوجه‌کباب'),
        (4, 'رزرو پارکینگ نزدیک ساحل'),
        (5, 'صبحانهٔ مسیر رفت'),
        (5, 'خرید کارت و وسایل بازی'),
        (6, 'بنزین ماشین دوم'),
        (6, 'آب و نوشیدنی بین‌راهی'),
        (7, 'ورودی ساحل و پارک خودرو'),
        (7, 'کلوچهٔ محلی برای عصرانه'),
        (7, 'ماست محلی و مخلفات شام'),
        (7, 'یخ و کیسهٔ فریزر'),
        (7, 'ادویه و آب‌لیمو'),
        (8, 'ناهار کنار دریا'),
        (8, 'مواد شوینده و دستمال ویلا'),
        (8, 'بنزین و عوارض ماشین اول'),
        (8, 'پارکینگ تله‌کابین'),
        (9, 'میوه و تنقلات بعد از شنا'),
        (9, 'زغال و هیزم شب دوم'),
        (9, 'کافهٔ رامسر'),
        (9, 'کرایهٔ قایق تفریحی'),
        (10, 'ماندهٔ اجارهٔ ویلا'),
        (10, 'عوارض مسیر رفت و برگشت'),
        (11, 'بنزین برای برگشت از رامسر'),
        (11, 'شیرینی و چای آخر سفر')
    ) AS original(day_offset, title)
    JOIN expenses e ON e.group_id = group_id_seeded AND e.title = original.title
        AND e.created_at = group_created_at + original.day_offset * interval '1 day' - interval '8 hours'
        AND e.updated_at = e.created_at AND e.deleted_at IS NULL;

    IF original_expense_ids IS NULL THEN
        RETURN;
    END IF;
    IF array_position(member_ids, NULL) IS NOT NULL OR cardinality(original_expense_ids) <> 24 OR EXISTS (
        SELECT 1 FROM attachments WHERE expense_id = ANY(original_expense_ids) AND deleted_at IS NULL
    ) THEN
        RAISE NOTICE 'Trip demo expenses left intact because the original fixture has changed';
        RETURN;
    END IF;

    IF (SELECT count(*) FROM settlements WHERE group_id = group_id_seeded AND deleted_at IS NULL) <> 11 OR EXISTS (
        SELECT 1 FROM settlements s
        WHERE s.group_id = group_id_seeded AND s.deleted_at IS NULL AND (
            s.status = 'CANCELED'
            OR s.updated_at <> s.created_at + CASE WHEN s.status = 'PENDING' THEN interval '0 minutes' ELSE interval '12 minutes' END
            OR NOT EXISTS (
                SELECT 1 FROM generate_series(1, 11) AS receipt(sequence)
                WHERE s.created_at = group_created_at + interval '12 days' - interval '8 hours' + receipt.sequence * interval '20 minutes'
            )
        )
    ) THEN
        RAISE NOTICE 'Trip demo expenses left intact because settlement activity has changed';
        RETURN;
    END IF;

    SELECT amount_toman INTO STRICT niloofar_payment FROM settlements
    WHERE group_id = group_id_seeded AND from_member_id = member_ids[5] AND to_member_id = member_ids[1]
      AND status = 'SUCCESS' AND deleted_at IS NULL;
    SELECT amount_toman INTO STRICT mehdi_payment FROM settlements
    WHERE group_id = group_id_seeded AND from_member_id = member_ids[11] AND to_member_id = member_ids[7]
      AND status = 'SUCCESS' AND deleted_at IS NULL;

    UPDATE expense_shares SET deleted_at = transaction_time, updated_at = transaction_time
    WHERE expense_id = ANY(original_expense_ids) AND deleted_at IS NULL;
    UPDATE expenses SET deleted_at = transaction_time, updated_at = transaction_time
    WHERE id = ANY(original_expense_ids);

    -- 12 shares owed on the villa. Six smaller purchases add 12 more, spread across different payers.
    FOR fixture IN SELECT * FROM (VALUES
        (3, 2, 'اجارهٔ ویلای رامسر', 'هزینهٔ سه شب اقامت که بین تمام اعضای سفر تقسیم شد.',
         ARRAY[1,2,3,4,5,6,7,8,9,10,11,12,13], array_fill(700000::bigint, ARRAY[13]), 'EQUAL'),
        (6, 1, 'صبحانه و خریدهای ویلا', 'نان محلی، پنیر، عسل و خرید صبحانهٔ سه نفر.',
         ARRAY[1,5,10], ARRAY[250000, niloofar_payment, 165000], 'EXACT'),
        (7, 4, 'پارکینگ ساحل و بنزین ماشین', 'سهم یک ماشین از پارکینگ و سوخت مسیر ساحل.',
         ARRAY[4,7,8], ARRAY[135000,100000,90000], 'EXACT'),
        (8, 3, 'ناهار چهار نفر کنار دریا', 'هر نفر به اندازهٔ سفارشش سهم دارد.',
         ARRAY[3,1,4,6], ARRAY[440000,510000,325000,610000], 'EXACT'),
        (9, 7, 'زغال و نوشیدنی شب دوم', 'خریدهای دورهمی کنار آتش برای سه نفر.',
         ARRAY[7,9,11], ARRAY[150000,85000,mehdi_payment], 'EXACT'),
        (10, 9, 'کلوچهٔ محلی برای عصرانه', 'سه بسته کلوچه از مغازهٔ کنار بازار.',
         ARRAY[9,12,13], ARRAY[85000,85000,85000], 'EQUAL'),
        (11, 8, 'ورودی پارکینگ بازار محلی', 'هزینهٔ پارکینگ برای ماشین مشترک نگار و پارسا.',
         ARRAY[8,12], ARRAY[65000,65000], 'EQUAL')
    ) AS e(day_offset, payer, title, description, people, amounts, split)
    LOOP
        expense_time := group_created_at + fixture.day_offset * interval '1 day' - interval '8 hours';
        INSERT INTO expenses (group_id, title, description, total_amount_toman, created_by_member_id,
                              split_type, occurred_at, created_at, updated_at)
        SELECT group_id_seeded, fixture.title, fixture.description, sum(share), member_ids[fixture.payer],
               fixture.split::expense_split_type, expense_time - interval '20 minutes', expense_time, expense_time
        FROM unnest(fixture.amounts) AS portion(share)
        RETURNING id INTO expense_id_created;

        INSERT INTO expense_shares (expense_id, group_id, member_id, share_amount_toman, split_value, created_at, updated_at)
        SELECT expense_id_created, group_id_seeded, member_ids[person], fixture.amounts[position],
               CASE WHEN fixture.split = 'EQUAL' THEN 1 ELSE fixture.amounts[position] END, expense_time, expense_time
        FROM unnest(fixture.people) WITH ORDINALITY AS entry(person, position);
    END LOOP;

    -- Never publish a fixture whose retained receipts are larger than the underlying debt.
    SELECT s.id, s.amount_toman, COALESCE(debt.amount, 0) AS underlying_debt INTO fixture
    FROM settlements s
    CROSS JOIN LATERAL (
        SELECT sum(share.share_amount_toman) AS amount
        FROM expense_shares share
        JOIN expenses e ON e.id = share.expense_id
        WHERE e.group_id = s.group_id AND e.deleted_at IS NULL AND share.deleted_at IS NULL
          AND e.created_by_member_id = s.to_member_id AND share.member_id = s.from_member_id
          AND e.created_at <= s.paid_at
    ) AS debt
    WHERE s.group_id = group_id_seeded AND s.deleted_at IS NULL AND s.amount_toman > COALESCE(debt.amount, 0)
    LIMIT 1;
    IF FOUND THEN
        RAISE EXCEPTION 'Presentation receipt % for % toman exceeds the underlying trip debt of % toman',
            fixture.id, fixture.amount_toman, fixture.underlying_debt;
    END IF;
END;
$demo$;
-- +goose StatementEnd

-- +goose Down
-- Do not restore prior demo charges after the updated amounts have been used.
SELECT 1;
