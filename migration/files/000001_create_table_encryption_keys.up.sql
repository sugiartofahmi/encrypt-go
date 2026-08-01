CREATE TABLE IF NOT EXISTS public.encryption_keys (
    id           bigserial    NOT NULL,
    scope        varchar(255) NOT NULL,
    wrapped_dek  bytea,
    kek_id       varchar(255) NOT NULL,
    version      int          NOT NULL,
    status       varchar(32)  NOT NULL,
    created_at   timestamptz  NOT NULL DEFAULT CURRENT_TIMESTAMP,
    destroyed_at timestamptz,
    CONSTRAINT encryption_keys_pkey   PRIMARY KEY (id),
    CONSTRAINT chk_encryption_keys_status CHECK (status IN ('active', 'deprecated', 'destroyed'))
);

-- Prevents two active keys for the same scope -- without this, a create
-- race could produce two DEKs for one customer, leaving half the data
-- unreadable once one of them is discarded.
CREATE UNIQUE INDEX IF NOT EXISTS uq_encryption_keys_active ON public.encryption_keys (scope) WHERE status = 'active';
