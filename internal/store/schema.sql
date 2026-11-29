-- Copyright (c) 2026 Michael D Henderson.
-- SPDX-License-Identifier: AGPL-3.0-or-later
--
-- The Shintolin schema for SQLite, translated from dbtemplate.sql (MySQL 5.0,
-- MyISAM). See PORTING.md section 5.3. Every statement is idempotent, so
-- applying the file to a database that already has the schema changes nothing.
--
-- Differences from the template, all of them things the Ruby code already
-- assumed or section 5.3 calls for:
--
--   * Primary keys on grid (x, y), inventories (user_id, item_id),
--     stockpiles (x, y, item_id) and writings (x, y, z). The template had
--     plain indexes, and writings had a surrogate id that nothing read.
--   * users.name and settlements.name are unique. Both compare without
--     regard to case, as MySQL's utf8_unicode_ci and latin1 collations did.
--   * users.ap_tenths replaces ap float(4,1): AP is stored as an integer
--     number of tenths, so 100.0 AP is 1000.
--   * Times and dates are integers, seconds since the Unix epoch in UTC, and
--     are always passed in from Go. There is no CURRENT_TIMESTAMP default.
--     Zero means "never".
--   * ips.ip has no length limit; varchar(14) could not hold an IPv6 address.
--   * The MySQL enums are text columns with CHECK constraints.
--   * sessions is new. The original kept the user id and the MD5 of the
--     password in a cookie; see PORTING.md section 5.5.
--   * users.is_admin is new. The original left its map editor open to anyone;
--     see PORTING.md section 5.5. A database made before the column existed
--     gains it when the schema is next applied (Store.InitSchema).
--   * ticks is new. The original was driven by cron and kept no record of what
--     had run; see PORTING.md section 5.6.
--   * Unsigned columns have CHECK (... >= 0). MySQL clamped a negative value
--     to zero without complaint; the store methods clamp explicitly, and the
--     constraint turns a missed clamp into an error instead of bad data.
--
-- Ids of static data (terrain, building_id, item_id, skill_id, type_id,
-- region_id) refer to rows of internal/data/data.json, not to tables here.
-- building_id 0, settlement_id 0, leader_id 0, vote 0, speaker_id 0 and
-- target_id 0 all mean "none", as they did in the original.

CREATE TABLE IF NOT EXISTS users (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    password   TEXT    NOT NULL,
    active     INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    x          INTEGER NOT NULL DEFAULT 0,
    y          INTEGER NOT NULL DEFAULT 0,
    z          INTEGER NOT NULL DEFAULT 0 CHECK (z >= 0),
    hp         INTEGER NOT NULL DEFAULT 50 CHECK (hp >= 0),
    maxhp      INTEGER NOT NULL DEFAULT 50 CHECK (maxhp >= 0),
    ap_tenths  INTEGER NOT NULL DEFAULT 1000,
    hunger     INTEGER NOT NULL DEFAULT 9 CHECK (hunger >= 0),
    lastaction INTEGER NOT NULL,
    craft_xp   INTEGER NOT NULL DEFAULT 0 CHECK (craft_xp >= 0),
    warrior_xp INTEGER NOT NULL DEFAULT 0 CHECK (warrior_xp >= 0),
    herbal_xp  INTEGER NOT NULL DEFAULT 0 CHECK (herbal_xp >= 0),
    wander_xp  INTEGER NOT NULL DEFAULT 0 CHECK (wander_xp >= 0),
    donated    INTEGER NOT NULL DEFAULT 0 CHECK (donated IN (0, 1)),
    is_admin   INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1))
) STRICT;

