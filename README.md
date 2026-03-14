# RestLoggerServer

Архитектура и Стек:
    1. Язык: Go (Gin) — оптимальны для высоконагруженных RestAPI.
    2. СУБД: PostgreSQL (с типом данных JSONB) или — для гибкой работы с любыми форматами JSON.
    3. Pool подключений - Обязательное использование встроенных механизмов (например pgxpool) для управления пулом во избежание утечек ресурсов.

Реализация протоколов (v1 и v2):
    - Эндпоинты разделяются на /api/v1/push и /api/v2/push.
    -   v1 (Raw): Сохраняет входящий JSON "как есть". Каждое событие — новая строка в БД.
    -   v2 (Collapse): Перед записью проверяет наличие "аналогичного" активного события. Если данные идентичны (по заданному ключу), обновляется только timestampz и счетчик вхождений, вместо создания новой записи.

Хранилище и метаданные:
    - Для каждой записи в БД создается обертка:
        - uuid         uuid NOT NULL DEFAULT gen_random_uuid() -- Уникальный ключ.
        - app_id       text NOT NULL                           -- Идентификатор приложения.
        - payload      jsonb NOT NULL,                         -- Бизнес-данные (неизменные)
        - metadata     jsonb,                                  -- Отладочная информация (версия протокола, IP отправителя, перезаписываемые флаги).
        - updated_at   timestamptz NOT NULL DEFAULT now()      -- Время события
        - upd_cnt      bigint NOT NULL DEFAULT 1               -- Счетчик вхождений 
        - read_flg     boolean NOT NULL DEFAULT false          -- Флаг прочтения
        - v_protocol   smallint NOT NULL                       -- Версия протокола

Обработка запросов (Фильтрация и Управление)
    - Чтение: Реализуется через метод GET /api/messages с Query-параметрами:
        - app_id={id} — фильтр по приложению.
        - unread=true — только read_flg == false.
        - filter={ "key": "value" } — поиск внутри JSON (в PostgreSQL через оператор @>).
        - sort=asc|desc — по полю updated_at.
        - limit=N — ограничение выборки.

Управление:
    - PATCH /api/messages/read — массовая или точечная пометка о прочтении.
    - DELETE /api/messages — удаление записей по ID или фильтру.

Структура СУБД:

CREATE TABLE IF NOT EXISTS logs.app_logs (
    uuid         uuid NOT NULL DEFAULT gen_random_uuid(), 
    app_id       text NOT NULL,             
    payload      jsonb NOT NULL,            
    metadata     jsonb,                     
    updated_at   timestamptz NOT NULL DEFAULT now(),      
    upd_cnt      bigint NOT NULL DEFAULT 1, 
    read_flg     boolean NOT NULL DEFAULT false, 
    v_protocol   smallint NOT NULL,         
    CONSTRAINT app_logs_pkey PRIMARY KEY (uuid)
);

- В индексе используем двойное приведение: сначала к jsonb (для нормализации), потом к тексту
CREATE UNIQUE INDEX idx_app_logs_v2_collapse 
ON logs.app_logs (app_id, md5((payload::jsonb)::text), v_protocol)
WHERE (v_protocol = 2);

- позволяет искать по ключам и значениям внутри JSON мгновенно, не перебирая все строки:
CREATE INDEX idx_logs_payload_gin ON logs.app_logs USING GIN (payload);

Прототипы:

INSERT v1 (RestAPI):

    INSERT INTO logs.app_logs (app_id, payload, metadata, v_protocol, updated_at)
    VALUES ($1, $2, $3, 1, NOW());

INSERT v2 (RestAPI):

    INSERT INTO logs.app_logs (app_id, payload, metadata, v_protocol, updated_at)
    VALUES ($1, $2, $3, 2, NOW())
    ON CONFLICT (app_id, md5((payload::jsonb)::text), v_protocol) WHERE v_protocol = 2
    DO UPDATE SET 
        metadata = EXCLUDED.metadata,
        updated_at = EXCLUDED.updated_at,
        upd_cnt = logs.app_logs.upd_cnt + 1,
        read_flg = false;

SELECT (FILTER):

    SELECT uuid, app_id, payload, metadata, updated_at, upd_cnt, read_flg, v_protocol
    FROM logs.app_logs
    WHERE 1==1 
        AND app_id = :app_id                           -- Фильтр по приложению
        AND (:only_unread = false OR read_flg = false) -- Только непрочитанные
        AND payload @> :filter_json::jsonb             -- Фильтр "AND" по данным
    ORDER BY 
        updated_at ASC                                 -- Сортировка (ASC/DESC)
    LIMIT :limit_count;                                -- Лимит выдачи

SET READ:
    UPDATE logs.app_logs SET read_flg = true WHERE uuid = ANY(:uuid_list);

DELETE:
    DELETE FROM logs.app_logs WHERE uuid = ANY(:uuid_list);
