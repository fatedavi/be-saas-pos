-- migrate:up
ALTER TABLE orders DROP CONSTRAINT orders_merchant_id_customer_id_fkey;
DROP TABLE loyalty_members;
DROP TABLE customers;

ALTER TABLE users
    ADD COLUMN is_customer char(1) NOT NULL DEFAULT 'N' CHECK (is_customer IN ('Y', 'N')),
    ALTER COLUMN name DROP NOT NULL,
    ALTER COLUMN email DROP NOT NULL,
    ALTER COLUMN password_hash DROP NOT NULL,
    ALTER COLUMN role_id DROP NOT NULL,
    ADD CONSTRAINT users_staff_check CHECK (
        is_customer = 'Y'
        OR (name IS NOT NULL AND email IS NOT NULL AND password_hash IS NOT NULL AND role_id IS NOT NULL)
    ),
    ADD CONSTRAINT users_customer_check CHECK (
        is_customer = 'N'
        OR (merchant_id IS NULL AND password_hash IS NULL AND role_id IS NULL
            AND (NULLIF(btrim(phone), '') IS NOT NULL OR NULLIF(btrim(email), '') IS NOT NULL))
    );

DROP INDEX users_email_key;
CREATE UNIQUE INDEX users_staff_email_key ON users (lower(email)) WHERE is_customer = 'N';
CREATE UNIQUE INDEX users_customer_email_key ON users (lower(email)) WHERE is_customer = 'Y' AND btrim(email) <> '';
CREATE UNIQUE INDEX users_customer_phone_key ON users (phone) WHERE is_customer = 'Y' AND btrim(phone) <> '';

CREATE TABLE loyalty_members (
    loyalty_member_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           uuid NOT NULL REFERENCES users,
    merchant_id       uuid NOT NULL REFERENCES merchants,
    goal_count        int NOT NULL CHECK (goal_count > 0),
    current_count     int NOT NULL DEFAULT 0 CHECK (current_count >= 0),
    description       varchar,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid,
    is_active  char(1) NOT NULL DEFAULT 'Y' CHECK (is_active IN ('Y', 'N')),
    UNIQUE (user_id, merchant_id)
);
CREATE INDEX ON loyalty_members (merchant_id);

ALTER TABLE orders ADD CONSTRAINT orders_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES users (user_id);
CREATE INDEX orders_customer_id_idx ON orders (customer_id);

-- migrate:down
-- Data customer tidak bisa dikembalikan ke bentuk lama: customer dan loyalty dihapus.
DROP INDEX orders_customer_id_idx;
ALTER TABLE orders DROP CONSTRAINT orders_customer_id_fkey;
UPDATE orders SET customer_id = NULL;
DROP TABLE loyalty_members;
DELETE FROM users WHERE is_customer = 'Y';

DROP INDEX users_staff_email_key;
DROP INDEX users_customer_email_key;
DROP INDEX users_customer_phone_key;
ALTER TABLE users
    DROP CONSTRAINT users_staff_check,
    DROP CONSTRAINT users_customer_check,
    DROP COLUMN is_customer,
    ALTER COLUMN name SET NOT NULL,
    ALTER COLUMN email SET NOT NULL,
    ALTER COLUMN password_hash SET NOT NULL,
    ALTER COLUMN role_id SET NOT NULL;
CREATE UNIQUE INDEX users_email_key ON users (lower(email));

CREATE TABLE customers (
    customer_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id uuid NOT NULL REFERENCES merchants,
    name        varchar(255) NOT NULL,
    phone       varchar(30) NOT NULL,
    email       varchar(255),
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid,
    is_active  char(1) NOT NULL DEFAULT 'Y' CHECK (is_active IN ('Y', 'N')),
    UNIQUE (merchant_id, phone),
    UNIQUE (merchant_id, customer_id)
);

CREATE TABLE loyalty_members (
    loyalty_member_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id       uuid NOT NULL REFERENCES customers,
    goal_count        int NOT NULL CHECK (goal_count > 0),
    current_count     int NOT NULL DEFAULT 0 CHECK (current_count >= 0),
    description       varchar,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid,
    is_active  char(1) NOT NULL DEFAULT 'Y' CHECK (is_active IN ('Y', 'N'))
);
CREATE INDEX ON loyalty_members (customer_id);

ALTER TABLE orders ADD CONSTRAINT orders_merchant_id_customer_id_fkey
    FOREIGN KEY (merchant_id, customer_id) REFERENCES customers (merchant_id, customer_id);
