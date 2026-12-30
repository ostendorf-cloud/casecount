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
DECLARE b public.businesses; person uuid;
BEGIN
 SELECT * INTO STRICT b FROM public.businesses FOR UPDATE;
 IF b.owner_initialized THEN RETURN; END IF;
 IF address IS NULL OR address='' THEN RAISE EXCEPTION 'missing owner'; END IF;
 person:=(SELECT u.id FROM public.users u JOIN public.business_members m ON m.user_id=u.id
  WHERE m.business_id=b.id AND lower(u.email)=lower(address));
 UPDATE public.business_members SET role=CASE WHEN user_id=person THEN 'owner' ELSE 'warehouse' END,updated_at=now() WHERE business_id=b.id;
 UPDATE public.businesses SET owner_initialized=true,pending_owner=CASE WHEN person IS NULL THEN lower(address) END,updated_at=now() WHERE id=b.id;
END $$;
REVOKE ALL ON FUNCTION public.initialize_owner(text) FROM PUBLIC;
