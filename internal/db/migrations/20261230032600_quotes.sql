-- SPDX-License-Identifier: Elastic-2.0
-- +goose Up
CREATE TABLE local_customers (
 id uuid PRIMARY KEY DEFAULT uuidv7(),
 business_id uuid NOT NULL REFERENCES businesses,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 name text NOT NULL CHECK(name ~ '[^[:space:]]'), address text, email text,
 UNIQUE(business_id,id)
);
CREATE INDEX customer_names ON local_customers(business_id,name,id);
CREATE TABLE quote_handovers (
 id uuid PRIMARY KEY DEFAULT uuidv7(),
 business_id uuid NOT NULL REFERENCES businesses,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 job_id uuid NOT NULL, UNIQUE(business_id,job_id),
 FOREIGN KEY(business_id,job_id) REFERENCES jobs(business_id,id),
 destination text NOT NULL, remote_business uuid NOT NULL,
 request_key uuid NOT NULL UNIQUE, snapshot jsonb NOT NULL,
 state text NOT NULL CHECK(state IN ('pending','uncertain','rejected','succeeded')),
 detail text, remote_quote uuid,
 CHECK(state <> 'succeeded' OR remote_quote IS NOT NULL)
);
ALTER TABLE products ADD COLUMN rentable boolean NOT NULL DEFAULT false,
 ADD COLUMN day_rate_cents bigint,
 ADD CONSTRAINT rental_price CHECK((NOT rentable OR day_rate_cents IS NOT NULL)
 AND day_rate_cents BETWEEN 0 AND 10000000000) NOT VALID;
ALTER TABLE products VALIDATE CONSTRAINT rental_price;
ALTER TABLE jobs ADD COLUMN chargeable_days integer CHECK(chargeable_days>0),
 ADD COLUMN local_customer_id uuid, ADD COLUMN remote_server text,
 ADD COLUMN remote_business uuid, ADD COLUMN remote_customer uuid,
 ADD CONSTRAINT customer_source CHECK(num_nonnulls(remote_server,remote_business,remote_customer)=0 OR
 (local_customer_id IS NULL AND num_nonnulls(remote_server,remote_business,remote_customer)=3)) NOT VALID,
 ADD CONSTRAINT customer_fk FOREIGN KEY(business_id,local_customer_id) REFERENCES local_customers(business_id,id) NOT VALID;
CREATE INDEX job_customer ON jobs(business_id,local_customer_id);
ALTER TABLE jobs VALIDATE CONSTRAINT customer_source;
ALTER TABLE jobs VALIDATE CONSTRAINT customer_fk;
ALTER TABLE jobs
 ADD COLUMN discount_percent_permyriad integer,
 ADD COLUMN discount_amount_cents bigint,
 ADD COLUMN discount_reason text,
 ADD CONSTRAINT valid_discount CHECK(num_nonnulls(discount_percent_permyriad,discount_amount_cents,discount_reason)=0 OR
 (num_nonnulls(discount_percent_permyriad,discount_amount_cents)=1
 AND discount_percent_permyriad BETWEEN 1 AND 10000 IS NOT FALSE
 AND discount_amount_cents BETWEEN 1 AND 10000000000 IS NOT FALSE
 AND discount_reason IS NOT NULL AND discount_reason ~ '[^[:space:]]')) NOT VALID;
ALTER TABLE jobs VALIDATE CONSTRAINT valid_discount;
ALTER TABLE packing_lines
 ADD COLUMN discount_percent_permyriad integer,
 ADD COLUMN discount_amount_cents bigint,
 ADD COLUMN discount_reason text,
 ADD CONSTRAINT valid_discount CHECK(num_nonnulls(discount_percent_permyriad,discount_amount_cents,discount_reason)=0 OR
 (num_nonnulls(discount_percent_permyriad,discount_amount_cents)=1
 AND discount_percent_permyriad BETWEEN 1 AND 10000 IS NOT FALSE
 AND discount_amount_cents BETWEEN 1 AND 10000000000 IS NOT FALSE
 AND discount_reason IS NOT NULL AND discount_reason ~ '[^[:space:]]')) NOT VALID;
