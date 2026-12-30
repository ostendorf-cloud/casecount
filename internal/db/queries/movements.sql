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

-- name: ShareWarehouse :one
SELECT id FROM businesses WHERE id=$1 FOR SHARE;

-- name: ParentLinks :many
SELECT unit_id,parent_id FROM last_moves WHERE business_id=$1 AND parent_id IS NOT NULL;

-- name: HasContents :one
SELECT EXISTS(SELECT 1 FROM last_moves WHERE business_id=$1 AND parent_id=$2);

-- name: Positions :many
SELECT u.id,u.product_id,u.number,u.state,p.name,coalesce(c.kind,'')::text AS kind,
 coalesce(v.destination,'warehouse')::text AS destination,coalesce(v.outcome,'none')::text AS outcome,
 coalesce(v.revision,0)::bigint AS revision,v.parent_id,v.location_id,v.job_id,
 concat(coalesce(v.revision,0),':',u.state,':',c.kind)::text AS version
FROM units u
JOIN products p ON p.business_id=u.business_id AND p.id=u.product_id
LEFT JOIN containers c ON c.business_id=u.business_id AND c.unit_id=u.id
LEFT JOIN last_moves v ON v.business_id=u.business_id AND v.unit_id=u.id
WHERE u.business_id=sqlc.arg(business_id) AND u.id>sqlc.arg(after_id)
AND (sqlc.arg(all_units)::boolean OR u.id=ANY(sqlc.arg(ids)::uuid[]))
AND (sqlc.narg(job)::uuid IS NULL OR (v.job_id=sqlc.narg(job) AND v.destination IN ('out','missing')))
ORDER BY u.id LIMIT sqlc.arg(page_size);
