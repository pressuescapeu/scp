-- seeds/seed_test_data.sql
-- Ensure pgcrypto extension for password hashing
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- =============================================================================
-- USERS - Test basic insertion first
-- =============================================================================
-- SEED DATA FOR TESTING THE WEB APP
-- =============================================================================

-- Clear existing data first to avoid conflicts
TRUNCATE users CASCADE;

-- SUPPLIER OWNERS - Can create and manage suppliers
INSERT INTO users (email, password_hash, role, status, full_name, phone) VALUES
('owner@supplier.com', crypt('SecurePass123', gen_salt('bf')), 'supplier_owner', 'active', 'John Supplier', '+1234567890'),
('farmer@local.com', crypt('SecurePass123', gen_salt('bf')), 'supplier_owner', 'active', 'Maria Garcia', '+2345678901'),
('brewer@craft.com', crypt('SecurePass123', gen_salt('bf')), 'supplier_owner', 'active', 'David Chen', '+3456789012');

-- SUPPLIER STAFF
INSERT INTO users (email, password_hash, role, status, full_name, phone) VALUES
('manager@supplier.com', crypt('SecurePass123', gen_salt('bf')), 'supplier_manager', 'active', 'Sarah Johnson', '+4567890123'),
('operations@local.com', crypt('SecurePass123', gen_salt('bf')), 'supplier_manager', 'active', 'Carlos Rodriguez', '+5678901234'),
('sales@supplier.com', crypt('SecurePass123', gen_salt('bf')), 'supplier_sales', 'active', 'Mike Wilson', '+6789012345'),
('sales@craft.com', crypt('SecurePass123', gen_salt('bf')), 'supplier_sales', 'active', 'Emma Thompson', '+7890123456');

-- CONSUMERS - Restaurant/cafe owners who place orders
INSERT INTO users (email, password_hash, role, status, full_name, phone) VALUES
('chef@mexican.com', crypt('SecurePass123', gen_salt('bf')), 'consumer', 'active', 'Ana Martinez', '+8901234567'),
('manager@italian.com', crypt('SecurePass123', gen_salt('bf')), 'consumer', 'active', 'Luigi Romano', '+9012345678'),
('owner@cafe.com', crypt('SecurePass123', gen_salt('bf')), 'consumer', 'active', 'Sophie Brown', '+1123456789'),
('chef@asian.com', crypt('SecurePass123', gen_salt('bf')), 'consumer', 'active', 'Wei Chen', '+2234567890');

-- SUPPLIERS
INSERT INTO suppliers (owner_id, company_name, business_registration_number, tax_id, address, city, country, postal_code, phone, email, website, description, status) VALUES
((SELECT id FROM users WHERE email = 'owner@supplier.com'), 'Fresh Greens Wholesale', 'FGW001', 'TAX001', '123 Farm Road', 'Springfield', 'USA', '12345', '+1234567890', 'info@freshgreens.com', 'www.freshgreens.com', 'Premium organic vegetables and herbs supplier', 'active'),
((SELECT id FROM users WHERE email = 'farmer@local.com'), 'Local Farm Produce', 'LFP002', 'TAX002', '456 Rural Lane', 'Maplewood', 'USA', '23456', '+2345678901', 'contact@localfarm.com', 'www.localfarm.com', 'Fresh local farm produce and dairy products', 'active'),
((SELECT id FROM users WHERE email = 'brewer@craft.com'), 'Craft Beverages LLC', 'CBL003', 'TAX003', '789 Brewery St', 'Portland', 'USA', '34567', '+3456789012', 'sales@craftbeverages.com', 'www.craftbeverages.com', 'Craft beers and premium beverages', 'active');

-- =============================================================================
-- SUPPLIER STAFF
-- =============================================================================

