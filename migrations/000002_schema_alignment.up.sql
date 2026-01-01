-- Align existing databases with application expectations
-- Adds missing columns/enums for links, orders, and order_items tables

BEGIN;

-- Extend order_status enum with newly supported workflow states
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_type WHERE typname = 'order_status') THEN
        ALTER TYPE order_status ADD VALUE IF NOT EXISTS 'preparing';
        ALTER TYPE order_status ADD VALUE IF NOT EXISTS 'shipped';
        ALTER TYPE order_status ADD VALUE IF NOT EXISTS 'delivered';
    END IF;
END;
$$;

-- LINKS TABLE ---------------------------------------------------------------
ALTER TABLE links
    ADD COLUMN IF NOT EXISTS requested_by_user_id UUID REFERENCES users(id),
    ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMP;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_name = 'links' AND column_name = 'responded_by'
    ) THEN
        ALTER TABLE links RENAME COLUMN responded_by TO responded_by_user_id;
    END IF;
END;
$$;

ALTER TABLE links
    ALTER COLUMN requested_by_user_id SET NOT NULL;

-- backfill requester to owning consumer user when missing
UPDATE links l
SET requested_by_user_id = c.user_id
FROM consumers c
WHERE l.consumer_id = c.id
  AND (l.requested_by_user_id IS NULL);

-- ORDERS TABLE --------------------------------------------------------------
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS created_by_user UUID,
    ADD COLUMN IF NOT EXISTS comment TEXT;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_name = 'orders' AND column_name = 'notes'
    )
    AND NOT EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_name = 'orders' AND column_name = 'comment'
    ) THEN
        ALTER TABLE orders RENAME COLUMN notes TO comment;
    END IF;
END;
$$;

UPDATE orders o
SET created_by_user = c.user_id
FROM consumers c
WHERE o.consumer_id = c.id
  AND (o.created_by_user IS NULL);

ALTER TABLE orders
    ALTER COLUMN created_by_user SET NOT NULL;

-- ORDER ITEMS TABLE --------------------------------------------------------
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_name = 'order_items' AND column_name = 'unit'
    ) THEN
        ALTER TABLE order_items RENAME COLUMN unit TO product_unit;
    END IF;
END;
$$;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_name = 'order_items' AND column_name = 'subtotal'
    ) THEN
        ALTER TABLE order_items RENAME COLUMN subtotal TO line_total;
    END IF;
END;
$$;

ALTER TABLE order_items
    ADD COLUMN IF NOT EXISTS line_total DECIMAL(10, 2);

-- populate any NULL line_total using unit_price * quantity when possible
UPDATE order_items
SET line_total = unit_price * quantity
WHERE line_total IS NULL;

COMMIT;
