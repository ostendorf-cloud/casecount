-- SPDX-License-Identifier: Elastic-2.0
--
-- The rights on the schema accounts_go. The migration runs this file after every migration of
-- accounts-go, as the owner of the tables. It gives the same result each time it runs.
--
-- casecount_accounts serves the sign-in, which finds people by address, session or identity, so its
-- policy covers every row. No other role has a policy or a grant. casecount_app reads the inventory
-- and gets nothing here, and casecount_accounts gets nothing in the schema public.

REVOKE ALL ON SCHEMA accounts_go FROM PUBLIC, casecount_app;
REVOKE ALL ON ALL TABLES IN SCHEMA accounts_go FROM PUBLIC, casecount_app, casecount_accounts;
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM casecount_accounts;

-- docs/serve.sql of accounts-go. A new release that adds a table needs its grant here.
GRANT USAGE ON SCHEMA accounts_go TO casecount_accounts;
GRANT SELECT, INSERT, UPDATE, DELETE ON
    accounts_go.invitations, accounts_go.invitation_flows, accounts_go.invitation_acceptances,
    accounts_go.email_sign_ins, accounts_go.accounts, accounts_go.sessions, accounts_go.totp_enrollments,
    accounts_go.totp_recovery_codes, accounts_go.totp_challenges,
    accounts_go.passkey_credentials, accounts_go.account_mail_tokens,
    accounts_go.api_keys, accounts_go.deletion_challenges,
    accounts_go.credential_authorizations, accounts_go.oidc_returns, accounts_go.apple_refresh_tokens
    TO casecount_accounts;
GRANT SELECT, INSERT, DELETE ON accounts_go.passkey_ceremonies,
    accounts_go.oidc_identities, accounts_go.oidc_attempts TO casecount_accounts;
GRANT SELECT, INSERT, UPDATE ON accounts_go.account_deletions,
    accounts_go.account_profiles TO casecount_accounts;
GRANT SELECT, INSERT ON accounts_go.oidc_identity_emails TO casecount_accounts;
GRANT SELECT, UPDATE, DELETE ON accounts_go.microsoft_identity_imports TO casecount_accounts;

DO $$
DECLARE
    t record;
BEGIN
    FOR t IN
        SELECT c.oid, c.relname, c.relrowsecurity AND c.relforcerowsecurity AS forced
        FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'accounts_go' AND c.relkind IN ('r', 'p') AND c.relname <> 'accounts_go_version'
    LOOP
        IF NOT t.forced THEN
            EXECUTE format('ALTER TABLE accounts_go.%I ENABLE ROW LEVEL SECURITY', t.relname);
            EXECUTE format('ALTER TABLE accounts_go.%I FORCE ROW LEVEL SECURITY', t.relname);
        END IF;
        IF NOT EXISTS (SELECT 1 FROM pg_policy WHERE polrelid = t.oid AND polname = 'account_service') THEN
            EXECUTE format('CREATE POLICY account_service ON accounts_go.%I TO casecount_accounts USING (true) WITH CHECK (true)', t.relname);
        END IF;
    END LOOP;
END
$$;

REVOKE EXECUTE ON FUNCTION public.admit(uuid,text,text) FROM casecount_app;

CREATE OR REPLACE FUNCTION public.pending(address text) RETURNS boolean
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
 SELECT EXISTS(SELECT FROM public.businesses WHERE pending_owner=lower(address))
$$;

