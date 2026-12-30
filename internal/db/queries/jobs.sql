-- SPDX-License-Identifier: Elastic-2.0
-- name: Jobs :many
SELECT id,name,state,first_day::text,last_day::text FROM jobs
WHERE business_id=$1 AND id>$2 ORDER BY id LIMIT $3;

-- name: LockJob :one
SELECT id,name,state,first_day::text,last_day::text,place,note,updated_at FROM jobs
WHERE business_id=$1 AND id=$2 FOR UPDATE;

-- name: NewJob :one
INSERT INTO jobs(business_id,name,first_day,last_day,place,note,state)
VALUES($1,$2,sqlc.arg(first_day)::text::date,sqlc.arg(last_day)::text::date,$3,$4,$5)
RETURNING id,updated_at;

-- name: SaveJob :one
UPDATE jobs SET name=$3,place=$4,note=$5,state=$6,first_day=sqlc.arg(first_day)::text::date,
 last_day=sqlc.arg(last_day)::text::date,updated_at=clock_timestamp()
WHERE business_id=$1 AND id=$2 RETURNING updated_at;

-- name: Lines :many
SELECT l.product_id,l.quantity,l.packed,l.discount_percent_permyriad,l.discount_amount_cents,l.discount_reason,
 ARRAY(SELECT unit_id FROM packing_picks WHERE business_id=l.business_id AND line_id=l.id ORDER BY unit_id)::uuid[] AS picks
FROM packing_lines l WHERE l.business_id=$1 AND l.job_id=$2 ORDER BY l.id LIMIT 101;

-- name: ClearLines :exec
DELETE FROM packing_lines WHERE business_id=$1 AND job_id=$2;

-- name: WriteLines :exec
WITH input AS (
 SELECT (v->>'product_id')::uuid AS product_id,(v->>'quantity')::integer AS quantity,
 (v->>'packed')::boolean AS packed,v->'picks' AS picks FROM jsonb_array_elements(sqlc.arg(lines)::jsonb) AS v
), added AS (
 INSERT INTO packing_lines(business_id,job_id,product_id,quantity,packed)
 SELECT $1,$2,product_id,quantity,packed FROM input RETURNING id,product_id
)
INSERT INTO packing_picks(business_id,line_id,product_id,unit_id)
SELECT $1,a.id,a.product_id,jsonb_array_elements_text(i.picks)::uuid FROM added a JOIN input i USING(product_id);

-- name: LockTypes :many
SELECT id FROM products WHERE business_id=$1 AND id=ANY(sqlc.arg(ids)::uuid[])
ORDER BY id LIMIT 1001 FOR UPDATE;

-- name: PickDetails :many
SELECT id,product_id,number,state FROM units WHERE business_id=$1 AND id=ANY(sqlc.arg(ids)::uuid[])
ORDER BY id LIMIT 10000;

-- name: Reservations :many
SELECT j.id,j.name,j.first_day::text,j.last_day::text,l.product_id,l.quantity,
 ARRAY(SELECT u.number FROM packing_picks k JOIN units u ON u.business_id=k.business_id AND u.id=k.unit_id
 WHERE k.business_id=l.business_id AND k.line_id=l.id ORDER BY u.id)::integer[] AS numbers,
 ARRAY(SELECT u.state FROM packing_picks k JOIN units u ON u.business_id=k.business_id AND u.id=k.unit_id
 WHERE k.business_id=l.business_id AND k.line_id=l.id ORDER BY u.id)::text[] AS conditions
FROM jobs j JOIN packing_lines l ON l.business_id=j.business_id AND l.job_id=j.id
WHERE j.business_id=$1 AND j.id<>$2 AND j.state='confirmed'
AND j.first_day<=sqlc.arg(last_day)::text::date AND j.last_day>=sqlc.arg(first_day)::text::date
AND l.product_id=ANY(sqlc.arg(ids)::uuid[])
AND (j.id,l.product_id)>(sqlc.arg(after_id)::uuid,sqlc.arg(after_product)::uuid)
ORDER BY j.id,l.product_id LIMIT 500;

