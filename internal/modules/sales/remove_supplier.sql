DROP VIEW sales.summary;
ALTER TABLE sales.contracts DROP COLUMN supplier;
CREATE VIEW sales.summary AS SELECT c.id,c.number,c.client_id,c.customer,c.purchased,c.signed,c.first_payment AS first,c.months,c.cost,c.total,c.initial,c.author,c.created_at,
 d.delivered,d.reference,d.delivered_by,d.recorded_at,
 (SELECT string_agg(name,', ' ORDER BY position) FROM sales.items WHERE contract_id=c.id) goods
 FROM sales.contracts c LEFT JOIN sales.deliveries d ON d.contract_id=c.id;
