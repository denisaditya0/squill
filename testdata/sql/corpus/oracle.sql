-- O1/O2 MERGE + ROWNUM pagination
MERGE INTO service_host t
USING (SELECT :1 AS host, :2 AS active FROM dual) s
ON (t.host = s.host)
WHEN MATCHED THEN UPDATE SET active = s.active
WHEN NOT MATCHED THEN INSERT (host, active) VALUES (s.host, s.active);

SELECT * FROM (
    SELECT w.*, ROWNUM rn FROM (
        SELECT id, host FROM service_host ORDER BY id
    ) w WHERE ROWNUM <= 41
) WHERE rn > 21;

-- O4 TO_DATE
SELECT id FROM recap WHERE created_at >= TO_DATE(:1, 'DD/MM/YYYY');