CREATE OR REPLACE FUNCTION public.sign_in(person uuid,address text,display_name text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE business uuid;
BEGIN
 IF NOT EXISTS(SELECT FROM accounts_go.accounts a WHERE a.id=person AND a.deleted_at IS NULL AND lower(a.email)=lower(address) FOR UPDATE) THEN
  RAISE EXCEPTION 'inactive account';
 END IF;
 UPDATE public.businesses SET pending_owner=NULL,updated_at=now() WHERE pending_owner=lower(address) RETURNING id INTO business;
 INSERT INTO public.users(id,email,name) VALUES(person,address,display_name)
 ON CONFLICT(id) DO UPDATE SET email=excluded.email,name=excluded.name,updated_at=now();
 IF business IS NOT NULL THEN
  INSERT INTO public.business_members(business_id,user_id,role) VALUES(business,person,'owner')
  ON CONFLICT(business_id,user_id) DO UPDATE SET role='owner',updated_at=now();
 END IF;
END $$;
REVOKE ALL ON FUNCTION public.pending(text),public.sign_in(uuid,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.pending(text),public.sign_in(uuid,text,text) TO casecount_app;

CREATE OR REPLACE FUNCTION public.initialize_owner(address text) RETURNS void
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE b record; person uuid;
BEGIN
 SELECT id,owner_initialized INTO STRICT b FROM public.businesses FOR UPDATE;
 IF b.owner_initialized THEN RETURN; END IF;
 IF address IS NULL OR address='' THEN RAISE EXCEPTION 'missing owner'; END IF;
 person:=(SELECT u.id FROM public.users u JOIN public.business_members m ON m.user_id=u.id
  WHERE m.business_id=b.id AND lower(u.email)=lower(address));
 UPDATE public.business_members SET role=CASE WHEN user_id=person THEN 'owner' ELSE 'warehouse' END,updated_at=now() WHERE business_id=b.id;
 UPDATE public.businesses SET owner_initialized=true,pending_owner=CASE WHEN person IS NULL THEN lower(address) END,updated_at=now() WHERE id=b.id;
END $$;
REVOKE ALL ON FUNCTION public.initialize_owner(text) FROM PUBLIC;

CREATE OR REPLACE FUNCTION public.is_owner(b uuid) RETURNS boolean
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
 SELECT EXISTS(SELECT FROM public.business_members m JOIN accounts_go.accounts a ON a.id=m.user_id
 WHERE m.business_id=b AND m.role='owner' AND a.deleted_at IS NULL
 AND m.user_id=nullif(current_setting('app.user_id',true),'')::uuid)
$$;

CREATE OR REPLACE FUNCTION public.members(b uuid,after_id uuid) RETURNS SETOF jsonb
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
 SELECT jsonb_build_object('id',u.id,'name',u.name,'email',u.email,'role',m.role)
 FROM public.business_members m JOIN public.users u ON u.id=m.user_id
 JOIN accounts_go.accounts a ON a.id=u.id AND a.deleted_at IS NULL
 WHERE m.business_id=b AND public.is_owner(b) AND u.id>after_id ORDER BY u.id LIMIT 101
$$;

CREATE OR REPLACE FUNCTION public.last_owner(b uuid,person uuid) RETURNS boolean
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
 SELECT EXISTS(SELECT FROM public.business_members WHERE business_id=b AND user_id=person AND role='owner')
 AND NOT EXISTS(SELECT FROM public.business_members m JOIN accounts_go.accounts a ON a.id=m.user_id
 WHERE m.business_id=b AND m.user_id<>person AND m.role='owner' AND a.deleted_at IS NULL)
$$;

CREATE OR REPLACE FUNCTION public.change_membership(b uuid,person uuid,new_role text) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
 PERFORM FROM public.businesses WHERE id=b FOR UPDATE;
 IF NOT public.is_owner(b) AND (new_role IS DISTINCT FROM '' OR person IS DISTINCT FROM nullif(current_setting('app.user_id',true),'')::uuid) THEN
  RETURN 'forbidden';
 END IF;
 IF new_role<>'owner' AND public.last_owner(b,person) THEN RETURN 'last_owner'; END IF;
 IF new_role='' THEN
  DELETE FROM public.business_members WHERE user_id=person AND business_id=b;
 ELSE
  UPDATE public.business_members SET role=new_role,updated_at=now() WHERE user_id=person AND business_id=b
   AND EXISTS(SELECT FROM accounts_go.accounts WHERE id=person AND deleted_at IS NULL);
 END IF;
 IF NOT FOUND THEN RETURN 'missing'; END IF;
 IF new_role='' THEN
  UPDATE public.users SET invitation_binding=gen_random_uuid(),updated_at=now() WHERE id=person;
 END IF;
 RETURN 'ok';
END $$;

CREATE OR REPLACE FUNCTION public.can_delete(person uuid) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
 PERFORM FROM public.businesses WHERE id IN (SELECT business_id FROM public.business_members WHERE user_id=person) ORDER BY id FOR UPDATE NOWAIT;
 RETURN NOT EXISTS(SELECT FROM public.business_members WHERE user_id=person AND public.last_owner(business_id,person));
END $$;

CREATE OR REPLACE FUNCTION public.cleanup_account(person uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
 IF NOT EXISTS(SELECT FROM accounts_go.accounts WHERE id=person AND deleted_at IS NOT NULL) THEN
  RAISE EXCEPTION 'expected disabled account';
 END IF;
 PERFORM FROM public.businesses WHERE id IN (SELECT business_id FROM public.business_members WHERE user_id=person) ORDER BY id FOR UPDATE;
 DELETE FROM public.business_members WHERE user_id=person;
 DELETE FROM public.users WHERE id=person;
END $$;
REVOKE ALL ON FUNCTION public.is_owner(uuid), public.last_owner(uuid,uuid),public.members(uuid,uuid),
 public.change_membership(uuid,uuid,text), public.can_delete(uuid), public.cleanup_account(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.members(uuid,uuid),public.change_membership(uuid,uuid,text) TO casecount_app;
GRANT EXECUTE ON FUNCTION public.can_delete(uuid),public.cleanup_account(uuid) TO casecount_accounts;

CREATE OR REPLACE FUNCTION public.recipient(b uuid,address text) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE binding uuid;
BEGIN
 IF NOT public.is_owner(b) THEN RAISE EXCEPTION 'forbidden'; END IF;
 IF EXISTS(SELECT FROM public.business_members m JOIN public.users u ON u.id=m.user_id
  WHERE m.business_id=b AND lower(u.email)=lower(address)) THEN
  RAISE EXCEPTION 'already a member' USING ERRCODE='CC002';
 END IF;
 binding:=(SELECT u.invitation_binding FROM public.users u JOIN accounts_go.accounts a ON a.id=u.id
  WHERE lower(u.email)=lower(address) AND lower(a.email)=lower(address) AND a.deleted_at IS NULL);
 RETURN coalesce(binding,'00000000-0000-0000-0000-000000000000'::uuid);
END $$;

CREATE OR REPLACE FUNCTION public.invitation_emails(b uuid,ids uuid[]) RETURNS jsonb
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
 SELECT coalesce(jsonb_object_agg(i.id,u.email),'{}'::jsonb)
 FROM accounts_go.invitations i JOIN public.users u ON u.invitation_binding::text=i.payload->>'binding'
 JOIN accounts_go.accounts a ON a.id=u.id AND a.deleted_at IS NULL
 WHERE public.is_owner(b) AND i.scope=b::text AND i.id=ANY(ids[1:64])
 AND i.email_key IS NULL AND i.uses=0 AND i.revoked_at IS NULL AND i.expires_at>now()
$$;
REVOKE ALL ON FUNCTION public.invitation_emails(uuid,uuid[]) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.invitation_emails(uuid,uuid[]) TO casecount_app;

CREATE OR REPLACE FUNCTION public.grant_invitation(invitation uuid,person uuid,b uuid,member_role text,binding uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE address text; recipient_email text; display_name text;
BEGIN
 PERFORM FROM public.businesses WHERE id=b FOR UPDATE;
 SELECT a.email,coalesce(p.display_name,'') INTO STRICT address,display_name
 FROM accounts_go.accounts a LEFT JOIN accounts_go.account_profiles p ON p.account_id=a.id
 WHERE a.id=person AND a.deleted_at IS NULL;
 SELECT i.email_key INTO STRICT recipient_email FROM accounts_go.invitations i
 JOIN accounts_go.invitation_acceptances x ON x.invitation_id=i.id
 WHERE i.id=invitation AND i.scope=b::text AND x.account_id=person AND i.max_uses=1
 AND i.payload->>'business'=b::text AND i.payload->>'role'=member_role AND i.payload->>'binding'=binding::text;
 IF recipient_email IS NULL THEN
  IF NOT EXISTS(SELECT FROM public.users u WHERE u.id=person AND u.invitation_binding=binding AND lower(u.email)=lower(address)) THEN
   RAISE EXCEPTION 'recipient mismatch' USING ERRCODE='CC001';
  END IF;
 ELSE
  IF recipient_email<>lower(address) OR binding<>'00000000-0000-0000-0000-000000000000'::uuid THEN
   RAISE EXCEPTION 'address mismatch';
  END IF;
  INSERT INTO public.users(id,email,name) VALUES(person,address,display_name) ON CONFLICT(id) DO NOTHING;
 END IF;
 INSERT INTO public.business_members(business_id,user_id,role) VALUES(b,person,member_role);
END $$;
REVOKE ALL ON FUNCTION public.recipient(uuid,text),public.grant_invitation(uuid,uuid,uuid,text,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.recipient(uuid,text) TO casecount_app;
GRANT EXECUTE ON FUNCTION public.grant_invitation(uuid,uuid,uuid,text,uuid) TO casecount_accounts;

CREATE OR REPLACE FUNCTION public.active_user() RETURNS boolean
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
 SELECT EXISTS(SELECT FROM accounts_go.accounts
 WHERE id=nullif(current_setting('app.user_id',true),'')::uuid AND deleted_at IS NULL)
$$;
REVOKE ALL ON FUNCTION public.active_user() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.active_user() TO casecount_app;
