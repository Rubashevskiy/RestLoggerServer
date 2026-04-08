-- 1. Создаем схему
CREATE SCHEMA IF NOT EXISTS logs AUTHORIZATION postgres;

-- 2. Создаем таблицу
CREATE TABLE IF NOT EXISTS logs.app_logs
(
    uuid uuid NOT NULL DEFAULT gen_random_uuid(),
    upd_uuid uuid NOT NULL DEFAULT gen_random_uuid(),
    app_id text COLLATE pg_catalog."default" NOT NULL,
    payload jsonb NOT NULL,
    metadata jsonb,
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    upd_cnt bigint NOT NULL DEFAULT 1,
    read_flg boolean NOT NULL DEFAULT false,
    v_protocol smallint NOT NULL,
    CONSTRAINT app_logs_pkey PRIMARY KEY (uuid)
)

TABLESPACE pg_default;

ALTER TABLE IF EXISTS logs.app_logs
    OWNER to postgres;

REVOKE ALL ON TABLE logs.app_logs FROM sys_log;

GRANT ALL ON TABLE logs.app_logs TO postgres;

GRANT TRUNCATE, INSERT, DELETE, SELECT, UPDATE ON TABLE logs.app_logs TO sys_log WITH GRANT OPTION;


CREATE INDEX IF NOT EXISTS idx_app_logs_updated_at
    ON logs.app_logs USING btree
    (updated_at DESC NULLS FIRST)
    TABLESPACE pg_default;


CREATE INDEX IF NOT EXISTS idx_logs_payload_gin
    ON logs.app_logs USING gin
    (payload)
    TABLESPACE pg_default;


CREATE UNIQUE INDEX IF NOT EXISTS idx_unique_event_v2
    ON logs.app_logs USING btree
    (app_id COLLATE pg_catalog."default" ASC NULLS LAST, md5(payload::text) COLLATE pg_catalog."default" ASC NULLS LAST)
    TABLESPACE pg_default
    WHERE v_protocol = 2;


REVOKE ALL ON SCHEMA logs FROM PUBLIC;
REVOKE ALL ON TABLE logs.app_logs FROM PUBLIC;

GRANT ALL ON SCHEMA logs TO postgres;
GRANT USAGE ON SCHEMA logs TO sys_log;

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE logs.app_logs TO sys_log;