INSERT INTO supplier_staff (supplier_id, user_id, created_by, is_active) VALUES
-- Manager at Fresh Greens
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), (SELECT id FROM users WHERE email = 'manager@supplier.com'), (SELECT id FROM users WHERE email = 'owner@supplier.com'), true),
-- Sales rep at Fresh Greens
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), (SELECT id FROM users WHERE email = 'sales@supplier.com'), (SELECT id FROM users WHERE email = 'owner@supplier.com'), true),
-- Manager at Local Farm
((SELECT id FROM suppliers WHERE company_name = 'Local Farm Produce'), (SELECT id FROM users WHERE email = 'operations@local.com'), (SELECT id FROM users WHERE email = 'farmer@local.com'), true),
-- Sales rep at Craft Beverages
((SELECT id FROM suppliers WHERE company_name = 'Craft Beverages LLC'), (SELECT id FROM users WHERE email = 'sales@craft.com'), (SELECT id FROM users WHERE email = 'brewer@craft.com'), true)
ON CONFLICT (supplier_id, user_id) DO NOTHING;

-- =============================================================================
-- CONSUMERS
-- =============================================================================

INSERT INTO consumers (user_id, business_name, consumer_type, business_registration_number, tax_id, address, city, country, postal_code, phone, email, status) VALUES
((SELECT id FROM users WHERE email = 'chef@mexican.com'), 'Taco Fiesta Restaurant', 'restaurant', 'TF001', 'CTX001', '321 Main St', 'Austin', 'USA', '73301', '+8901234567', 'orders@tacofiesta.com', 'active'),
((SELECT id FROM users WHERE email = 'manager@italian.com'), 'Pizza Romano', 'restaurant', 'PR002', 'CTX002', '654 Oak Ave', 'Brooklyn', 'USA', '11201', '+9012345678', 'info@pizzaromano.com', 'active'),
((SELECT id FROM users WHERE email = 'owner@cafe.com'), 'Morning Brew Cafe', 'restaurant', 'MBC003', 'CTX003', '987 Coffee Lane', 'Seattle', 'USA', '98101', '+1123456789', 'cafe@morningbrew.com', 'active'),
((SELECT id FROM users WHERE email = 'chef@asian.com'), 'Wok & Roll', 'restaurant', 'WR004', 'CTX004', '147 Asian St', 'San Francisco', 'USA', '94102', '+2234567890', 'contact@wokandroll.com', 'active')
ON CONFLICT DO NOTHING;

-- =============================================================================
-- LINKS (Supplier-Consumer Relationships)
-- =============================================================================

INSERT INTO links (supplier_id, consumer_id, status, requested_by_user_id, requested_at, responded_at, responded_by_user_id, notes) VALUES
-- Taco Fiesta connected to multiple suppliers
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), (SELECT id FROM consumers WHERE business_name = 'Taco Fiesta Restaurant'), 'accepted',
	(SELECT id FROM users WHERE email = 'chef@mexican.com'),
	now() - interval '30 days', now() - interval '29 days', (SELECT owner_id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'),
	'Regular supplier for our restaurant'),
((SELECT id FROM suppliers WHERE company_name = 'Local Farm Produce'), (SELECT id FROM consumers WHERE business_name = 'Taco Fiesta Restaurant'), 'accepted',
	(SELECT id FROM users WHERE email = 'chef@mexican.com'),
	now() - interval '25 days', now() - interval '24 days', (SELECT owner_id FROM suppliers WHERE company_name = 'Local Farm Produce'),
	'Great local products'),

-- Pizza Romano connected to vegetable supplier
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), (SELECT id FROM consumers WHERE business_name = 'Pizza Romano'), 'accepted',
	(SELECT id FROM users WHERE email = 'manager@italian.com'),
	now() - interval '20 days', now() - interval '19 days', (SELECT owner_id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'),
	'Need fresh basil and tomatoes'),

