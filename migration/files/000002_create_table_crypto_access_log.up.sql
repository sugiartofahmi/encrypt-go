CREATE TABLE IF NOT EXISTS public.crypto_access_log (
    id         bigserial    NOT NULL,
    actor      varchar(255) NOT NULL,
    action     varchar(32)  NOT NULL, -- 'encrypt' | 'decrypt' | 'search' | 'shred'
    table_name varchar(255) NOT NULL,
    row_count  int          NOT NULL,
    at         timestamptz  NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT crypto_access_log_pkey PRIMARY KEY (id)
);