ALTER TABLE packing_lines VALIDATE CONSTRAINT valid_discount;
ALTER TABLE products NO FORCE ROW LEVEL SECURITY;
ALTER TABLE jobs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE packing_lines NO FORCE ROW LEVEL SECURITY;
-- +goose StatementBegin
DO $$
BEGIN
 IF to_regnamespace('quotes_saved') IS NOT NULL THEN
    INSERT INTO local_customers SELECT c.* FROM quotes_saved.local_customers c JOIN businesses b ON b.id=c.business_id;
    INSERT INTO quote_handovers SELECT h.* FROM quotes_saved.quote_handovers h JOIN jobs j ON j.business_id=h.business_id AND j.id=h.job_id;
    UPDATE products x SET rentable=s.rentable, day_rate_cents=s.day_rate_cents
    FROM quotes_saved.products s WHERE x.business_id=s.business_id AND x.id=s.id;
    UPDATE jobs x SET chargeable_days=s.chargeable_days, local_customer_id=s.local_customer_id, remote_server=s.remote_server, remote_business=s.remote_business, remote_customer=s.remote_customer, discount_percent_permyriad=s.discount_percent_permyriad, discount_amount_cents=s.discount_amount_cents, discount_reason=s.discount_reason
    FROM quotes_saved.jobs s WHERE x.business_id=s.business_id AND x.id=s.id;
    UPDATE packing_lines x SET discount_percent_permyriad=s.discount_percent_permyriad, discount_amount_cents=s.discount_amount_cents, discount_reason=s.discount_reason
    FROM quotes_saved.packing_lines s WHERE x.business_id=s.business_id AND x.job_id=s.job_id AND x.product_id=s.product_id;
    DROP TABLE quotes_saved.local_customers,quotes_saved.quote_handovers,quotes_saved.products,quotes_saved.jobs,quotes_saved.packing_lines;
    DROP SCHEMA quotes_saved;
 END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE products FORCE ROW LEVEL SECURITY;
ALTER TABLE jobs FORCE ROW LEVEL SECURITY;
ALTER TABLE packing_lines FORCE ROW LEVEL SECURITY;
ALTER TABLE local_customers ENABLE ROW LEVEL SECURITY;
CREATE POLICY member ON local_customers TO casecount_app
 USING (business_id IN (SELECT business_id FROM business_members WHERE role IN ('owner','office')))
 WITH CHECK (business_id IN (SELECT business_id FROM business_members WHERE role IN ('owner','office')));
GRANT SELECT,INSERT,UPDATE ON local_customers TO casecount_app;
ALTER TABLE local_customers FORCE ROW LEVEL SECURITY;
ALTER TABLE quote_handovers ENABLE ROW LEVEL SECURITY;
CREATE POLICY member ON quote_handovers TO casecount_app
 USING (business_id IN (SELECT business_id FROM business_members WHERE role IN ('owner','office')))
 WITH CHECK (business_id IN (SELECT business_id FROM business_members WHERE role IN ('owner','office')));
GRANT SELECT,INSERT,UPDATE ON quote_handovers TO casecount_app;
ALTER TABLE quote_handovers FORCE ROW LEVEL SECURITY;

-- +goose Down
CREATE SCHEMA quotes_saved;
REVOKE ALL ON SCHEMA quotes_saved FROM PUBLIC,casecount_app,casecount_accounts;
ALTER TABLE products NO FORCE ROW LEVEL SECURITY;
CREATE TABLE quotes_saved.products AS SELECT business_id,id,rentable,day_rate_cents FROM products;
ALTER TABLE jobs NO FORCE ROW LEVEL SECURITY;
CREATE TABLE quotes_saved.jobs AS SELECT business_id,id,chargeable_days,local_customer_id,remote_server,remote_business,remote_customer,discount_percent_permyriad,discount_amount_cents,discount_reason FROM jobs;
ALTER TABLE packing_lines NO FORCE ROW LEVEL SECURITY;
CREATE TABLE quotes_saved.packing_lines AS SELECT business_id,job_id,product_id,discount_percent_permyriad,discount_amount_cents,discount_reason FROM packing_lines;
ALTER TABLE local_customers NO FORCE ROW LEVEL SECURITY;
CREATE TABLE quotes_saved.local_customers AS SELECT * FROM local_customers;
ALTER TABLE quote_handovers NO FORCE ROW LEVEL SECURITY;
CREATE TABLE quotes_saved.quote_handovers AS SELECT * FROM quote_handovers;
ALTER TABLE products FORCE ROW LEVEL SECURITY;
ALTER TABLE products DROP COLUMN rentable, DROP COLUMN day_rate_cents;
ALTER TABLE jobs FORCE ROW LEVEL SECURITY;
ALTER TABLE jobs DROP COLUMN chargeable_days, DROP COLUMN local_customer_id, DROP COLUMN remote_server, DROP COLUMN remote_business, DROP COLUMN remote_customer, DROP COLUMN discount_percent_permyriad, DROP COLUMN discount_amount_cents, DROP COLUMN discount_reason;
ALTER TABLE packing_lines FORCE ROW LEVEL SECURITY;
ALTER TABLE packing_lines DROP COLUMN discount_percent_permyriad, DROP COLUMN discount_amount_cents, DROP COLUMN discount_reason;
DROP TABLE quote_handovers,local_customers;
