-- P1 DISTINCT ON + matching ORDER BY
SELECT DISTINCT ON (d.br_id) d.br_id, d.id, d.created_at
FROM datatest d
WHERE d.status = $1
ORDER BY d.br_id, d.created_at DESC;

-- P2 COUNT(*) FILTER + P3 COUNT(DISTINCT)
SELECT s.id,
       COUNT(*) FILTER (WHERE e.outcome = 'pass') AS pass_cnt,
       COUNT(DISTINCT e.service_id) AS service_cnt
FROM scenario s
LEFT JOIN execution e ON e.scenario_id = s.id
WHERE ($1 = '' OR s.env = $1)
GROUP BY s.id;

-- P4 EXTRACT EPOCH + interval arithmetic (fragment: the interval leaf)
SELECT EXTRACT(EPOCH FROM (now() - ($1 || ' days')::interval)) AS age_seconds
FROM recap r
WHERE r.id = $2;

-- P5 array subscript on an ordered aggregate
SELECT (array_agg(e.name ORDER BY e.rank))[1] AS first_name
FROM execution e
WHERE e.scenario_id = $1;

-- P6 jsonb access + json_agg with ORDER BY
SELECT j.status,
       json_agg(json_build_object('id', j.id, 'at', j.created_at) ORDER BY j.created_at) AS items
FROM epc_execution j
WHERE j.payload ->> 'status' = $1
GROUP BY j.status;

-- P7 set-returning function in FROM, selecting its output column
SELECT scenario_name, COUNT(*)
FROM bau_execution, jsonb_array_elements_text(bau_execution.scenarios) AS scenario_name
GROUP BY scenario_name;

-- P8 recursive CTE (fragment: the depth arithmetic leaf)
WITH RECURSIVE tree AS (
    SELECT n.id, n.parent_id, 1 AS depth FROM nodes n WHERE n.parent_id IS NULL
    UNION ALL
    SELECT n.id, n.parent_id, t.depth + 1 FROM nodes n JOIN tree t ON n.parent_id = t.id
)
SELECT id, depth FROM tree WHERE depth <= $1;

-- P9 upsert with a predicate on the update
INSERT INTO service_host (host, active) VALUES ($1, true)
ON CONFLICT (host) DO UPDATE SET active = EXCLUDED.active WHERE service_host.active IS DISTINCT FROM EXCLUDED.active;

-- P10 lock without blocking
SELECT id FROM datatest
WHERE status = 'ready'
ORDER BY created_at
FOR UPDATE SKIP LOCKED;

-- P11 optional filter idiom (binds the value twice)
SELECT id FROM epc_execution
WHERE ($1 = '' OR br_id = $1 OR mpe_number ILIKE '%' || $1 || '%');

-- P12 data-modifying CTE: no node
WITH moved AS (
    UPDATE epc SET state = 'done' WHERE id = $1 RETURNING id
)
INSERT INTO epc_history (epc_id) SELECT id FROM moved;
