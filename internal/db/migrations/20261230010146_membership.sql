-- SPDX-License-Identifier: Elastic-2.0
-- +goose Up
ALTER TABLE business_members ADD COLUMN role text NOT NULL DEFAULT 'warehouse';
ALTER TABLE business_members ADD CONSTRAINT member_role CHECK (role IN ('owner','office','warehouse','read_only')) NOT VALID;
ALTER TABLE businesses ADD COLUMN owner_initialized boolean NOT NULL DEFAULT false;
ALTER TABLE businesses ADD COLUMN pending_owner text;
ALTER TABLE businesses ADD CONSTRAINT pending_setup CHECK (pending_owner IS NULL OR
 (owner_initialized AND pending_owner <> '' AND pending_owner = lower(btrim(pending_owner)))) NOT VALID;
ALTER TABLE users ADD COLUMN invitation_binding uuid NOT NULL DEFAULT gen_random_uuid();
REVOKE SELECT ON users,businesses FROM casecount_app;
GRANT SELECT(id,email,name,created_at,updated_at) ON users TO casecount_app;
GRANT SELECT(id,name,next_unit_number,created_at,updated_at) ON businesses TO casecount_app;
ALTER TABLE stock_changes ALTER COLUMN created_by DROP NOT NULL;
ALTER TABLE stock_changes DROP CONSTRAINT stock_changes_created_by_fkey;
ALTER TABLE stock_changes ADD CONSTRAINT stock_changes_created_by_fkey
 FOREIGN KEY(created_by) REFERENCES users ON DELETE SET NULL NOT VALID;
CREATE POLICY author ON stock_changes AS RESTRICTIVE FOR INSERT TO casecount_app
 WITH CHECK (created_by = nullif(current_setting('app.user_id',true),'')::uuid);

-- +goose StatementBegin
DO $$
BEGIN
 IF to_regnamespace('membership_saved') IS NOT NULL THEN
  UPDATE public.business_members m SET role=s.role FROM membership_saved.roles s
    WHERE m.id=s.id AND m.business_id=s.business_id AND m.user_id=s.user_id;
  UPDATE public.businesses b SET owner_initialized=s.owner_initialized,pending_owner=s.pending_owner
    FROM membership_saved.setup s WHERE b.id=s.id;
  UPDATE public.users u SET invitation_binding=s.invitation_binding FROM membership_saved.bindings s WHERE u.id=s.id;
  DELETE FROM public.users WHERE id IN (SELECT id FROM membership_saved.anonymous);
  DROP TABLE membership_saved.roles,membership_saved.setup,membership_saved.bindings,membership_saved.anonymous;
  DROP SCHEMA membership_saved;
 END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE business_members VALIDATE CONSTRAINT member_role;
ALTER TABLE businesses VALIDATE CONSTRAINT pending_setup;
ALTER TABLE stock_changes VALIDATE CONSTRAINT stock_changes_created_by_fkey;

-- +goose Down
DROP FUNCTION IF EXISTS public.invitation_emails(uuid,uuid[]),public.recipient(uuid,text),public.grant_invitation(uuid,uuid,uuid,text,uuid),
 public.pending(text),public.sign_in(uuid,text,text),public.initialize_owner(text),
 public.can_delete(uuid), public.cleanup_account(uuid),public.members(uuid,uuid),
 public.change_membership(uuid,uuid,text),public.is_owner(uuid),public.last_owner(uuid,uuid),public.active_user();
GRANT EXECUTE ON FUNCTION public.admit(uuid,text,text) TO casecount_app;
CREATE SCHEMA membership_saved;
REVOKE ALL ON SCHEMA membership_saved FROM PUBLIC,casecount_app,casecount_accounts;
CREATE TABLE membership_saved.roles AS SELECT id,business_id,user_id,role FROM business_members;
CREATE TABLE membership_saved.setup AS SELECT id,owner_initialized,pending_owner FROM businesses;
CREATE TABLE membership_saved.bindings AS SELECT id,invitation_binding FROM users;
CREATE TABLE membership_saved.anonymous AS SELECT uuidv7() AS id WHERE EXISTS(SELECT FROM stock_changes WHERE created_by IS NULL);
INSERT INTO users(id,email,name) SELECT id,'','Anonymous' FROM membership_saved.anonymous;
UPDATE stock_changes SET created_by=(SELECT id FROM membership_saved.anonymous) WHERE created_by IS NULL;
DROP POLICY author ON stock_changes;
ALTER TABLE stock_changes ALTER COLUMN created_by SET NOT NULL;
ALTER TABLE stock_changes DROP CONSTRAINT stock_changes_created_by_fkey;
ALTER TABLE stock_changes ADD CONSTRAINT stock_changes_created_by_fkey FOREIGN KEY(created_by) REFERENCES users NOT VALID;
ALTER TABLE stock_changes VALIDATE CONSTRAINT stock_changes_created_by_fkey;
ALTER TABLE users DROP COLUMN invitation_binding;
ALTER TABLE businesses DROP COLUMN pending_owner,DROP COLUMN owner_initialized;
ALTER TABLE business_members DROP COLUMN role;
REVOKE SELECT(id,email,name,created_at,updated_at) ON users FROM casecount_app;
REVOKE SELECT(id,name,next_unit_number,created_at,updated_at) ON businesses FROM casecount_app;
GRANT SELECT ON users,businesses TO casecount_app;
