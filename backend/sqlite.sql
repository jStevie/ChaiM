PRAGMA journal_mode=WAL;
BEGIN;

CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    account_key TEXT NOT NULL DEFAULT (lower(hex(randomblob(16)))),
    username TEXT NOT NULL,
    display TEXT NOT NULL,
    bio TEXT NOT NULL DEFAULT '',
    password BLOB,
    primary_nickname TEXT,
    enforce_identification INTEGER NOT NULL DEFAULT 0 CHECK (enforce_identification IN (0,1)),
    presence TEXT NOT NULL DEFAULT 'online' CHECK (presence IN ('online','idle','focus','dnd','invisible')),
    status TEXT NOT NULL DEFAULT '',
    staff INTEGER NOT NULL DEFAULT 0 CHECK (staff IN (0,1)),
    created TEXT NOT NULL DEFAULT (datetime('now','subsec'))
) STRICT;
CREATE UNIQUE INDEX IF NOT EXISTS permanent_identity ON users(account_key);
CREATE TABLE IF NOT EXISTS registered_nicknames (
    nickname TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users ON DELETE CASCADE
) STRICT;
CREATE INDEX IF NOT EXISTS registered_nicknames_user ON registered_nicknames(user_id);
CREATE TABLE IF NOT EXISTS account_invites (
    code TEXT PRIMARY KEY,
    created_by INTEGER NOT NULL REFERENCES users ON DELETE CASCADE,
    used_by INTEGER REFERENCES users ON DELETE SET NULL,
    expires TEXT NOT NULL,
    created TEXT NOT NULL DEFAULT (datetime('now','subsec'))
) STRICT;
CREATE INDEX IF NOT EXISTS account_invites_expiry ON account_invites(expires);
CREATE TABLE IF NOT EXISTS sessions (
    digest BLOB PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users ON DELETE CASCADE,
    guest INTEGER NOT NULL CHECK (guest IN (0,1)),
    expires TEXT NOT NULL,
    created TEXT NOT NULL DEFAULT (datetime('now','subsec'))
) STRICT;
CREATE INDEX IF NOT EXISTS sessions_expiry ON sessions(expires);
CREATE TABLE IF NOT EXISTS nickname_claims (
    nickname TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users ON DELETE CASCADE,
    expires TEXT NOT NULL
) STRICT;
CREATE INDEX IF NOT EXISTS nickname_claims_expiry ON nickname_claims(expires);

CREATE TABLE IF NOT EXISTS app_meta (
    singleton INTEGER PRIMARY KEY CHECK (singleton=1),
    store_id TEXT NOT NULL DEFAULT (lower(hex(randomblob(16)))),
    installation TEXT NOT NULL DEFAULT '',
    options TEXT NOT NULL DEFAULT '{}',
    audit TEXT NOT NULL DEFAULT '[]'
) STRICT;
INSERT INTO app_meta(singleton) VALUES(1) ON CONFLICT DO NOTHING;
CREATE VIEW IF NOT EXISTS disabled AS
    SELECT key AS feature FROM app_meta,json_each(options) WHERE NOT value;

CREATE TABLE IF NOT EXISTS communities (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    invite TEXT NOT NULL UNIQUE,
    commons INTEGER NOT NULL DEFAULT 0 CHECK (commons IN (0,1)),
    description TEXT NOT NULL DEFAULT '',
    listed INTEGER NOT NULL DEFAULT 0 CHECK (listed IN (0,1))
) STRICT;
CREATE UNIQUE INDEX IF NOT EXISTS one_commons ON communities(commons) WHERE commons;
CREATE TABLE IF NOT EXISTS community_members (
    community_id INTEGER NOT NULL REFERENCES communities ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('owner','moderator','member','banned')),
    PRIMARY KEY(community_id,user_id)
) STRICT;
CREATE UNIQUE INDEX IF NOT EXISTS one_owner ON community_members(community_id) WHERE role='owner';
CREATE TABLE IF NOT EXISTS friendships (
    requester INTEGER NOT NULL REFERENCES users ON DELETE CASCADE,
    recipient INTEGER NOT NULL REFERENCES users ON DELETE CASCADE,
    accepted INTEGER NOT NULL DEFAULT 0 CHECK (accepted IN (0,1)),
    PRIMARY KEY(requester,recipient),
    CHECK(requester<>recipient)
) STRICT;
CREATE UNIQUE INDEX IF NOT EXISTS friend_pair ON friendships(min(requester,recipient),max(requester,recipient));

CREATE TABLE IF NOT EXISTS channels (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    created_by INTEGER REFERENCES users ON DELETE SET NULL,
    registered INTEGER NOT NULL DEFAULT 0 CHECK (registered IN (0,1)),
    keep_history INTEGER NOT NULL DEFAULT 0 CHECK (keep_history IN (0,1)),
    listed INTEGER NOT NULL DEFAULT 0 CHECK (listed IN (0,1)),
    direct_key TEXT UNIQUE,
    community_id INTEGER REFERENCES communities ON DELETE CASCADE,
    private_group INTEGER NOT NULL DEFAULT 0 CHECK (private_group IN (0,1)),
    conversation_key TEXT NOT NULL DEFAULT (lower(hex(randomblob(16)))),
    created TEXT NOT NULL DEFAULT (datetime('now','subsec')),
    CHECK ((direct_key IS NOT NULL) + (community_id IS NOT NULL) + private_group <= 1)
) STRICT;
CREATE UNIQUE INDEX IF NOT EXISTS channel_name_scoped ON channels(coalesce(community_id,0),lower(name))
    WHERE direct_key IS NULL AND NOT private_group;
