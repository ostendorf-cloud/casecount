-- SPDX-License-Identifier: Elastic-2.0
-- name: LockWarehouse :one
SELECT id FROM businesses WHERE id=$1 FOR NO KEY UPDATE;

-- name: AddLocation :one
INSERT INTO locations(business_id,name) VALUES($1,$2) RETURNING id,name;

-- name: Locations :many
SELECT id,name FROM locations WHERE business_id=$1 AND id>$2 ORDER BY id LIMIT $3;

-- name: Location :one
SELECT id FROM locations WHERE business_id=$1 AND id=$2;

-- name: Designate :one
INSERT INTO containers(business_id,unit_id,kind) VALUES($1,$2,$3) RETURNING unit_id,kind;

-- name: Containers :many
SELECT unit_id,kind FROM containers WHERE business_id=$1 AND unit_id>$2 ORDER BY unit_id LIMIT $3;

-- name: Receipt :one
SELECT id,request=sqlc.arg(payload)::jsonb AS identical FROM movements WHERE business_id=$1 AND client_id=$2;

-- name: AcceptMove :one
INSERT INTO movements(business_id,client_id,created_by,action,request) VALUES($1,$2,$3,$4,$5) RETURNING id;

-- name: RecordMove :exec
INSERT INTO movement_units(business_id,movement_id,unit_id,revision,destination,parent_id,location_id,job_id,outcome)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9);

-- name: History :many
SELECT m.id,m.action,m.created_at,v.revision,v.destination,v.parent_id,v.location_id,v.job_id,v.outcome
FROM movement_units v JOIN movements m ON m.business_id=v.business_id AND m.id=v.movement_id
WHERE v.business_id=$1 AND v.unit_id=$2 AND m.id>$3 ORDER BY m.id LIMIT $4;

-- name: Outstanding :many
SELECT u.product_id,count(*)::integer AS amount FROM last_moves v JOIN units u ON u.business_id=v.business_id AND u.id=v.unit_id
WHERE v.business_id=$1 AND v.job_id=$2 AND v.destination IN ('out','missing')
GROUP BY u.product_id;

-- name: Positions :many
WITH RECURSIVE edges AS MATERIALIZED (
 SELECT unit_id,parent_id FROM last_moves WHERE business_id=sqlc.arg(business_id) AND parent_id IS NOT NULL
), tree AS (
 SELECT unnest(sqlc.arg(roots)::uuid[]) AS uid
 UNION
 SELECT v.unit_id FROM edges v JOIN tree t ON t.uid=v.parent_id
), selected AS (
 SELECT u.id FROM units u LEFT JOIN last_moves v ON v.business_id=u.business_id AND v.unit_id=u.id
 WHERE u.business_id=sqlc.arg(business_id) AND u.id>sqlc.arg(after_id)
 AND (sqlc.arg(all_units)::boolean OR u.id IN (SELECT uid FROM tree) OR u.id=sqlc.narg(target)::uuid)
 AND (sqlc.narg(job)::uuid IS NULL OR (v.job_id=sqlc.narg(job) AND v.destination IN ('out','missing')))
 ORDER BY u.id LIMIT sqlc.arg(page_size)
), chain AS (
 SELECT s.id AS uid,s.id AS ancestor,0 AS depth FROM selected s
 WHERE NOT sqlc.arg(target_parents_only)::boolean OR s.id=sqlc.narg(target)::uuid
 UNION ALL
 SELECT a.uid,v.parent_id,a.depth+1 FROM chain a JOIN edges v ON v.unit_id=a.ancestor
), ancestry AS (
 SELECT uid,array_agg(ancestor ORDER BY depth) AS parents FROM chain WHERE depth>0 GROUP BY uid
)
SELECT u.id,u.product_id,u.number,u.state,p.name,coalesce(c.kind,'')::text AS kind,
 coalesce(v.destination,'warehouse')::text AS destination,coalesce(v.outcome,'none')::text AS outcome,
 coalesce(v.revision,0)::bigint AS revision,v.parent_id,v.location_id,v.job_id,
 coalesce(a.parents,'{}')::uuid[] AS parents,
 concat(coalesce(v.revision,0),':',u.state,':',c.kind)::text AS version
FROM selected s JOIN units u ON u.id=s.id AND u.business_id=sqlc.arg(business_id)
JOIN products p ON p.business_id=u.business_id AND p.id=u.product_id
LEFT JOIN ancestry a ON a.uid=u.id
LEFT JOIN containers c ON c.business_id=u.business_id AND c.unit_id=u.id
LEFT JOIN last_moves v ON v.business_id=u.business_id AND v.unit_id=u.id
ORDER BY u.id;