-- name: ConflictPage :many
WITH limits AS (
 SELECT (v->>'id')::uuid AS pid,(v->>'capacity')::bigint AS capacity
 FROM jsonb_array_elements(sqlc.arg(capacities)::jsonb) v
), bookings AS (
 SELECT l.product_id AS pid,l.id AS lid,j.id AS jid,l.quantity,
 greatest(j.first_day,sqlc.arg(first_day)::text::date) AS lo,
 least(j.last_day,sqlc.arg(last_day)::text::date) AS hi
 FROM jobs j JOIN packing_lines l ON l.business_id=j.business_id AND l.job_id=j.id
 JOIN limits x ON x.pid=l.product_id
 WHERE j.business_id=sqlc.arg(business_id) AND j.id<>sqlc.arg(excluded)::uuid AND j.state='confirmed'
 AND j.first_day<=sqlc.arg(last_day)::text::date AND j.last_day>=sqlc.arg(first_day)::text::date
), physical AS (
 SELECT u.product_id AS pid,u.number,u.id AS uid,v.job_id AS jid,
 CASE WHEN v.destination='out' AND j.last_day<today.d THEN 'overdue' ELSE v.destination END AS reason,
 greatest(today.d,sqlc.arg(first_day)::text::date) AS lo,
 CASE WHEN v.destination='out' AND j.last_day>=today.d THEN least(j.last_day,sqlc.arg(last_day)::text::date)
 ELSE sqlc.arg(last_day)::text::date END AS hi,
 row_number() OVER (PARTITION BY u.product_id,v.job_id ORDER BY u.id) AS ordinal
 FROM last_moves v JOIN units u ON u.business_id=v.business_id AND u.id=v.unit_id
 JOIN limits x ON x.pid=u.product_id
 LEFT JOIN jobs j ON j.business_id=v.business_id AND j.id=v.job_id
 CROSS JOIN (SELECT (statement_timestamp() AT TIME ZONE 'UTC')::date AS d) today
 WHERE v.business_id=sqlc.arg(business_id) AND u.state='ready' AND v.destination IN ('out','missing','service')
 AND v.job_id IS DISTINCT FROM sqlc.arg(excluded)::uuid
), uncovered AS (
 SELECT p.pid,p.jid,p.lo,least(p.hi,b.lo-1) AS hi
 FROM physical p LEFT JOIN bookings b ON b.pid=p.pid AND b.jid=p.jid AND p.ordinal<=b.quantity
 UNION ALL
 SELECT p.pid,p.jid,greatest(p.lo,b.hi+1),p.hi
 FROM physical p JOIN bookings b ON b.pid=p.pid AND b.jid=p.jid AND p.ordinal<=b.quantity
), tracks AS (
 SELECT pid,jid,lo,hi,1 AS quantity,0 AS num,'shortage'::text AS kind FROM uncovered WHERE lo<=hi
 UNION ALL
 SELECT b.pid,b.jid,b.lo,b.hi,b.quantity,0 AS num,'shortage'::text AS kind FROM bookings b
 UNION ALL
 SELECT x.pid,NULL::uuid,sqlc.arg(first_day)::text::date,sqlc.arg(last_day)::text::date,0,0,'shortage' FROM limits x
 UNION ALL
 SELECT b.pid,b.jid,b.lo,b.hi,1,u.number,k.kind
 FROM bookings b JOIN packing_picks p ON p.business_id=sqlc.arg(business_id) AND p.line_id=b.lid
 JOIN units u ON u.business_id=p.business_id AND u.id=p.unit_id
 CROSS JOIN LATERAL (VALUES ('duplicate'),(u.state)) k(kind)
 WHERE (k.kind='duplicate' AND (sqlc.arg(equipment)::boolean OR u.id=ANY(sqlc.arg(picks)::uuid[])))
 OR (sqlc.arg(equipment)::boolean AND k.kind IN ('defective','retired'))
), changes AS (
 SELECT pid,num,kind,lo AS d,quantity AS delta FROM tracks
 UNION ALL
 SELECT pid,num,kind,hi+1,-quantity FROM tracks WHERE hi<sqlc.arg(last_day)::text::date
), totals AS (
 SELECT c.pid,c.num,c.kind,c.d,lead(c.d,1,sqlc.arg(last_day)::text::date+1) OVER w - 1 AS until_day,
 (sum(sum(c.delta)) OVER w)::bigint AS demand
 FROM changes c GROUP BY c.pid,c.num,c.kind,c.d
 WINDOW w AS (PARTITION BY c.pid,c.num,c.kind ORDER BY c.d)
), levels AS (
 SELECT t.pid,t.num,t.kind,t.d,t.until_day,t.demand,
 t.demand - CASE WHEN t.num=0 THEN x.capacity WHEN t.kind='duplicate' AND sqlc.arg(equipment)::boolean THEN 1 ELSE 0 END AS excess
 FROM totals t JOIN limits x ON x.pid=t.pid
), intervals AS (
 SELECT pid,num,kind,d,until_day,excess,
 min(d) FILTER (WHERE excess>0) OVER (PARTITION BY pid,num,kind ORDER BY d DESC) AS next_issue
 FROM levels
), contributors AS (
 SELECT DISTINCT b.pid,b.num,b.kind,b.jid,i.next_issue AS d
 FROM tracks b JOIN intervals i ON i.pid=b.pid AND i.num=b.num AND i.kind=b.kind AND i.d=b.lo
 WHERE i.next_issue<=b.hi AND b.jid IS NOT NULL
), conflicts AS (
 SELECT i.pid,i.num,i.kind,i.d,i.until_day,i.excess,c.jid,
 concat(i.pid,'/',i.kind,'/',i.num,'/',i.d,'/',c.jid) AS marker
 FROM intervals i LEFT JOIN contributors c USING(pid,num,kind,d)
 WHERE i.excess>0
 UNION ALL
 SELECT p.pid,p.number,p.reason,p.lo,p.hi,0,p.jid,
 concat(p.pid,'/',p.reason,'/',p.number,'/',p.lo,'/',p.jid)
 FROM physical p WHERE p.lo<=p.hi AND (sqlc.arg(equipment)::boolean OR p.uid=ANY(sqlc.arg(picks)::uuid[])
 OR EXISTS (SELECT FROM intervals i WHERE i.pid=p.pid AND i.num=0 AND i.excess>0 AND i.d<=p.hi AND i.until_day>=p.lo))
), ranked AS (
 SELECT f.pid,f.num,f.kind,f.d,f.until_day,f.excess,f.jid,f.marker,
 row_number() OVER (PARTITION BY f.pid ORDER BY f.marker COLLATE "C") AS seq
 FROM conflicts f WHERE f.pid::text<>split_part(sqlc.arg(cursor_key)::text,'/',1) OR f.marker COLLATE "C">sqlc.arg(cursor_key)::text
), peaks AS (
 SELECT pid,max(demand) AS peak FROM totals WHERE num=0 GROUP BY pid
)
SELECT a.pid::uuid AS product_id,a.peak::bigint AS peak,coalesce(r.num,0)::integer AS number,
 coalesce(r.kind,'')::text AS kind,coalesce(r.d::text,'')::text AS starts,coalesce(r.until_day::text,'')::text AS ends,
 coalesce(r.excess,0)::bigint AS missing,coalesce(r.marker,'')::text AS marker,
 coalesce(j.id,'00000000-0000-0000-0000-000000000000'::uuid)::uuid AS job_id,
 coalesce(j.name,'')::text AS job_name,coalesce(j.first_day::text,'')::text AS job_first,coalesce(j.last_day::text,'')::text AS job_last
