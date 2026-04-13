# RestLoggerServer

Описание:
    Сервер логирования - принимающий на входе 2 json свободной структуры, основная задача не ограничивать приложение с форматом логов, а при необходимости использовать свой. Потдержка "Схлопывания" реализованна для хранения динамический изменений не требующая историчность т.е событие, как факт.

Архитектура и Стек:
    1. Язык: Go (Gin) — оптимальны для высоконагруженных RestAPI.
    2. СУБД: PostgreSQL (с типом данных JSONB) или — для гибкой работы с любыми форматами JSON.
    3. Pool подключений - Обязательное использование встроенных механизмов (например pgxpool) для управления пулом во избежание утечек ресурсов.
    4. Прием логов структурный(Json) - без зависимостей по составу на усмотрение клиента
        а. payload - Бизнес-данные (неизменные)
        б. metadata - Отладочная информация (версия протокола, IP отправителя, перезаписываемые флаги).
    5. Потдержка 2 протоколовов:
        а.   v1 (Raw): Сохраняет входящие JSON "как есть". Каждое событие — новая строка в БД.
        б.   v2 (Collapse): Перед записью проверяет наличие "аналогичного" активного события. Если данные идентичны (по заданному ключу), обновляется только timestampz и счетчик вхождений, вместо создания новой записи.

Эндпоинты:
        "/api/log/push":    "Прием новых логов",
        "/api/log/read":    "Получение логов",
        "/api/log/confirm": "Подтверждение прочтения",
        "/system/healthcheck": "Текущий статус системы",

Хранилище и метаданные:
    - Для каждой записи в БД создается обертка:
        - uuid         uuid NOT NULL DEFAULT gen_random_uuid() -- Уникальный ключ.
        - upd_uuid     uuid NOT NULL DEFAULT gen_random_uuid() -- Ключ генерируется при каждом обновлении данных по протоколу v2 для обеспечении защиты от случайной пометки о прочтении или удалении если клиент обработает сообщения с задержкой и сообщение в бд уже обновиться.
        - app_id       text NOT NULL                           -- Идентификатор приложения.
        - payload      jsonb NOT NULL,                         -- Бизнес-данные (неизменные)
        - metadata     jsonb,                                  -- Отладочная информация (версия протокола, IP отправителя, перезаписываемые флаги).
        - updated_at   timestamptz NOT NULL DEFAULT now()      -- Время события
        - upd_cnt      bigint NOT NULL DEFAULT 1               -- Счетчик вхождений 
        - read_flg     boolean NOT NULL DEFAULT false          -- Флаг прочтения
        - v_protocol   smallint NOT NULL                       -- Версия протокола

ENV:
# Имя сервера
APP_NAME=LogAnalytics
# Порт сервера
APP_PORT=:8080
# Режим dev - prom
APP_ENV=dev
# Таймауты
# DB
DB_MAX_CONNS=10
DB_MIN_CONNS=2
DB_MAX_LIFETIME=1h
DB_MAX_IDLE=30m
DB_CONNECT_TIMEOUT=5s
# HTTP
HTTP_READ_TIMEOUT=2s
HTTP_WRITE_TIMEOUT=10s
HTTP_IDLE_TIMEOUT=60s
HTTP_SHUTDOWN_TIME=5s
# Строка подключения к БД postgres для работы логера
DSN_LOG=postgres://login:password@localhost/db_name?sslmode=disable
# Строка подключения к БД postgres для развертывания БД (Миграция)
DSN_MIGR=postgres://login:password@localhost/db_name?sslmode=disable
# Путь к файлам миграции
PATH_MIGR=file://migrations
# TO-DO
TO-DO ADD slog logger(json)