-- Morning Brew Cafe connected to beverage supplier
((SELECT id FROM suppliers WHERE company_name = 'Craft Beverages LLC'), (SELECT id FROM consumers WHERE business_name = 'Morning Brew Cafe'), 'accepted',
	(SELECT id FROM users WHERE email = 'owner@cafe.com'),
	now() - interval '15 days', now() - interval '14 days', (SELECT owner_id FROM suppliers WHERE company_name = 'Craft Beverages LLC'),
	'Looking for craft coffees and teas'),

-- Wok & Roll has some requests pending
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), (SELECT id FROM consumers WHERE business_name = 'Wok & Roll'), 'pending',
	(SELECT id FROM users WHERE email = 'chef@asian.com'),
	now() - interval '5 days', null, null, 'Waiting for supplier approval'),
((SELECT id FROM suppliers WHERE company_name = 'Local Farm Produce'), (SELECT id FROM consumers WHERE business_name = 'Wok & Roll'), 'accepted',
	(SELECT id FROM users WHERE email = 'chef@asian.com'),
	now() - interval '10 days', now() - interval '9 days', (SELECT owner_id FROM suppliers WHERE company_name = 'Local Farm Produce'),
	'Approved for fresh ingredients')
ON CONFLICT (supplier_id, consumer_id) DO NOTHING;

-- =============================================================================
-- PRODUCTS
-- =============================================================================

-- Fresh Greens Wholesale products
INSERT INTO products (supplier_id, name, description, sku, unit, unit_price, minimum_order_quantity, stock_quantity, discount_percentage, status, category, lead_time_days) VALUES
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), 'Organic Lettuce', 'Crisp organic romaine lettuce', 'LET001', 'pcs', 2.50, 10, 500, 0, 'active', 'vegetables', 1),
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), 'Fresh Tomatoes', 'Vine-ripened organic tomatoes', 'TOM002', 'kg', 4.99, 5, 200, 5, 'active', 'vegetables', 1),
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), 'Fresh Basil', 'Aromatic basil leaves', 'BAS003', 'pack', 3.25, 5, 100, 0, 'active', 'herbs', 2),
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), 'Organic Onions', 'Red and white organic onions', 'ONI004', 'kg', 2.99, 10, 300, 0, 'active', 'vegetables', 1),
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), 'Garlic Bulbs', 'Fresh garlic bulbs', 'GAR005', 'kg', 8.99, 2, 150, 10, 'active', 'vegetables', 2),
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), 'Bell Peppers Mix', 'Colorful bell peppers', 'PEP006', 'kg', 6.50, 5, 120, 0, 'active', 'vegetables', 1),
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), 'Fresh Lemons', 'Organic lemons', 'LEM007', 'kg', 3.75, 5, 180, 0, 'active', 'fruits', 2),
((SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), 'Avocados', 'Ripe avocados', 'AVO008', 'kg', 8.99, 5, 85, 15, 'active', 'fruits', 3)
ON CONFLICT DO NOTHING;

-- Local Farm Produce products
INSERT INTO products (supplier_id, name, description, sku, unit, unit_price, minimum_order_quantity, stock_quantity, discount_percentage, status, category, lead_time_days) VALUES
((SELECT id FROM suppliers WHERE company_name = 'Local Farm Produce'), 'Fresh Milk', 'Farm-fresh whole milk', 'MIL101', 'l', 3.99, 10, 400, 0, 'active', 'dairy', 1),
((SELECT id FROM suppliers WHERE company_name = 'Local Farm Produce'), 'Chicken Eggs', 'Organic free-range eggs', 'EGG102', 'pack', 6.99, 5, 300, 0, 'active', 'eggs', 1),
((SELECT id FROM suppliers WHERE company_name = 'Local Farm Produce'), 'Farm Cheese Mix', 'Assorted cheeses from local farms', 'CHS103', 'kg', 24.99, 1, 50, 5, 'active', 'dairy', 2),
((SELECT id FROM suppliers WHERE company_name = 'Local Farm Produce'), 'Honey', 'Pure farm honey', 'HON104', 'kg', 15.99, 2, 120, 0, 'active', 'honey', 1),
((SELECT id FROM suppliers WHERE company_name = 'Local Farm Produce'), 'Fresh Bread', 'Artisanal bread loaves', 'BRD105', 'pcs', 4.50, 6, 200, 0, 'active', 'bakery', 1)
ON CONFLICT DO NOTHING;