FROM peaks a LEFT JOIN ranked r ON r.pid=a.pid AND r.seq<=101
LEFT JOIN jobs j ON j.business_id=sqlc.arg(business_id) AND j.id=r.jid
ORDER BY a.pid,r.seq LIMIT 10100;

-- name: PhysicalInputs :many
SELECT u.id,u.product_id,v.revision,v.destination,v.job_id,coalesce(j.name,'')::text AS name,coalesce(j.first_day::text,'')::text AS first_day,coalesce(j.last_day::text,'')::text AS last_day,
 (statement_timestamp() AT TIME ZONE 'UTC')::date::text AS today
FROM last_moves v JOIN units u ON u.business_id=v.business_id AND u.id=v.unit_id
LEFT JOIN jobs j ON j.business_id=v.business_id AND j.id=v.job_id
WHERE v.business_id=$1 AND u.id>$2 AND u.product_id=ANY(sqlc.arg(ids)::uuid[]) AND u.state='ready'
 AND v.destination IN ('service','out','missing') AND v.job_id IS DISTINCT FROM sqlc.arg(excluded)::uuid
ORDER BY u.id LIMIT 500;

-- name: QuoteJob :one
SELECT name,state,updated_at,(last_day-first_day+1)::integer AS days,chargeable_days,
 local_customer_id,remote_server,remote_business,remote_customer,
 discount_percent_permyriad,discount_amount_cents,discount_reason
