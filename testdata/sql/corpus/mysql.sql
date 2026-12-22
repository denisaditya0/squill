-- M1 paged select: LIMIT/OFFSET are inlined by the builder
SELECT `d`.`id`, `d`.`status`, `d`.`created_at`
FROM `datatest` `d`
WHERE `d`.`status` = ?
ORDER BY `d`.`created_at` DESC
LIMIT 20 OFFSET 40;

-- M2 offset without limit: MySQL's documented "no limit" idiom
SELECT `d`.`id`
FROM `datatest` `d`
WHERE `d`.`env` = ?
ORDER BY `d`.`id`
LIMIT 18446744073709551615 OFFSET 10;

-- M3 upsert with the row alias (8.0.19+): alias.col replaces VALUES(col)
INSERT INTO `service_host` (`host`, `active`) VALUES (?, ?) AS `new_row`
ON DUPLICATE KEY UPDATE `active` = `new_row`.`active`;

-- M4 interval arithmetic: no quotes, count inlined
SELECT `e`.`id`
FROM `epc_execution` `e`
WHERE `e`.`updated_at` < (NOW() - INTERVAL 35 MINUTE);

-- M5 multi-table UPDATE ... JOIN, with the column qualified to avoid 1052
UPDATE `users` JOIN `orders` ON `orders`.`user_id` = `users`.`id`
SET `users`.`name` = ?
WHERE `orders`.`total` > ?;

-- M6 COUNT(*) FILTER emulated as SUM(CASE WHEN ...)
SELECT `s`.`id`,
       SUM(CASE WHEN `e`.`outcome` = 'pass' THEN 1 ELSE 0 END) AS `pass_cnt`,
       COUNT(DISTINCT `e`.`service_id`) AS `service_cnt`
FROM `scenario` `s`
LEFT JOIN `execution` `e` ON `e`.`scenario_id` = `s`.`id`
WHERE `s`.`env` = ?
GROUP BY `s`.`id`;

-- M7 INSERT IGNORE
INSERT IGNORE INTO `service_host` (`host`, `active`) VALUES (?, ?);

-- M8 json column access + aggregate with ORDER BY/SEPARATOR
SELECT `j`.`payload` ->> '$.status' AS `status`,
       GROUP_CONCAT(`j`.`id` ORDER BY `j`.`created_at` ASC SEPARATOR ',') AS `ids`
FROM `epc_execution` `j`
WHERE `j`.`payload` ->> '$.status' = ?
GROUP BY `j`.`payload` ->> '$.status';

-- M9 FOR UPDATE SKIP LOCKED (8.0+)
SELECT `d`.`id`
FROM `datatest` `d`
WHERE `d`.`status` = 'ready'
ORDER BY `d`.`created_at`
LIMIT 1
FOR UPDATE SKIP LOCKED;
