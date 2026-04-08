-- 1. Удаляем права (сначала с таблицы, потом со схемы)
REVOKE ALL PRIVILEGES ON TABLE logs.app_logs FROM sys_log;
REVOKE ALL PRIVILEGES ON TABLE logs.app_logs FROM postgres;

REVOKE ALL PRIVILEGES ON SCHEMA logs FROM sys_log;
REVOKE ALL PRIVILEGES ON SCHEMA logs FROM postgres;

-- 2. Удаляем индексы (указывая схему)
DROP INDEX IF EXISTS logs.idx_unique_event_v2;
DROP INDEX IF EXISTS logs.idx_logs_payload_gin;
DROP INDEX IF EXISTS logs.idx_app_logs_updated_at;

-- 3. Удаляем таблицу
DROP TABLE IF EXISTS logs.app_logs;

-- 4. Удаляем схему
DROP SCHEMA IF EXISTS logs;