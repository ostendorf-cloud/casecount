-- SPDX-License-Identifier: Elastic-2.0
-- name: Pending :one
SELECT pending(sqlc.arg(address)::text)::boolean;

-- name: SignIn :exec
SELECT sign_in(sqlc.arg(person)::uuid,sqlc.arg(address)::text,sqlc.arg(display_name)::text);

-- name: Businesses :many
SELECT b.id,b.name,m.role FROM businesses b JOIN business_members m ON m.business_id=b.id ORDER BY b.id LIMIT 100;

-- name: Business :one
SELECT role FROM business_members WHERE business_id=$1 AND public.active_user();

-- name: TryLockBusiness :one
SELECT id FROM businesses WHERE id=$1 FOR UPDATE NOWAIT;

-- name: LockBusiness :one
SELECT id FROM businesses WHERE id=$1 FOR UPDATE;

-- name: Products :many
SELECT p.id,p.name,p.manufacturer,p.category,p.description,p.tracking,p.archived_at,p.rentable,p.day_rate_cents,
 CASE WHEN p.tracking='unit' THEN u.owned ELSE c.total END::bigint AS owned,
 CASE WHEN p.tracking='unit' THEN u.usable ELSE c.total END::bigint AS usable
FROM products p
CROSS JOIN LATERAL (
 SELECT count(*) FILTER(WHERE state <> 'retired') AS owned,
 count(*) FILTER(WHERE state='ready') AS usable FROM units
 WHERE business_id=p.business_id AND product_id=p.id
) u
CROSS JOIN LATERAL (
 SELECT coalesce(sum(delta),0)::bigint AS total FROM stock_changes
 WHERE business_id=p.business_id AND product_id=p.id
) c
WHERE p.business_id=$1 AND p.id>sqlc.arg(after_id)::uuid
AND (coalesce(cardinality(sqlc.arg(ids)::uuid[]),0)=0 OR p.id=ANY(sqlc.arg(ids)))
AND (sqlc.narg(target)::uuid IS NULL OR p.id=sqlc.narg(target))
AND (cardinality(sqlc.arg(ids))>0 OR sqlc.narg(target)::uuid IS NOT NULL OR (p.archived_at IS NOT NULL)=sqlc.arg(archived)::boolean)
AND (sqlc.arg(kind)::text='' OR p.tracking=sqlc.arg(kind))
AND (strpos(lower(p.name),lower(sqlc.arg(search)::text))>0 OR strpos(lower(p.manufacturer),lower(sqlc.arg(search)))>0 OR strpos(lower(p.category),lower(sqlc.arg(search)))>0)
ORDER BY p.id LIMIT sqlc.arg(page_size);

-- name: CreateProduct :one
INSERT INTO products(business_id,name,manufacturer,category,description,tracking,rentable,day_rate_cents)
VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id;

-- name: LockProduct :one
SELECT id,tracking,archived_at FROM products WHERE business_id=$1 AND id=$2 FOR UPDATE;

-- name: EditProduct :exec
UPDATE products SET rentable=coalesce(sqlc.narg(rentable),rentable),day_rate_cents=coalesce(sqlc.narg(day_rate_cents),day_rate_cents),name=coalesce(sqlc.narg(name),name),manufacturer=coalesce(sqlc.narg(manufacturer),manufacturer),
category=coalesce(sqlc.narg(category),category),description=coalesce(sqlc.narg(description),description),
tracking=coalesce(sqlc.narg(tracking),tracking),updated_at=now()
WHERE business_id=$1 AND id=$2;

-- name: Archive :exec
UPDATE products SET archived_at=CASE WHEN sqlc.arg(archive)::boolean THEN now() END,updated_at=now() WHERE business_id=$1 AND id=$2;

-- name: Allocate :one
UPDATE businesses SET next_unit_number=next_unit_number+sqlc.arg(amount)::integer,updated_at=now()
WHERE id=$1 RETURNING next_unit_number;

-- name: AddUnits :exec
INSERT INTO units(business_id,product_id,number) SELECT $1,$2,generate_series(sqlc.arg(first_number)::integer,sqlc.arg(last_number)::integer);

-- name: Units :many
SELECT id,number,serial_number,note,state FROM units WHERE business_id=$1 AND product_id=$2 AND id>$3 ORDER BY id LIMIT $4;

-- name: LockUnitProduct :one
SELECT p.id FROM products p JOIN units u ON u.business_id=p.business_id AND u.product_id=p.id
WHERE u.business_id=$1 AND u.id=$2 FOR UPDATE OF p;

-- name: LockUnit :one
SELECT u.state,p.archived_at FROM units u
JOIN products p ON p.business_id=u.business_id AND p.id=u.product_id
WHERE u.business_id=$1 AND u.id=$2 FOR UPDATE OF p,u;

-- name: EditUnit :one
UPDATE units SET serial_number=coalesce(sqlc.narg(serial_number),serial_number),note=coalesce(sqlc.narg(note),note),
state=coalesce(sqlc.narg(state),state),updated_at=now() WHERE business_id=$1 AND id=$2 RETURNING product_id;

-- name: Change :exec
INSERT INTO stock_changes(business_id,product_id,delta,reason,note,created_by) VALUES($1,$2,$3,$4,$5,sqlc.arg(created_by)::uuid);

-- name: Changes :many
SELECT id,delta,reason,note,created_by,created_at FROM stock_changes WHERE business_id=$1 AND product_id=$2 AND id>$3 ORDER BY id LIMIT $4;

-- name: UserName :one
SELECT name FROM users WHERE id=$1;

-- name: Members :many
SELECT members(sqlc.arg(business)::uuid,sqlc.arg(after_id)::uuid)::jsonb;

-- name: MembershipChange :one
SELECT change_membership(sqlc.arg(business)::uuid,sqlc.arg(person)::uuid,sqlc.arg(new_role)::text)::text;

-- name: Recipient :one
SELECT recipient(sqlc.arg(business)::uuid,sqlc.arg(address)::text)::uuid;

-- name: InvitationEmails :one
SELECT invitation_emails(sqlc.arg(business)::uuid,sqlc.arg(ids)::uuid[])::jsonb;

-- name: GrantInvitation :exec
SELECT grant_invitation(sqlc.arg(invitation)::uuid,sqlc.arg(person)::uuid,sqlc.arg(business)::uuid,sqlc.arg(member_role)::text,sqlc.arg(binding)::uuid);

-- name: CanDelete :one
SELECT can_delete(sqlc.arg(person)::uuid)::boolean;

-- name: CleanupAccount :exec
SELECT cleanup_account(sqlc.arg(person)::uuid);
