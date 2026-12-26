-- migrate:up
-- PSPDI-20: jaga aturan merchant di level database (selain validasi di API).
-- slug: huruf kecil, angka, tanda hubung; tidak boleh diawali/diakhiri tanda hubung; 3-50 karakter.
-- queue_prefix: 1-10 huruf besar atau angka.
-- cabang (is_branch) wajib punya merchant pusat, dan non-cabang tidak boleh punya.
ALTER TABLE merchants
    ADD CONSTRAINT merchants_slug_format_check
        CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(slug) BETWEEN 3 AND 50),
    ADD CONSTRAINT merchants_queue_prefix_format_check
        CHECK (queue_prefix IS NULL OR queue_prefix ~ '^[A-Z0-9]{1,10}$'),
    ADD CONSTRAINT merchants_branch_master_check
        CHECK ((is_branch = 'Y') = (master_branch_id IS NOT NULL));

-- migrate:down
ALTER TABLE merchants
    DROP CONSTRAINT merchants_branch_master_check,
    DROP CONSTRAINT merchants_queue_prefix_format_check,
    DROP CONSTRAINT merchants_slug_format_check;
