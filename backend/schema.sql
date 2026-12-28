CREATE TABLE IF NOT EXISTS users (
    id serial PRIMARY KEY,
    username text UNIQUE NOT NULL,
    display text NOT NULL,
    bio text NOT NULL DEFAULT '',
    password bytea NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
    digest bytea PRIMARY KEY,
    user_id integer NOT NULL REFERENCES users,
    expires timestamptz NOT NULL DEFAULT now() + interval '7 days'
);
CREATE TABLE IF NOT EXISTS spaces (
    id serial PRIMARY KEY,
    name text NOT NULL,
    invite uuid UNIQUE NOT NULL DEFAULT gen_random_uuid()
);
CREATE TABLE IF NOT EXISTS memberships (
    space_id integer REFERENCES spaces,
    user_id integer REFERENCES users,
    role text NOT NULL CHECK (role IN ('owner','moderator','member','banned')),
    PRIMARY KEY (space_id,user_id)
);
CREATE TABLE IF NOT EXISTS channels (
    id serial PRIMARY KEY,
    space_id integer REFERENCES spaces,
    name text NOT NULL,
    direct_key text UNIQUE,
    UNIQUE (space_id,name)
);
CREATE TABLE IF NOT EXISTS participants (
    channel_id integer REFERENCES channels,
    user_id integer REFERENCES users,
    PRIMARY KEY (channel_id,user_id)
);
CREATE TABLE IF NOT EXISTS friendships (
    sender integer NOT NULL REFERENCES users,
    recipient integer NOT NULL REFERENCES users,
    accepted boolean NOT NULL DEFAULT false,
    CHECK (sender <> recipient)
);
CREATE UNIQUE INDEX IF NOT EXISTS friend_pair ON friendships
    (least(sender,recipient), greatest(sender,recipient));

-- Both history and live updates use the same membership boundary.
CREATE OR REPLACE VIEW access AS
    SELECT c.id AS channel_id, m.user_id, m.role
    FROM channels c JOIN memberships m USING (space_id) WHERE role <> 'banned'
    UNION ALL
    SELECT channel_id, user_id, 'member' FROM participants;

CREATE TABLE IF NOT EXISTS messages (
    id serial PRIMARY KEY,
    channel_id integer NOT NULL REFERENCES channels,
    user_id integer NOT NULL REFERENCES users,
    body text NOT NULL,
    created timestamptz NOT NULL DEFAULT now(),
    edited boolean NOT NULL DEFAULT false
);
CREATE INDEX IF NOT EXISTS channel_history ON messages (channel_id,id DESC);
CREATE TABLE IF NOT EXISTS attachments (
    message_id integer PRIMARY KEY REFERENCES messages ON DELETE CASCADE,
    filename text NOT NULL,
    mime text NOT NULL,
    content bytea NOT NULL
);
CREATE TABLE IF NOT EXISTS reactions (
    message_id integer REFERENCES messages ON DELETE CASCADE,
    user_id integer REFERENCES users,
    emoji text NOT NULL,
    PRIMARY KEY (message_id,user_id,emoji)
);
CREATE TABLE IF NOT EXISTS reads (
    channel_id integer REFERENCES channels,
    user_id integer REFERENCES users,
    last_id integer NOT NULL,
    PRIMARY KEY (channel_id,user_id)
);
INSERT INTO spaces(name) SELECT 'ChaiM Commons' WHERE NOT EXISTS (SELECT FROM spaces);
INSERT INTO channels(space_id,name) VALUES (1,'general'), (1,'introductions'), (1,'ideas')
    ON CONFLICT DO NOTHING;