-- Craft Beverages products
INSERT INTO products (supplier_id, name, description, sku, unit, unit_price, minimum_order_quantity, stock_quantity, discount_percentage, status, category, lead_time_days) VALUES
((SELECT id FROM suppliers WHERE company_name = 'Craft Beverages LLC'), 'Craft Lager Beer', 'Premium lager beer 12-pack', 'CLR201', 'pack', 18.99, 2, 150, 0, 'active', 'beer', 3),
((SELECT id FROM suppliers WHERE company_name = 'Craft Beverages LLC'), 'IPA Craft Beer', 'Hop-forward IPA 12-pack', 'CIP202', 'pack', 21.99, 2, 120, 10, 'active', 'beer', 3),
((SELECT id FROM suppliers WHERE company_name = 'Craft Beverages LLC'), 'Ginger Beer', 'Non-alcoholic ginger beer', 'GBA203', 'pack', 14.99, 4, 200, 0, 'active', 'non-alcoholic', 2),
((SELECT id FROM suppliers WHERE company_name = 'Craft Beverages LLC'), 'Craft Coffee Beans', 'Premium arabica coffee beans', 'CCB204', 'kg', 32.99, 1, 80, 0, 'active', 'coffee', 5),
((SELECT id FROM suppliers WHERE company_name = 'Craft Beverages LLC'), 'Herbal Tea Mix', 'Assorted loose leaf teas', 'HTM205', 'pack', 12.99, 3, 100, 0, 'active', 'tea', 4)
ON CONFLICT DO NOTHING;

-- =============================================================================
-- ORDERS
-- =============================================================================

-- Generate unique order numbers and insert orders
INSERT INTO orders (
	order_number, supplier_id, consumer_id, created_by_user, status,
	delivery_method, delivery_address, delivery_date, comment,
	subtotal, discount_amount, total_amount, created_at
) VALUES
('ORD-2025-001', (SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), (SELECT id FROM consumers WHERE business_name = 'Taco Fiesta Restaurant'), (SELECT user_id FROM consumers WHERE business_name = 'Taco Fiesta Restaurant'), 'completed', 'delivery', '321 Main St, Austin, TX 73301', '2025-11-25', 'Urgent delivery needed', 45.50, 2.28, 43.22, now() - interval '5 days'),
('ORD-2025-002', (SELECT id FROM suppliers WHERE company_name = 'Local Farm Produce'), (SELECT id FROM consumers WHERE business_name = 'Pizza Romano'), (SELECT user_id FROM consumers WHERE business_name = 'Pizza Romano'), 'accepted', 'pickup', '654 Oak Ave, Brooklyn, NY 11201', '2025-11-26', 'Pickup 2 hours before opening', 67.45, 0, 67.45, now() - interval '3 days'),
('ORD-2025-003', (SELECT id FROM suppliers WHERE company_name = 'Craft Beverages LLC'), (SELECT id FROM consumers WHERE business_name = 'Morning Brew Cafe'), (SELECT user_id FROM consumers WHERE business_name = 'Morning Brew Cafe'), 'pending', 'delivery', '987 Coffee Lane, Seattle, WA 98101', '2025-11-27', 'First order - welcome!', 89.97, 0, 89.97, now() - interval '1 day'),
('ORD-2025-004', (SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), (SELECT id FROM consumers WHERE business_name = 'Wok & Roll'), (SELECT user_id FROM consumers WHERE business_name = 'Wok & Roll'), 'rejected', 'delivery', '147 Asian St, San Francisco, CA 94102', '2025-11-28', 'Stock shortage for some items', 123.75, 0, 123.75, now() - interval '10 days'),
('ORD-2025-005', (SELECT id FROM suppliers WHERE company_name = 'Local Farm Produce'), (SELECT id FROM consumers WHERE business_name = 'Taco Fiesta Restaurant'), (SELECT user_id FROM consumers WHERE business_name = 'Taco Fiesta Restaurant'), 'pending', 'pickup', '321 Main St, Austin, TX 73301', '2025-11-29', 'Weekly dairy order', 234.80, 11.74, 223.06, now() - interval '2 hours')
ON CONFLICT (order_number) DO NOTHING;

