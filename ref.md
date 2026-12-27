# Reference SQL per construct

Statements harvested from the engines' own regression suites by
`go run ./cmd/sqlcorpus`; they are local only and never committed. Each one
is a statement the engine itself tests, which makes it a fair target for the
builder node named next to it.

24546 statements across 123 constructs.

## Implemented constructs

### `agg.array_agg`

- status: `implemented`
- node: `ArrayAgg`
- catalog dialects: postgresql
- corpus statements: 49

#### postgresql (49)

```sql
select array_agg(distinct val) from (select null as val from generate_series(1, 2));
```

```sql
select array_agg(a order by b) from (values (1,4),(2,3),(3,1),(4,2)) v(a,b);
```

```sql
select array_agg(a order by a) from (values (1,4),(2,3),(3,1),(4,2)) v(a,b);
```

### `agg.avg`

- status: `implemented`
- node: `Avg`
- catalog dialects: postgresql, mysql, sqlite, oracle12, oracle11
- corpus statements: 242

#### mysql (160)

```sql
select sum(all a),count(all a),avg(all a),std(all a),variance(all a),bit_or(all a),bit_and(all a),min(all a),max(all a),min(all c),max(all c) from t1;
```

```sql
select grp, sum(a),count(a),avg(a),std(a),variance(a),bit_or(a),bit_and(a),min(a),max(a),min(c),max(c) from t1 group by grp;
```

```sql
select grp, sum(a)+count(a)+avg(a)+std(a)+variance(a)+bit_or(a)+bit_and(a)+min(a)+max(a)+min(c)+max(c) as sum from t1 group by grp;
```

#### postgresql (36)

```sql
SELECT avg(four) AS avg_1 FROM onek;
```

```sql
SELECT avg(a) AS avg_32 FROM aggtest WHERE a < 100;
```

```sql
SELECT avg(b)::numeric(10,3) AS avg_107_943 FROM aggtest;
```

#### sqlite (46)

```sql
SELECT min(n),min(log),max(n),max(log),sum(n),sum(log),avg(n),avg(log) FROM t1;
```

```sql
SELECT max(n)/avg(n), max(log)/avg(log) FROM t1;
```

```sql
SELECT log, avg(n) FROM t1 GROUP BY log ORDER BY log;
```

### `agg.bool`

- status: `implemented`
- node: `BoolAnd / BoolOr`
- catalog dialects: postgresql
- corpus statements: 6

#### postgresql (6)

```sql
SELECT BOOL_AND(b1) AS "n", BOOL_OR(b3) AS "n" FROM bool_test;
```

```sql
SELECT BOOL_AND(b1) AS "f", BOOL_AND(b2) AS "t", BOOL_AND(b3) AS "f", BOOL_AND(b4) AS "n", BOOL_AND(NOT b2) AS "f", BOOL_AND(NOT b3) AS "t" FROM bool_test;
```

```sql
SELECT BOOL_OR(b1) AS "t", BOOL_OR(b2) AS "t", BOOL_OR(b3) AS "f", BOOL_OR(b4) AS "n", BOOL_OR(NOT b2) AS "f", BOOL_OR(NOT b3) AS "t" FROM bool_test;
```

### `agg.count`

- status: `implemented`
- node: `Count / CountStar`
- catalog dialects: postgresql, mysql, sqlite, oracle12, oracle11
- corpus statements: 1186

#### mysql (475)

```sql
SELECT COUNT(*) = 1 FROM information_schema.processlist WHERE state = "Waiting for table metadata lock" AND info = "ALTER TABLE t1 DISABLE KEYS";
```

```sql
SELECT COUNT(*) = 1 FROM information_schema.processlist WHERE state = "Waiting for table metadata lock" AND info = "ALTER TABLE t1 DISCARD TABLESPACE";
```

```sql
SELECT COUNT(*) = 1 FROM information_schema.processlist WHERE state = "Waiting for table metadata lock" AND info = "ALTER TABLE t1 IMPORT TABLESPACE";
```

#### postgresql (369)

```sql
SELECT count(*), sum(x), regr_sxx(y,x), sum(y),regr_syy(y,x), regr_sxy(y,x) FROM regr_test WHERE x IN (10,20,30,80);
```

```sql
SELECT count(*), sum(x), regr_sxx(y,x), sum(y),regr_syy(y,x), regr_sxy(y,x) FROM regr_test;
```

```sql
SELECT count(*), sum(x), regr_sxx(y,x), sum(y),regr_syy(y,x), regr_sxy(y,x) FROM regr_test WHERE x IN (10,20,30);
```

#### sqlite (342)

```sql
SELECT count(*) FROM (SELECT 111 AS x UNION ALL SELECT 222) LEFT JOIN (SELECT c+333 AS y FROM t1) ON x=y;
```

```sql
SELECT count(*) FROM (SELECT c+333 AS y FROM t1) RIGHT JOIN (SELECT 111 AS x UNION ALL SELECT 222) ON x=y;
```

```sql
SELECT count(*) FROM v0 LEFT JOIN t0 ON v0.c0;
```

### `agg.count_distinct`