FROM jobs WHERE business_id=$1 AND id=$2 FOR UPDATE;

-- name: RentalLines :many
SELECT l.product_id,l.quantity,p.name,p.rentable,p.day_rate_cents,
 l.discount_percent_permyriad,l.discount_amount_cents,l.discount_reason
FROM packing_lines l JOIN products p ON p.business_id=l.business_id AND p.id=l.product_id
WHERE l.business_id=$1 AND l.job_id=$2 ORDER BY p.id LIMIT 101 FOR UPDATE OF p;

-- name: SetQuote :one
UPDATE jobs SET chargeable_days=$3,local_customer_id=$4,remote_server=$5,remote_business=$6,remote_customer=$7,
 discount_percent_permyriad=$8,discount_amount_cents=$9,discount_reason=$10,updated_at=clock_timestamp()
WHERE business_id=$1 AND id=$2 RETURNING updated_at;

-- name: SetDiscounts :one
WITH changes AS (
 SELECT (v->>'product_id')::uuid AS product_id,v->'discount' AS discount
 FROM jsonb_array_elements(sqlc.arg(discounts)::jsonb) AS v
), updated AS (
 UPDATE packing_lines l SET
 discount_percent_permyriad=(c.discount->>'percent_permyriad')::integer,
 discount_amount_cents=(c.discount->>'amount_cents')::bigint,
 discount_reason=c.discount->>'reason'
 FROM packing_lines p LEFT JOIN changes c ON c.product_id=p.product_id
 WHERE l.business_id=$1 AND l.job_id=$2 AND p.business_id=l.business_id AND p.id=l.id
 AND (c.product_id IS NOT NULL OR l.discount_reason IS NOT NULL)
 RETURNING l.discount_reason
)
SELECT count(discount_reason) FROM updated;

-- name: Customers :many
SELECT id,name,address,email FROM local_customers WHERE business_id=$1 AND id>$2
AND strpos(lower(name),lower(sqlc.arg(search)::text))>0 ORDER BY id LIMIT $3;

-- name: Customer :one
SELECT id,name,address,email FROM local_customers WHERE business_id=$1 AND id=$2;

-- name: NewCustomer :one
INSERT INTO local_customers(business_id,name,address,email) VALUES($1,$2,$3,$4) RETURNING id,name,address,email;

-- name: EditCustomer :one
UPDATE local_customers SET name=$3,address=$4,email=$5,updated_at=clock_timestamp()
WHERE business_id=$1 AND id=$2 RETURNING id,name,address,email;

-- name: Attempt :one
SELECT id,business_id,created_at,updated_at,job_id,destination,remote_business,request_key,snapshot,state,detail,remote_quote FROM quote_handovers WHERE business_id=$1 AND job_id=$2;

-- name: ReserveQuote :one
INSERT INTO quote_handovers(business_id,job_id,destination,remote_business,request_key,snapshot,state)
VALUES($1,$2,$3,$4,$5,$6,'pending')
ON CONFLICT(business_id,job_id) DO UPDATE SET destination=$3,remote_business=$4,request_key=$5,snapshot=$6,
 state='pending',detail=NULL,updated_at=clock_timestamp() WHERE quote_handovers.state='rejected'
RETURNING id,business_id,created_at,updated_at,job_id,destination,remote_business,request_key,snapshot,state,detail,remote_quote;

-- name: FinishQuote :exec
UPDATE quote_handovers SET state=$4,remote_quote=$5,detail=$6,updated_at=clock_timestamp()
WHERE business_id=$1 AND job_id=$2 AND request_key=$3 AND state IN ('pending','uncertain')
 AND (state='pending' OR $4='succeeded' OR (detail IS DISTINCT FROM 'quote_gone' AND $6='quote_gone'));
