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
SELECT l.product_id,l.quantity,l.packed,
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
ORDER BY id LIMIT 200 FOR UPDATE;

-- name: PickDetails :many
SELECT id,product_id,number,state FROM units WHERE business_id=$1 AND id=ANY(sqlc.arg(ids)::uuid[])
ORDER BY id LIMIT 10000;

-- name: Reservations :many
SELECT l.id AS line_id,j.id,j.name,j.first_day::text,j.last_day::text,l.product_id,l.quantity,
 ARRAY(SELECT u.number FROM packing_picks k JOIN units u ON u.business_id=k.business_id AND u.id=k.unit_id
 WHERE k.business_id=l.business_id AND k.line_id=l.id ORDER BY u.id)::integer[] AS numbers,
 ARRAY(SELECT u.state FROM packing_picks k JOIN units u ON u.business_id=k.business_id AND u.id=k.unit_id
 WHERE k.business_id=l.business_id AND k.line_id=l.id ORDER BY u.id)::text[] AS conditions
FROM jobs j JOIN packing_lines l ON l.business_id=j.business_id AND l.job_id=j.id
WHERE j.business_id=$1 AND j.id<>$2 AND j.state='confirmed'
AND j.first_day<=sqlc.arg(last_day)::text::date AND j.last_day>=sqlc.arg(first_day)::text::date
AND l.product_id=ANY(sqlc.arg(ids)::uuid[])
AND l.id>sqlc.arg(after_id)::uuid ORDER BY l.id LIMIT 500;
