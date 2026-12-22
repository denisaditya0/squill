-- O1 upsert: MERGE (the Oracle spelling of ON CONFLICT / ON DUPLICATE KEY)
MERGE INTO service_host t
USING (SELECT :1 AS host, :2 AS active FROM dual) s
ON (t.host = s.host)
WHEN MATCHED THEN UPDATE SET active = s.active
WHEN NOT MATCHED THEN INSERT (host, active) VALUES (s.host, s.active);

-- O2 11g pagination: no OFFSET, the builder wraps it in ROWNUM
SELECT * FROM (
    SELECT w.*, ROWNUM rn FROM (
        SELECT id, host FROM service_host ORDER BY id
    ) w WHERE ROWNUM <= 41
) WHERE rn > 21;

-- O3 12c+ pagination: OFFSET ... FETCH NEXT
SELECT "id", "host" FROM "service_host"
ORDER BY "id" DESC
OFFSET 40 ROWS FETCH NEXT 20 ROWS ONLY;

-- O4 TO_DATE: the format is a literal, the value is bound
UPDATE rpm_subscriber
SET l9_init_bal_date = TO_DATE(:1, 'YYYY-MM-DD')
WHERE msisdn = :2;

-- O5 WITH TIES is not LIMIT: it can return more rows than requested
SELECT "id" FROM "service_host"
ORDER BY "id" ASC
FETCH FIRST 10 ROWS WITH TIES;
