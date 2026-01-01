BEGIN;

-- Reverting enum additions is destructive; skip for safety.
-- (Downgrade would require recreating type and casting data.)

-- Remove new columns only if they exist and are safe to drop
ALTER TABLE links DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE links DROP COLUMN IF EXISTS is_deleted;
ALTER TABLE links DROP COLUMN IF EXISTS requested_by_user_id;

-- Cannot reliably rename responded_by_user_id back without data loss.

ALTER TABLE orders DROP COLUMN IF EXISTS comment;
ALTER TABLE orders DROP COLUMN IF EXISTS created_by_user;

ALTER TABLE order_items DROP COLUMN IF EXISTS line_total;

COMMIT;