-- Update order timestamps to be more realistic
UPDATE orders SET accepted_at = created_at + interval '1 hour', accepted_by = (SELECT owner_id FROM suppliers WHERE id = orders.supplier_id) WHERE status IN ('accepted', 'completed');
UPDATE orders SET rejected_at = created_at + interval '30 minutes', rejected_by = (SELECT owner_id FROM suppliers WHERE id = orders.supplier_id), rejection_reason = 'Insufficient stock' WHERE status = 'rejected';
UPDATE orders SET completed_at = accepted_at + interval '1 day' WHERE status = 'completed';

-- =============================================================================
-- ORDER ITEMS
-- =============================================================================

-- Order 1 items (Taco Fiesta - Fresh Greens - Completed)
INSERT INTO order_items (order_id, product_id, product_name, product_sku, quantity, product_unit, unit_price, discount_percentage, line_total) VALUES
((SELECT id FROM orders WHERE order_number = 'ORD-2025-001'), (SELECT id FROM products WHERE sku = 'LET001'), 'Organic Lettuce', 'LET001', 10, 'pcs', 2.50, 0, 25.00),
((SELECT id FROM orders WHERE order_number = 'ORD-2025-001'), (SELECT id FROM products WHERE sku = 'TOM002'), 'Fresh Tomatoes', 'TOM002', 5, 'kg', 4.99, 5, 23.71),
((SELECT id FROM orders WHERE order_number = 'ORD-2025-001'), (SELECT id FROM products WHERE sku = 'ONI004'), 'Organic Onions', 'ONI004', 3, 'kg', 2.99, 0, 8.97);

-- Order 2 items (Pizza Romano - Local Farm - Accepted)
INSERT INTO order_items (order_id, product_id, product_name, product_sku, quantity, product_unit, unit_price, discount_percentage, line_total) VALUES
((SELECT id FROM orders WHERE order_number = 'ORD-2025-002'), (SELECT id FROM products WHERE sku = 'MIL101'), 'Fresh Milk', 'MIL101', 10, 'l', 3.99, 0, 39.90),
((SELECT id FROM orders WHERE order_number = 'ORD-2025-002'), (SELECT id FROM products WHERE sku = 'CHS103'), 'Farm Cheese Mix', 'CHS103', 1, 'kg', 24.99, 5, 23.74),
((SELECT id FROM orders WHERE order_number = 'ORD-2025-002'), (SELECT id FROM products WHERE sku = 'EGG102'), 'Chicken Eggs', 'EGG102', 2, 'pack', 6.99, 0, 13.98);

-- Order 3 items (Morning Brew - Craft Beverages - Pending)
INSERT INTO order_items (order_id, product_id, product_name, product_sku, quantity, product_unit, unit_price, discount_percentage, line_total) VALUES
((SELECT id FROM orders WHERE order_number = 'ORD-2025-003'), (SELECT id FROM products WHERE sku = 'CCB204'), 'Craft Coffee Beans', 'CCB204', 1, 'kg', 32.99, 0, 32.99),
((SELECT id FROM orders WHERE order_number = 'ORD-2025-003'), (SELECT id FROM products WHERE sku = 'HTM205'), 'Herbal Tea Mix', 'HTM205', 2, 'pack', 12.99, 0, 25.98),
((SELECT id FROM orders WHERE order_number = 'ORD-2025-003'), (SELECT id FROM products WHERE sku = 'GBA203'), 'Ginger Beer', 'GBA203', 2, 'pack', 14.99, 0, 29.98);

