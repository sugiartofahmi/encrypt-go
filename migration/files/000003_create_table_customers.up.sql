CREATE TABLE IF NOT EXISTS public.customers (
    id                       uuid         NOT NULL, -- generated client-side (uuid.New()) before insert, used as AAD
    status                   varchar(32)  NOT NULL DEFAULT 'active',

    full_name_encrypted     bytea NOT NULL,
    email_encrypted         bytea NOT NULL,
    phone_encrypted         bytea NOT NULL,
    address_encrypted       bytea,
    date_of_birth_encrypted bytea,

    email_blind_index       bytea NOT NULL,
    email_blind_index_next  bytea,
    phone_blind_index       bytea NOT NULL,
    phone_blind_index_next  bytea,

    encryption_key_id       bigint      NOT NULL,
    blind_index_version     int         NOT NULL,
    normalization_version   int         NOT NULL,

    created_at               timestamptz DEFAULT CURRENT_TIMESTAMP,
    updated_at               timestamptz DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT customers_pkey             PRIMARY KEY (id),
    CONSTRAINT fk_customers_encryption_key FOREIGN KEY (encryption_key_id) REFERENCES public.encryption_keys (id)
);

-- UNIQUE lives on the blind index, not the ciphertext. AES-GCM is
-- randomized so ciphertext differs on every insert even for the same
-- plaintext -- UNIQUE(email_encrypted) would never collide, and it would
-- fail silently. email_blind_index_next is used during a blind-index
-- rotation (see FindOneByEmail: dual-read email_blind_index OR
-- email_blind_index_next).
CREATE UNIQUE INDEX IF NOT EXISTS uq_customers_email_blind_index ON public.customers (email_blind_index);
CREATE UNIQUE INDEX IF NOT EXISTS uq_customers_email_blind_index_next ON public.customers (email_blind_index_next) WHERE email_blind_index_next IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_customers_phone_blind_index ON public.customers (phone_blind_index);

-- Keyset pagination -- never OFFSET, deep pagination stays cheap.
CREATE INDEX IF NOT EXISTS idx_customers_created_id ON public.customers (created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_customers_status ON public.customers (status, created_at DESC, id DESC);
