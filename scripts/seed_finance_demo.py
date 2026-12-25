"""Load test expenses and settlements through the local Doratou API."""

import argparse
import getpass
import json
import os
from http.client import HTTPConnection


GROUP = "سفر شمال تابستان ۱۴۰۳"
ACCOUNTS = {
    "alice": "owner@test.com",
    "bob": "member@test.com",
    "sara": "sara@test.com",
    "reza": "reza@test.com",
}


def request(connection, method, path, token=None, body=None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    payload = json.dumps(body).encode() if body is not None else None
    connection.request(method, "/api/v1" + path, body=payload, headers=headers)
    response = connection.getresponse()
    content = response.read()
    try:
        envelope = json.loads(content)
    except ValueError:
        envelope = {}
    if not 200 <= response.status < 300 or not envelope.get("success"):
        code = envelope.get("code", "invalid response")
        raise ValueError(f"{method} {path}: HTTP {response.status} ({code})")
    return envelope["data"]


def list_all(connection, path, token):
    items = []
    separator = "&" if "?" in path else "?"
    page = 1
    while True:
        result = request(connection, "GET", f"{path}{separator}page={page}&limit=100", token)
        items.extend(result["items"])
        if len(items) >= result["pagination"]["total"]:
            return items
        if not result["items"]:
            raise ValueError(f"Unexpected empty page for {path}")
        page += 1


def expenses_for(active, members):
    alice, bob, sara, reza = (members[name] for name in ACCOUNTS)
    fellow_travelers = sorted(set(active) - set(members.values()))
    all_equal = dict.fromkeys(active)
    four_equal = dict.fromkeys((alice, bob, sara, reza))
    exact_lunch = dict(zip(
        [alice, bob, sara, reza, *fellow_travelers],
        [350_000, 385_000, 340_000, 420_000, 275_000, 275_000],
    ))
    exact_cafe = dict(zip(
        [alice, bob, sara, reza, fellow_travelers[0]],
        [130_000, 155_000, 145_000, 160_000, 125_000],
    ))
    weights = dict.fromkeys(active, 1)
    weights[reza] = 2
    return [
        ("alice", "اجاره ویلا برای دو شب", "ویلای شش‌نفره در رامسر برای پنجشنبه و جمعه",
         6_900_000, "EQUAL", all_equal, "22T12:30"),
        ("reza", "بنزین و عوارض رفت", "سهم رضا دو برابر است چون دنگ مسیر یکی از بچه‌ها را هم حساب کرد",
         1_180_000, "WEIGHTED", weights, "22T09:00"),
        ("bob", "خرید صبحانه و اقلام ویلا", "پنیر، تخم‌مرغ، میوه و آب معدنی از بازار رامسر",
         1_560_000, "EQUAL", all_equal, "22T18:10"),
        ("sara", "ناهار ماهی کنار ساحل", "سهم هر نفر طبق سفارش خودش ثبت شده",
         2_045_000, "EXACT", exact_lunch, "23T14:15"),
        ("reza", "قایق‌سواری عصر جمعه", "فقط آلیس، باب، سارا و رضا سوار قایق شدند",
         1_200_000, "PERCENTAGE", dict.fromkeys(four_equal, 25), "23T17:30"),
        ("alice", "نان تازه و صبحانه شنبه", "سنگک، خامه و عسل برای صبحانه آخر سفر",
         570_000, "EQUAL", all_equal, "24T08:20"),
        ("bob", "چای و کیک در مسیر برگشت", "پنج سفارش جدا در کافه نزدیک جواهرده",
         715_000, "EXACT", exact_cafe, "24T15:40"),
        ("sara", "عوارض و پارکینگ مسیر برگشت", "تقسیم بین چهار سرنشین ماشین سارا",
         360_000, "EQUAL", four_equal, "24T19:10"),
    ]


def seed_expenses(connection, path, tokens, active, members):
    existing = list_all(connection, path, tokens["alice"])
    expense_ids = []
    for payer, title, description, amount, split, shares, when in expenses_for(active, members):
        record = next((row for row in existing if (
            row["title"] == title and row.get("description") == description
            and row["paid_by_member_id"] == members[payer]
            and row["total_amount_toman"] == amount
        )), None)
        if record is None:
            record = request(connection, "POST", path, tokens[payer], {
                "title": title,
                "description": description,
                "total_amount_toman": amount,
                "split_type": split,
                "occurred_at": f"2024-08-{when}:00+03:30",
                "shares": [{"member_id": member, "value": value} for member, value in shares.items()],
            })
        if sum(share["share_amount_toman"] for share in record["shares"]) != amount:
            raise ValueError(f"Shares do not add up for expense {record['id']}")
        expense_ids.append(record["id"])
    return expense_ids


def seed_payments(connection, path, tokens, members):
    specs = [
        ("bob", 600_000, "علی‌الحساب سهم اقامت رامسر از طرف باب", "24T21:30", True),
        ("reza", 650_000, "بخشی از سهم ویلا بعد از برگشت از رامسر", "25T10:15", True),
        ("sara", 500_000, "علی‌الحساب دنگ ویلا، منتظر بررسی آلیس", "25T11:30", False),
    ]
    existing = list_all(connection, path + "?direction=incoming", tokens["alice"])
    payments = []
    for payer, amount, note, when, confirm in specs:
        payment = next((row for row in existing if (
            row["note"] == note and row["from_member_id"] == members[payer]
            and row["amount_toman"] == amount
        )), None)
        if payment is None:
            payment = request(connection, "POST", path, tokens[payer], {
                "to_member_id": members["alice"],
                "amount_toman": amount,
                "note": note,
                "paid_at": f"2024-08-{when}:00+03:30",
            })
        if confirm and payment["status"] == "PENDING":
            payment = request(connection, "PATCH", f"{path}/{payment['id']}/confirm", tokens["alice"])
        payments.append((payment["id"], payment["status"]))
    return payments


def seed(connection, password):
    logins = {
        key: request(connection, "POST", "/auth/login", body={"identifier": email, "password": password})
        for key, email in ACCOUNTS.items()
    }
    tokens = {name: login["access_token"] for name, login in logins.items()}
    groups = [g for g in list_all(connection, "/groups", tokens["alice"])
              if g["title"] == GROUP and g["status"] == "ACTIVE"]
    if len(groups) != 1:
        raise ValueError("Expected one active North trip group in Alice's groups")
    group_id = groups[0]["id"]
    path = f"/groups/{group_id}"
    participants = list_all(connection, path + "/expenses/participants", tokens["alice"])
    active = {p["user_id"]: p["member_id"] for p in participants
              if p["status"] == "ACTIVE" and not p["is_former_member"]}
    if len(active) != 6 or any(login["user"]["id"] not in active for login in logins.values()):
        raise ValueError("Expected the six original active members of the North trip")
    members = {name: active[login["user"]["id"]] for name, login in logins.items()}
    expense_ids = seed_expenses(connection, path + "/expenses", tokens, active.values(), members)
    payments = seed_payments(connection, path + "/settlements", tokens, members)
    print(f"Group {group_id}; expense IDs: {expense_ids}; payments: {payments}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, default=8080, help="Local API port (default: 8080)")
    args = parser.parse_args()
    password = os.environ.get("DORATOU_DEMO_PASSWORD") or getpass.getpass("Local seeded accounts password: ")
    connection = HTTPConnection("127.0.0.1", args.port, timeout=20)
    try:
        seed(connection, password)
    finally:
        connection.close()


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError) as error:
        raise SystemExit(str(error)) from error
