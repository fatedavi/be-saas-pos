-- migrate:up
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

CREATE TABLE orders (
    order_id     uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id  uuid NOT NULL REFERENCES merchants,
    customer_id  uuid, -- null jika bukan member
    queue_date   date NOT NULL, -- nomor antrian reset per tanggal ini
    queue_no     int NOT NULL CHECK (queue_no > 0),
    queue_code   varchar(30) NOT NULL, -- yang ditampilkan: A-001 / 001
    status       varchar(50) NOT NULL,
    base_price   numeric(15,2) NOT NULL CHECK (base_price >= 0),
    discount     int NOT NULL DEFAULT 0 CHECK (discount BETWEEN 0 AND 100), -- persen
    additional   jsonb,
    total_amount numeric(15,2) NOT NULL CHECK (total_amount >= 0),
    note         varchar,
    table_no     varchar(50),
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid,
    is_active  char(1) NOT NULL DEFAULT 'Y' CHECK (is_active IN ('Y', 'N')),
    UNIQUE (merchant_id, queue_date, queue_no),
    FOREIGN KEY (merchant_id, customer_id) REFERENCES customers (merchant_id, customer_id)
);

CREATE TABLE order_items (
    order_item_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id      uuid NOT NULL REFERENCES orders,
    product_id    uuid NOT NULL REFERENCES products,
    quantity      numeric(12,3) NOT NULL CHECK (quantity > 0),
    base_price    numeric(15,2) NOT NULL CHECK (base_price >= 0), -- harga satuan saat transaksi
    discount      int NOT NULL DEFAULT 0 CHECK (discount BETWEEN 0 AND 100), -- persen
    additional    jsonb,
    total_amount  numeric(15,2) NOT NULL CHECK (total_amount >= 0),
    note          varchar,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid,
    is_active  char(1) NOT NULL DEFAULT 'Y' CHECK (is_active IN ('Y', 'N'))
);

CREATE INDEX ON order_items (order_id);
CREATE INDEX ON order_items (product_id);

-- migrate:down
DROP TABLE order_items;
DROP TABLE orders;
DROP TABLE loyalty_members;
DROP TABLE customers;