- status: `implemented`
- node: `CountDistinct`
- catalog dialects: postgresql, mysql, sqlite, oracle12, oracle11
- corpus statements: 65

#### mysql (54)

```sql
CREATE TABLE t3 SELECT t1.dsc,COUNT(DISTINCT t2.id) AS countOfRuns FROM t1 LEFT JOIN t2 ON (t1.id=t2.id) GROUP BY t1.id;
```

```sql
select count(distinct x,y) from t1;
```

```sql
select count(distinct concat(x,y)) from t1;
```

#### postgresql (9)

```sql
SELECT count(DISTINCT four) AS cnt_4 FROM onek;
```

```sql
create view v_pagg_test AS select y, min(t) AS tmin,max(t) AS tmax,count(distinct t) AS tndistinct, min(b) AS bmin,max(b) AS bmax,count(distinct b) AS bndistinct, min(a) AS amin,max(a) AS amax,count(distinct a) AS andistinct, min(aa) AS aamin,max(aa) AS aamax,count(distinct aa) AS aandistinct from ( select y, unnest(regexp_split_to_array(a1.t, ','))::int AS t, unnest(regexp_split_to_array(a1.b::text, ',')) AS b, unnest(a1.a) AS a, unnest(a1.aa) AS aa from ( select y, string_agg(x::text, ',') AS t, string_agg(x::text::bytea, ',') AS b, array_agg(x) AS a, array_agg(ARRAY[x]) AS aa from pagg_test group by y ) a1 ) a2 group by y;
```

```sql
explain (costs off, verbose) select count(distinct not_null_col) from agg_simplify;
```

#### sqlite (2)

```sql
SELECT count(distinct a) FILTER (WHERE b='odd') FROM t1;
```

```sql
WITH RECURSIVE c(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM c WHERE x<5) SELECT count(DISTINCT x) OVER (ORDER BY x) FROM c;
```

### `agg.filter`

- status: `implemented`
- node: `Aggregate.Filter`
- catalog dialects: postgresql, mysql, sqlite, oracle12, oracle11
- corpus statements: 164

#### postgresql (27)

```sql
explain (costs off) select sum(two order by two) filter (where two > 1) from tenk1;
```

```sql
explain (costs off) select string_agg(distinct f1, ',') filter (where length(f1) > 1) from varchar_tbl;
```

```sql
explain (costs off) select string_agg(distinct f1::varchar(2), ',') filter (where length(f1) > 1) from varchar_tbl;
```

#### sqlite (137)

```sql
SELECT x, lag(x) FILTER (WHERE (x%2)=0) OVER w FROM t1 WINDOW w AS (ORDER BY x);
```

```sql
SELECT emp, region, ( SELECT sum(total) FILTER (WHERE sales.emp!=outer.emp) OVER ( ORDER BY total RANGE BETWEEN UNBOUNDED PRECEDING AND UNBOUNDED FOLLOWING ) FROM sales ) FROM sales AS outer;
```

```sql
SELECT COUNT(*) FROM t0, t1 WHERE (SELECT AVG(0) FILTER(WHERE t1.c1));
```

### `agg.grouping`

- status: `implemented`
- node: `Grouping`
- catalog dialects: postgresql, mysql, oracle12, oracle11
- corpus statements: 53

#### mysql (2)

```sql
SELECT DISTINCT f1 FROM t1 GROUP BY f1 WITH ROLLUP ORDER BY f1, ANY_VALUE(GROUPING(f1));
```

```sql
SELECT sex, AVG(id) FROM t1 GROUP BY sex WITH ROLLUP HAVING (sex='M' OR sex IS NULL) AND AVG(id)=3.0 ORDER BY GROUPING(sex), sex;
```

#### postgresql (51)

```sql
select a, b, grouping(a,b), sum(v), count(*), max(v) from gstest1 group by rollup (a,b);
```

```sql
select a, b, grouping(a,b), sum(v), count(*), max(v) from gstest1 group by rollup (a,b) order by a,b;
```

```sql
select a, b, grouping(a,b), sum(v), count(*), max(v) from gstest1 group by rollup (a,b) order by b desc, a;
```

### `agg.json_agg`

- status: `implemented`
- node: `JSONAgg`
- catalog dialects: postgresql, mysql, sqlite, oracle12
- corpus statements: 6

#### postgresql (6)

```sql
SELECT json_agg(q) FROM ( SELECT $$a$$ || x AS b, y AS c, ARRAY[ROW(x.*,ARRAY[1,2,3]), ROW(y.*,ARRAY[4,5,6])] AS z FROM generate_series(1,2) x, generate_series(4,5) y) q;
```

```sql
SELECT json_agg(q ORDER BY x, y) FROM rows q;
```

```sql
SELECT json_agg(q ORDER BY x NULLS FIRST, y) FROM rows q;
```

### `agg.max`

- status: `implemented`
- node: `Max`
- catalog dialects: postgresql, mysql, sqlite, oracle12, oracle11
- corpus statements: 580

#### mysql (192)

```sql
select max(case col when 1 then val else null end) as color from t1 group by `row`;
```

```sql
select id+0 as a,max(id),concat(facility) as b from t1 group by a order by b desc,a;
```

