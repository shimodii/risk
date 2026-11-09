-- Guest players. Session tokens are stored only as SHA-256 hashes.
CREATE TABLE players (
    id            UUID PRIMARY KEY,
    name          TEXT        NOT NULL,
    token_hash    BYTEA       NOT NULL UNIQUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE rooms (
    code             TEXT PRIMARY KEY,
    host_id          UUID        NOT NULL REFERENCES players (id),
    visibility       TEXT        NOT NULL CHECK (visibility IN ('public', 'private')),
    status           TEXT        NOT NULL CHECK (status IN ('lobby', 'in_game', 'finished')),
    max_players      INT         NOT NULL CHECK (max_players BETWEEN 2 AND 6),
    settings         JSONB       NOT NULL,
    current_game_id  UUID,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX rooms_public_lobby_idx ON rooms (updated_at DESC) WHERE visibility = 'public' AND status = 'lobby';

CREATE TABLE room_players (
    room_code  TEXT        NOT NULL REFERENCES rooms (code) ON DELETE CASCADE,
    player_id  UUID        NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    color      TEXT        NOT NULL,
    ready      BOOLEAN     NOT NULL DEFAULT false,
    seat       INT         NOT NULL,
    joined_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (room_code, player_id),
    UNIQUE (room_code, color)
);
CREATE INDEX room_players_player_idx ON room_players (player_id);

-- games.state holds the authoritative engine snapshot; version implements
-- optimistic concurrency. The tables below it are queryable projections that
-- are rewritten in the same transaction as every state change.
CREATE TABLE games (
    id           UUID PRIMARY KEY,
    room_code    TEXT        NOT NULL REFERENCES rooms (code) ON DELETE CASCADE,
    status       TEXT        NOT NULL CHECK (status IN ('active', 'finished')),
    phase        TEXT        NOT NULL,
    turn         INT         NOT NULL DEFAULT 0,
    current_player_id UUID,
    state        JSONB       NOT NULL,
    version      BIGINT      NOT NULL DEFAULT 1,
    winner_id    UUID REFERENCES players (id),
    started_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at  TIMESTAMPTZ,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX games_room_idx ON games (room_code);

ALTER TABLE rooms ADD CONSTRAINT rooms_current_game_fk
    FOREIGN KEY (current_game_id) REFERENCES games (id) ON DELETE SET NULL DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE game_players (
    game_id      UUID NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    player_id    UUID NOT NULL REFERENCES players (id),
    seat         INT  NOT NULL,
    name         TEXT NOT NULL,
    color        TEXT NOT NULL,
    status       TEXT NOT NULL,
    territories  INT  NOT NULL DEFAULT 0,
    armies       INT  NOT NULL DEFAULT 0,
    card_count   INT  NOT NULL DEFAULT 0,
    place        INT,
    PRIMARY KEY (game_id, player_id)
);

CREATE TABLE territories (
    game_id       UUID NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    territory_id  TEXT NOT NULL,
    owner_id      UUID REFERENCES players (id),
    armies        INT  NOT NULL CHECK (armies >= 0),
    PRIMARY KEY (game_id, territory_id)
);

CREATE TABLE territory_cards (
    game_id       UUID NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    card_id       INT  NOT NULL,
    territory_id  TEXT,
    symbol        TEXT NOT NULL,
    location      TEXT NOT NULL CHECK (location IN ('deck', 'hand', 'discard')),
    holder_id     UUID REFERENCES players (id),
    position      INT  NOT NULL DEFAULT 0,
    PRIMARY KEY (game_id, card_id)
);

-- Public game history (the game log).
CREATE TABLE game_events (
    game_id     UUID        NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    seq         INT         NOT NULL,
    type        TEXT        NOT NULL,
    actor_id    UUID,
    message     TEXT        NOT NULL,
    data        JSONB,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (game_id, seq)
);

-- Idempotency keys for client actions: a retried request_id is never applied twice.
CREATE TABLE action_requests (
    game_id     UUID        NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    player_id   UUID        NOT NULL,
    request_id  TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (game_id, player_id, request_id)
);
