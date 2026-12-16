DELETE FROM plan_pricings WHERE plan_id IN ('plan_db_free', 'plan_db_pro');
DELETE FROM plans WHERE id IN ('plan_db_free', 'plan_db_pro');
