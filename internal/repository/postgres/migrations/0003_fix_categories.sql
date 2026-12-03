-- 0003_fix_categories.sql — исправляем категории предметов, ошибочно
-- сохранённые как «кейс». Старая форма добавления подставляла первый пункт
-- списка («Кейсы») по умолчанию, поэтому оружие вроде AWP попадало в кейсы.

UPDATE items
SET category = CASE
    WHEN lower(market_hash_name) LIKE '% case'
      OR lower(market_hash_name) LIKE '% crate' THEN 'case'
    WHEN lower(market_hash_name) LIKE '%capsule%' THEN 'capsule'
    WHEN lower(market_hash_name) LIKE '★%'
      OR lower(market_hash_name) LIKE '%knife%'
      OR lower(market_hash_name) LIKE '%bayonet%'
      OR lower(market_hash_name) LIKE '%karambit%'
      OR lower(market_hash_name) LIKE '%gloves%'
      OR lower(market_hash_name) LIKE '%hand wraps%' THEN 'knife'
    ELSE 'weapon'
END
WHERE category = 'case'
  AND lower(market_hash_name) NOT LIKE '% case'
  AND lower(market_hash_name) NOT LIKE '% crate';