-- Order 4 items (Wok & Roll - Fresh Greens - Rejected)
INSERT INTO order_items (order_id, product_id, product_name, product_sku, quantity, product_unit, unit_price, discount_percentage, line_total) VALUES
((SELECT id FROM orders WHERE order_number = 'ORD-2025-004'), (SELECT id FROM products WHERE sku = 'GAR005'), 'Garlic Bulbs', 'GAR005', 8, 'kg', 8.99, 10, 64.73),
((SELECT id FROM orders WHERE order_number = 'ORD-2025-004'), (SELECT id FROM products WHERE sku = 'PEP006'), 'Bell Peppers Mix', 'PEP006', 12, 'kg', 6.50, 0, 78.00),
((SELECT id FROM orders WHERE order_number = 'ORD-2025-004'), (SELECT id FROM products WHERE sku = 'AVO008'), 'Avocados', 'AVO008', 3, 'kg', 8.99, 15, 22.97);

-- Order 5 items (Taco Fiesta - Local Farm - Pending)
INSERT INTO order_items (order_id, product_id, product_name, product_sku, quantity, product_unit, unit_price, discount_percentage, line_total) VALUES
((SELECT id FROM orders WHERE order_number = 'ORD-2025-005'), (SELECT id FROM products WHERE sku = 'MIL101'), 'Fresh Milk', 'MIL101', 50, 'l', 3.99, 0, 199.50),
((SELECT id FROM orders WHERE order_number = 'ORD-2025-005'), (SELECT id FROM products WHERE sku = 'EGG102'), 'Chicken Eggs', 'EGG102', 20, 'pack', 6.99, 0, 139.80),
((SELECT id FROM orders WHERE order_number = 'ORD-2025-005'), (SELECT id FROM products WHERE sku = 'HON104'), 'Honey', 'HON104', 10, 'kg', 15.99, 0, 159.90);

-- =============================================================================
-- COMPLAINTS
-- =============================================================================

INSERT INTO complaints (complaint_number, order_id, consumer_id, supplier_id, title, description, priority, status, assigned_to) VALUES
('COMP-2025-001', (SELECT id FROM orders WHERE order_number = 'ORD-2025-004'), (SELECT id FROM consumers WHERE business_name = 'Wok & Roll'), (SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), 'Late Delivery', 'Order was delivered 3 hours late, causing delays in our restaurant service', 'high', 'resolved', (SELECT id FROM users WHERE email = 'sales@supplier.com')),
('COMP-2025-002', (SELECT id FROM orders WHERE order_number = 'ORD-2025-001'), (SELECT id FROM consumers WHERE business_name = 'Taco Fiesta Restaurant'), (SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), 'Product Quality Issues', 'Received several spoiled lettuce heads and tomatoes were not fresh', 'medium', 'in_progress', (SELECT id FROM users WHERE email = 'manager@supplier.com')),
('COMP-2025-004', (SELECT id FROM orders WHERE order_number = 'ORD-2025-001'), (SELECT id FROM consumers WHERE business_name = 'Taco Fiesta Restaurant'), (SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), 'Product Quality Issues', 'Received several spoiled lettuce heads and tomatoes were not fresh', 'high', 'escalated', (SELECT id FROM users WHERE email = 'manager@supplier.com')),
('COMP-2025-005', (SELECT id FROM orders WHERE order_number = 'ORD-2025-001'), (SELECT id FROM consumers WHERE business_name = 'Taco Fiesta Restaurant'), (SELECT id FROM suppliers WHERE company_name = 'Fresh Greens Wholesale'), 'Product Quality Issues', 'Received several spoiled lettuce heads and tomatoes were not fresh', 'low', 'escalated', (SELECT id FROM users WHERE email = 'manager@supplier.com')),
('COMP-2025-003', (SELECT id FROM orders WHERE order_number = 'ORD-2025-002'), (SELECT id FROM consumers WHERE business_name = 'Pizza Romano'), (SELECT id FROM suppliers WHERE company_name = 'Local Farm Produce'), 'Wrong Product Received', 'Ordered farm cheese but received regular cheddar instead', 'medium', 'open', (SELECT id FROM users WHERE email = 'operations@local.com'))
ON CONFLICT (complaint_number) DO NOTHING;

