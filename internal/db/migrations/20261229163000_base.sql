-- SPDX-License-Identifier: Elastic-2.0
-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
 IF to_regnamespace('casecount_saved') IS NOT NULL THEN
    ALTER TABLE casecount_saved.users SET SCHEMA public;
    ALTER TABLE casecount_saved.businesses SET SCHEMA public;
    ALTER TABLE casecount_saved.business_members SET SCHEMA public;
    ALTER TABLE casecount_saved.products SET SCHEMA public;
    ALTER TABLE casecount_saved.units SET SCHEMA public;
    ALTER TABLE casecount_saved.stock_changes SET SCHEMA public;
    DROP SCHEMA casecount_saved;
 END IF;
END $$;
-- +goose StatementEnd
CREATE TABLE IF NOT EXISTS users (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    email text NOT NULL, name text NOT NULL
 );
 ALTER TABLE users ENABLE ROW LEVEL SECURITY;
 ALTER TABLE users FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS own_profile ON users;
CREATE POLICY own_profile ON users FOR SELECT TO casecount_app USING (id = nullif(current_setting('app.user_id',true),'')::uuid);
GRANT SELECT ON users TO casecount_app;
CREATE TABLE IF NOT EXISTS businesses (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    name text NOT NULL, next_unit_number integer NOT NULL DEFAULT 1 CHECK(next_unit_number>0)
 );
 ALTER TABLE businesses ENABLE ROW LEVEL SECURITY;
 ALTER TABLE businesses FORCE ROW LEVEL SECURITY;
CREATE TABLE IF NOT EXISTS business_members (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    business_id uuid NOT NULL REFERENCES businesses,
    user_id uuid NOT NULL REFERENCES users, UNIQUE(business_id,user_id)
 );
 ALTER TABLE business_members ENABLE ROW LEVEL SECURITY;
 ALTER TABLE business_members FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS member ON business_members;
CREATE POLICY member ON business_members TO casecount_app USING (user_id = nullif(current_setting('app.user_id',true),'')::uuid) WITH CHECK (user_id = nullif(current_setting('app.user_id',true),'')::uuid);
CREATE TABLE IF NOT EXISTS products (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    business_id uuid NOT NULL REFERENCES businesses,
    name text NOT NULL CHECK(length(btrim(name)) BETWEEN 1 AND 120),
    manufacturer text NOT NULL, category text NOT NULL, description text NOT NULL,
    tracking text NOT NULL CHECK(tracking IN ('unit','count')), archived_at timestamptz,
    UNIQUE(business_id,id), UNIQUE(business_id,id,tracking)
 );
 ALTER TABLE products ENABLE ROW LEVEL SECURITY;
 ALTER TABLE products FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS member ON products;
CREATE POLICY member ON products TO casecount_app USING (business_id IN (SELECT business_id FROM business_members)) WITH CHECK (business_id IN (SELECT business_id FROM business_members));
CREATE TABLE IF NOT EXISTS units (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    business_id uuid NOT NULL REFERENCES businesses,
    number integer NOT NULL CHECK(number>0), serial_number text NOT NULL DEFAULT '', note text NOT NULL DEFAULT '',
    state text NOT NULL DEFAULT 'ready' CHECK(state IN ('ready','defective','retired')),
    UNIQUE(business_id,number),
    product_id uuid NOT NULL, tracking text NOT NULL DEFAULT 'unit' CHECK(tracking='unit'),
    FOREIGN KEY(business_id,product_id,tracking) REFERENCES products(business_id,id,tracking)
 );
CREATE INDEX IF NOT EXISTS units_lookup ON units(business_id,product_id,tracking,id);
 ALTER TABLE units ENABLE ROW LEVEL SECURITY;
 ALTER TABLE units FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS member ON units;
CREATE POLICY member ON units TO casecount_app USING (business_id IN (SELECT business_id FROM business_members)) WITH CHECK (business_id IN (SELECT business_id FROM business_members));
CREATE TABLE IF NOT EXISTS stock_changes (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    business_id uuid NOT NULL REFERENCES businesses,
    delta integer NOT NULL CHECK(delta<>0 AND delta BETWEEN -1000000 AND 1000000),
    reason text NOT NULL CHECK(reason IN ('purchase','loss','correction')), note text NOT NULL,
    created_by uuid NOT NULL REFERENCES users,
    product_id uuid NOT NULL, tracking text NOT NULL DEFAULT 'count' CHECK(tracking='count'),
    FOREIGN KEY(business_id,product_id,tracking) REFERENCES products(business_id,id,tracking)
 );
CREATE INDEX IF NOT EXISTS stock_changes_lookup ON stock_changes(business_id,product_id,tracking,id);
 ALTER TABLE stock_changes ENABLE ROW LEVEL SECURITY;
 ALTER TABLE stock_changes FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS member ON stock_changes;
CREATE POLICY member ON stock_changes TO casecount_app USING (business_id IN (SELECT business_id FROM business_members)) WITH CHECK (business_id IN (SELECT business_id FROM business_members));
CREATE INDEX IF NOT EXISTS business_members_lookup ON business_members(user_id);
CREATE INDEX IF NOT EXISTS stock_changes_creator ON stock_changes(created_by);

DROP POLICY IF EXISTS member ON businesses;
CREATE POLICY member ON businesses TO casecount_app USING (id IN (SELECT business_id FROM business_members)) WITH CHECK (id IN (SELECT business_id FROM business_members));
GRANT SELECT ON businesses,business_members,products,units,stock_changes TO casecount_app;
GRANT UPDATE(next_unit_number,updated_at) ON businesses TO casecount_app;
GRANT INSERT,UPDATE ON products,units TO casecount_app;
GRANT INSERT ON stock_changes TO casecount_app;

-- +goose StatementBegin
CREATE FUNCTION admit(person uuid, address text, display_name text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE business uuid;
BEGIN
    SELECT id INTO STRICT business FROM public.businesses;
    INSERT INTO public.users(id,email,name) VALUES(person,address,display_name)
      ON CONFLICT(id) DO UPDATE SET email=excluded.email,name=excluded.name,updated_at=now();
    INSERT INTO public.business_members(business_id,user_id) VALUES(business,person) ON CONFLICT DO NOTHING;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION admit(uuid,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION admit(uuid,text,text) TO casecount_app;

-- +goose Down
DROP FUNCTION admit(uuid,text,text);
CREATE SCHEMA casecount_saved;
ALTER TABLE users SET SCHEMA casecount_saved;
ALTER TABLE businesses SET SCHEMA casecount_saved;
ALTER TABLE business_members SET SCHEMA casecount_saved;
ALTER TABLE products SET SCHEMA casecount_saved;
ALTER TABLE units SET SCHEMA casecount_saved;
ALTER TABLE stock_changes SET SCHEMA casecount_saved;
