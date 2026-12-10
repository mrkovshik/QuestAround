-- Учётные записи игроков: вход по коду из письма, без пароля.
CREATE TABLE accounts (
    id         text PRIMARY KEY,
    email      text NOT NULL UNIQUE, -- в нижнем регистре
    name       text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Сессии: в базе только sha256 токена.
CREATE TABLE account_sessions (
    token_hash   text PRIMARY KEY,
    account_id   text NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX account_sessions_account ON account_sessions (account_id);

-- Код входа: один действующий на адрес, новый заменяет старый.
CREATE TABLE login_codes (
    email      text PRIMARY KEY,
    code_hash  text NOT NULL,
    sent_at    timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    attempts   int NOT NULL DEFAULT 0
);

-- Постоянные команды.
CREATE TABLE crews (
    id          text PRIMARY KEY,
    name        text NOT NULL,
    captain_id  text NOT NULL REFERENCES accounts (id),
    invite_code text NOT NULL UNIQUE,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE crew_members (
    crew_id    text NOT NULL REFERENCES crews (id) ON DELETE CASCADE,
    account_id text NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    joined_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (crew_id, account_id)
);
CREATE INDEX crew_members_account ON crew_members (account_id);

-- Кем учётка играет в игре (токен — чтобы открыть игру с любого устройства).
CREATE TABLE account_entries (
    account_id text NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    run_id     text NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    player_id  text NOT NULL,
    team_id    text NOT NULL,
    token      text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (account_id, run_id)
);
CREATE INDEX account_entries_run ON account_entries (run_id);

-- Какая команда игры — какая постоянная команда.
CREATE TABLE run_crews (
    run_id  text NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    team_id text NOT NULL,
    crew_id text NOT NULL REFERENCES crews (id) ON DELETE CASCADE,
    PRIMARY KEY (run_id, team_id)
);
CREATE INDEX run_crews_crew ON run_crews (crew_id);
