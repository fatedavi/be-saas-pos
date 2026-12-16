-- migrate:up
ALTER TABLE orders RENAME COLUMN customer_id TO user_id;
ALTER TABLE orders RENAME CONSTRAINT orders_customer_id_fkey TO orders_user_id_fkey;
ALTER INDEX orders_customer_id_idx RENAME TO orders_user_id_idx;

-- migrate:down
ALTER INDEX orders_user_id_idx RENAME TO orders_customer_id_idx;
ALTER TABLE orders RENAME CONSTRAINT orders_user_id_fkey TO orders_customer_id_fkey;
ALTER TABLE orders RENAME COLUMN user_id TO customer_id;