-- One row per user, with the same id. The original kept the profile and the
-- statistics apart from the row that every action reads and writes.
CREATE TABLE IF NOT EXISTS accounts (
    id            INTEGER PRIMARY KEY REFERENCES users (id),
    email         TEXT    NOT NULL DEFAULT '',
    website       TEXT    NOT NULL DEFAULT '',
    joined        INTEGER NOT NULL,
    kills         INTEGER NOT NULL DEFAULT 0 CHECK (kills >= 0),
    points        INTEGER NOT NULL DEFAULT 0 CHECK (points >= 0),
    lastrevive    INTEGER NOT NULL DEFAULT 0,
    description   TEXT    NOT NULL DEFAULT '',
    image         TEXT    NOT NULL DEFAULT '',
    deaths        INTEGER NOT NULL DEFAULT 0 CHECK (deaths >= 0),
    revives       INTEGER NOT NULL DEFAULT 0 CHECK (revives >= 0),
    frags         INTEGER NOT NULL DEFAULT 1 CHECK (frags >= 0),
    settlement_id INTEGER NOT NULL DEFAULT 0,
    vote          INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX IF NOT EXISTS accounts_settlement ON accounts (settlement_id);

CREATE TABLE IF NOT EXISTS animals (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    type_id INTEGER NOT NULL,
    x       INTEGER NOT NULL,
    y       INTEGER NOT NULL,
    z       INTEGER NOT NULL DEFAULT 0,
    hp      INTEGER NOT NULL
) STRICT;

CREATE INDEX IF NOT EXISTS animals_xy ON animals (x, y);

-- A tile with no row is wilderness: terrain 3, region 3, hp 3, no building.
-- The defaults below are the template's and are not that; see Tx.Tile.
CREATE TABLE IF NOT EXISTS grid (
    x           INTEGER NOT NULL,
    y           INTEGER NOT NULL,
    region_id   INTEGER NOT NULL DEFAULT 1,
    hp          INTEGER NOT NULL DEFAULT 3 CHECK (hp >= 0),
    terrain     INTEGER NOT NULL DEFAULT 3,
    building_id INTEGER NOT NULL DEFAULT 0,
    building_hp INTEGER NOT NULL DEFAULT 0 CHECK (building_hp >= 0),
    PRIMARY KEY (x, y)
) STRICT, WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS inventories (
    user_id INTEGER NOT NULL,
    item_id INTEGER NOT NULL,
    amount  INTEGER NOT NULL CHECK (amount >= 0),
    PRIMARY KEY (user_id, item_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS ips (
    ip      TEXT    PRIMARY KEY,
    hits    INTEGER NOT NULL DEFAULT 0 CHECK (hits >= 0),
    user_id INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS messages (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    message    TEXT    NOT NULL,
    speaker_id INTEGER NOT NULL DEFAULT 0,
    target_id  INTEGER NOT NULL DEFAULT 0,
    x          INTEGER NOT NULL,
    y          INTEGER NOT NULL,
    z          INTEGER NOT NULL,
    type       TEXT    NOT NULL DEFAULT 'action' CHECK (type IN (
                   'whisper', 'talk', 'shout', 'distant', 'reply',
                   'action', 'game', 'persistent', 'slash_me', 'chat')),
    time       INTEGER NOT NULL
) STRICT;

CREATE INDEX IF NOT EXISTS messages_xyz ON messages (x, y, z);
CREATE INDEX IF NOT EXISTS messages_target ON messages (target_id);
CREATE INDEX IF NOT EXISTS messages_type_time ON messages (type, time);

CREATE TABLE IF NOT EXISTS settlements (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    name            TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    x               INTEGER NOT NULL,
    y               INTEGER NOT NULL,
    founded         INTEGER NOT NULL,
    type            TEXT    NOT NULL DEFAULT 'village' CHECK (type IN (
                        'village', 'town', 'city', 'metropolis')),
    description     TEXT    NOT NULL DEFAULT '',
    motto           TEXT    NOT NULL DEFAULT '',
    image           TEXT    NOT NULL DEFAULT '',
    title           TEXT    NOT NULL DEFAULT 'Leader',
    leader_id       INTEGER NOT NULL DEFAULT 0,
    website         TEXT    NOT NULL DEFAULT '',
    allow_new_users INTEGER NOT NULL DEFAULT 0 CHECK (allow_new_users IN (0, 1))
) STRICT;

CREATE INDEX IF NOT EXISTS settlements_xy ON settlements (x, y);

CREATE TABLE IF NOT EXISTS skills (
    user_id  INTEGER NOT NULL,
    skill_id INTEGER NOT NULL,
    PRIMARY KEY (user_id, skill_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS stockpiles (
    x       INTEGER NOT NULL,
    y       INTEGER NOT NULL,
    item_id INTEGER NOT NULL,
    amount  INTEGER NOT NULL CHECK (amount >= 0),
    PRIMARY KEY (x, y, item_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS writings (
    x       INTEGER NOT NULL,
    y       INTEGER NOT NULL,
    z       INTEGER NOT NULL,
    message TEXT    NOT NULL,
    PRIMARY KEY (x, y, z)
) STRICT, WITHOUT ROWID;

-- A logged-in browser. The cookie holds a random token; only its SHA-256 is
-- stored, so a copy of the database does not hold working credentials.
CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT    PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id),
    csrf       TEXT    NOT NULL,
    created    INTEGER NOT NULL,
    expires    INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

CREATE INDEX IF NOT EXISTS sessions_expires ON sessions (expires);

-- When each group of ticks last ran: the boundary it ran for, so a restart
-- neither repeats a tick nor skips one.
CREATE TABLE IF NOT EXISTS ticks (
    name     TEXT    PRIMARY KEY,
    last_run INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
