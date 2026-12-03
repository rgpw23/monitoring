-- 0001_init.sql — базовая схема системы мониторинга экономики CS2.

CREATE TABLE IF NOT EXISTS items (
    id               BIGSERIAL PRIMARY KEY,
    market_hash_name TEXT        NOT NULL UNIQUE,
    display_name     TEXT        NOT NULL,
    category         TEXT        NOT NULL CHECK (category IN ('case', 'weapon', 'capsule', 'knife')),
    weight           DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (weight >= 0 AND weight <= 1),
    in_basket        BOOLEAN     NOT NULL DEFAULT FALSE,
    icon_url         TEXT        NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_items_category ON items (category);
CREATE INDEX IF NOT EXISTS idx_items_basket ON items (in_basket) WHERE in_basket;

-- Временные ряды цен. Цена хранится в центах (BIGINT), чтобы не терять точность.
CREATE TABLE IF NOT EXISTS price_snapshots (
    id          BIGSERIAL PRIMARY KEY,
    item_id     BIGINT      NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    source      TEXT        NOT NULL CHECK (source IN ('steam', 'csfloat')),
    price_cents BIGINT      NOT NULL CHECK (price_cents > 0),
    volume      BIGINT      NOT NULL DEFAULT 0 CHECK (volume >= 0),
    captured_at TIMESTAMPTZ NOT NULL
);

-- Один срез на предмет/площадку/время: повторный сбор не создаёт дублей.
CREATE UNIQUE INDEX IF NOT EXISTS uq_price_snapshot
    ON price_snapshots (item_id, source, captured_at);
CREATE INDEX IF NOT EXISTS idx_price_item_source_time
    ON price_snapshots (item_id, source, captured_at DESC);
CREATE INDEX IF NOT EXISTS idx_price_time
    ON price_snapshots (captured_at DESC);

-- Агрегированные индексы для дашборда.
CREATE TABLE IF NOT EXISTS index_snapshots (
    id            BIGSERIAL PRIMARY KEY,
    captured_at   TIMESTAMPTZ NOT NULL,
    cpi           DOUBLE PRECISION NOT NULL DEFAULT 100 CHECK (cpi > 0),
    steam_rate    DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (steam_rate >= 0),
    case_price    DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (case_price >= 0),
    key_price     DOUBLE PRECISION NOT NULL DEFAULT 2.49 CHECK (key_price >= 0),
    accessibility DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (accessibility >= 0),
    items_count   INTEGER NOT NULL DEFAULT 0 CHECK (items_count >= 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_index_snapshot_time ON index_snapshots (captured_at);
CREATE INDEX IF NOT EXISTS idx_index_time ON index_snapshots (captured_at DESC);

-- Базовые цены корзины (P0 в формуле Ласпейреса). Фиксируются при первом
-- расчёте по предмету и далее не меняются, пока предмет остаётся в корзине.
CREATE TABLE IF NOT EXISTS basket_baselines (
    item_id     BIGINT PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
    price_cents BIGINT      NOT NULL CHECK (price_cents > 0),
    fixed_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