CREATE UNIQUE INDEX IF NOT EXISTS permanent_conversation ON channels(conversation_key);
CREATE TABLE IF NOT EXISTS channel_members (
    channel_id INTEGER NOT NULL REFERENCES channels ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users ON DELETE CASCADE,
    role TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('owner','moderator','member')),
    joined TEXT NOT NULL DEFAULT (datetime('now','subsec')),
    PRIMARY KEY (channel_id,user_id)
) STRICT;
CREATE INDEX IF NOT EXISTS channel_members_user ON channel_members(user_id,channel_id);

DROP VIEW IF EXISTS access;
CREATE VIEW access AS
    SELECT m.channel_id,m.user_id,
        CASE WHEN u.password IS NULL AND 'guestModeration' IN (SELECT feature FROM disabled) THEN 'member'
             WHEN c.registered AND c.created_by=m.user_id THEN 'owner' ELSE m.role END AS role,
        (c.direct_key IS NULL OR EXISTS(
            SELECT 1 FROM channel_members peer JOIN users p ON p.id=peer.user_id
            WHERE peer.channel_id=c.id AND peer.user_id<>m.user_id
            AND ('guests' NOT IN (SELECT feature FROM disabled) OR p.password IS NOT NULL)
            AND ('dmFriends' IN (SELECT feature FROM disabled) OR
                ('friends' NOT IN (SELECT feature FROM disabled) AND EXISTS(
                    SELECT 1 FROM friendships WHERE accepted AND
                    ((requester=m.user_id AND recipient=peer.user_id) OR
                     (recipient=m.user_id AND requester=peer.user_id))))))) AS can_send
    FROM channel_members m JOIN channels c ON c.id=m.channel_id JOIN users u ON u.id=m.user_id
    WHERE c.community_id IS NULL AND (
        (c.direct_key IS NULL AND NOT c.private_group AND 'standalone' NOT IN (SELECT feature FROM disabled))
        OR (c.private_group AND 'groups' NOT IN (SELECT feature FROM disabled))
        OR (c.direct_key IS NOT NULL AND 'direct' NOT IN (SELECT feature FROM disabled)
            AND ('guestDMs' NOT IN (SELECT feature FROM disabled) OR NOT EXISTS(
                SELECT 1 FROM channel_members x JOIN users y ON y.id=x.user_id
                WHERE x.channel_id=c.id AND y.password IS NULL))))
    UNION ALL
    SELECT c.id,m.user_id,m.role,true FROM channels c JOIN communities b ON b.id=c.community_id
    JOIN community_members m ON m.community_id=b.id
    WHERE m.role<>'banned' AND 'communities' NOT IN (SELECT feature FROM disabled)
        AND (NOT b.commons OR 'commons' NOT IN (SELECT feature FROM disabled));

CREATE TABLE IF NOT EXISTS messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    channel_id INTEGER NOT NULL REFERENCES channels ON DELETE CASCADE,
    user_id INTEGER REFERENCES users ON DELETE SET NULL,
    author_nick TEXT NOT NULL,
    body TEXT NOT NULL,
    recipient_id INTEGER REFERENCES users ON DELETE SET NULL,
    queued_until TEXT,
    created TEXT NOT NULL DEFAULT (datetime('now','subsec')),
    edited INTEGER NOT NULL DEFAULT 0 CHECK (edited IN (0,1)),
    reply_to INTEGER,
    mentions TEXT NOT NULL DEFAULT '',
    pinned INTEGER NOT NULL DEFAULT 0 CHECK (pinned IN (0,1))
) STRICT;
CREATE INDEX IF NOT EXISTS channel_history ON messages(channel_id,id DESC);
CREATE INDEX IF NOT EXISTS pinned_messages ON messages(channel_id) WHERE pinned;
CREATE INDEX IF NOT EXISTS queued_messages ON messages(recipient_id,queued_until) WHERE queued_until IS NOT NULL;
CREATE TABLE IF NOT EXISTS attachments (
    message_id INTEGER PRIMARY KEY REFERENCES messages ON DELETE CASCADE,
    filename TEXT NOT NULL,
    mime TEXT NOT NULL,
    content BLOB NOT NULL
) STRICT;
CREATE TABLE IF NOT EXISTS reactions (
    message_id INTEGER NOT NULL REFERENCES messages ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users ON DELETE CASCADE,
    emoji TEXT NOT NULL,
    PRIMARY KEY(message_id,user_id,emoji)
) STRICT;
CREATE TABLE IF NOT EXISTS reads (
    channel_id INTEGER NOT NULL REFERENCES channels ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users ON DELETE CASCADE,
    last_id INTEGER NOT NULL,
    PRIMARY KEY(channel_id,user_id)
) STRICT;

CREATE TABLE IF NOT EXISTS sync_state (
    singleton INTEGER PRIMARY KEY CHECK (singleton=1),
    source TEXT NOT NULL DEFAULT (lower(hex(randomblob(16)))),
    checkpoint TEXT NOT NULL DEFAULT '',
    pending TEXT NOT NULL DEFAULT '',
    through_seq INTEGER NOT NULL DEFAULT 0
) STRICT;
INSERT INTO sync_state(singleton) VALUES(1) ON CONFLICT DO NOTHING;

-- Only changed primary keys are queued, not copies of messages or files.
CREATE TABLE IF NOT EXISTS sync_keys (
    seq INTEGER PRIMARY KEY AUTOINCREMENT,
    relation TEXT NOT NULL,
    k1 ANY NOT NULL,
    k2 ANY NOT NULL DEFAULT '',
    k3 ANY NOT NULL DEFAULT '',
    UNIQUE(relation,k1,k2,k3)
) STRICT;

COMMIT;