-- Update some complaints with resolution info
UPDATE complaints SET resolved_at = now(), resolution = 'Apologized to customer and provided discount on next order', status = 'resolved', resolved_by = (SELECT id FROM users WHERE email = 'sales@supplier.com') WHERE complaint_number = 'COMP-2025-001';
UPDATE complaints SET escalated_at = now() - interval '1 day', escalated_to = (SELECT id FROM users WHERE email = 'owner@supplier.com') WHERE complaint_number = 'COMP-2025-002';

-- =============================================================================
-- COMPLAINT ACTIVITIES
-- =============================================================================

INSERT INTO complaint_activities (complaint_id, user_id, activity_type, description) VALUES
((SELECT id FROM complaints WHERE complaint_number = 'COMP-2025-001'), (SELECT id FROM users WHERE email = 'chef@asian.com'), 'created', 'Customer submitted complaint about late delivery'),
((SELECT id FROM complaints WHERE complaint_number = 'COMP-2025-001'), (SELECT id FROM users WHERE email = 'sales@supplier.com'), 'updated', 'Reviewed delivery records and confirmed delay'),
((SELECT id FROM complaints WHERE complaint_number = 'COMP-2025-001'), (SELECT id FROM users WHERE email = 'sales@supplier.com'), 'resolved', 'Issued partial refund and credit for next order'),
((SELECT id FROM complaints WHERE complaint_number = 'COMP-2025-002'), (SELECT id FROM users WHERE email = 'chef@mexican.com'), 'created', 'Complaint about spoiled produce'),
((SELECT id FROM complaints WHERE complaint_number = 'COMP-2025-002'), (SELECT id FROM users WHERE email = 'manager@supplier.com'), 'updated', 'Escalated to management for quality control review'),
((SELECT id FROM complaints WHERE complaint_number = 'COMP-2025-002'), (SELECT id FROM users WHERE email = 'manager@supplier.com'), 'escalated', 'Escalated to owner for immediate attention'),
((SELECT id FROM complaints WHERE complaint_number = 'COMP-2025-003'), (SELECT id FROM users WHERE email = 'manager@italian.com'), 'created', 'Wrong cheese variety delivered')
ON CONFLICT DO NOTHING;

-- DELETE old consumers that reference non-existent users
DELETE FROM consumers WHERE user_id NOT IN (SELECT id FROM users);

-- INSERT consumers for the actual seeded consumer users
INSERT INTO consumers (user_id, business_name, consumer_type, business_registration_number, tax_id, address, city, country, postal_code, phone, email, status) VALUES
((SELECT id FROM users WHERE email = 'consumer@restaurant.com'), 'Main Street Restaurant', 'restaurant', 'MSR001', 'CTAX001', '123 Main St', 'Almaty', 'Kazakhstan', '050000', '+77012345678', 'orders@mainstreet.kz', 'active'),
((SELECT id FROM users WHERE email = 'consumer2@hotel.com'), 'Grand Hotel Plaza', 'hotel', 'GHP002', 'CTAX002', '456 Plaza Ave', 'Astana', 'Kazakhstan', '010000', '+77023456789', 'procurement@grandhotel.kz', 'active')
ON CONFLICT (user_id) DO NOTHING;
