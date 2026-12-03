-- 0002_monitoring.sql — отделяем каталог рынка от личного мониторинга.

-- Предмет может находиться в каталоге, но не отслеживаться пользователем.
-- Существующие предметы по умолчанию считаются отслеживаемыми.
ALTER TABLE items
    ADD COLUMN IF NOT EXISTS monitored BOOLEAN NOT NULL DEFAULT TRUE;

-- Частичный индекс ускоряет страницу мониторинга и выборку корзины.
CREATE INDEX IF NOT EXISTS idx_items_monitored ON items (monitored) WHERE monitored;
