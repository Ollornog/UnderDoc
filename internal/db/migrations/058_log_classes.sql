-- SPDX-License-Identifier: MIT
-- The log in classes (T-44, after T-16): each class has its own purpose, retention and readers, so an operator can run it
-- under co-determination and the GDPR.
--
--   versions  who changed which object when ("change"): the trail of the content, kept beside its versions
--   audit     rights, groups, accounts, invitations, locks, settings, share links, refusals, and everything an agent did
--             on behalf of a person
--   access    who read which object ("open"): off unless the administrators switch it on and confirm that a works
--             agreement or the information of the people is in place
--
-- An agent's action is marked (via = 'agent') and is audit, whatever it is; an agent's read is never an entry here, only
-- the state that marks what it read (agent_reads, T-38).

ALTER TABLE audit_log ADD COLUMN via text NOT NULL DEFAULT '' CHECK (via IN ('', 'agent'));

CREATE FUNCTION log_class(action text, via text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE
        WHEN via = 'agent' THEN 'audit'
        WHEN action = 'open' THEN 'access'
        WHEN action = 'change' THEN 'versions'
        ELSE 'audit'
    END
$$;

ALTER TABLE audit_log ADD COLUMN class text GENERATED ALWAYS AS (log_class(action, via)) STORED;
CREATE INDEX audit_log_by_class ON audit_log (tenant, class, at);

-- keep_days stays the retention of the audit class. Access entries are kept 90 days by default, versions entries a year;
-- the bounds are those of the code (db.LogClasses).
ALTER TABLE log_settings ADD COLUMN versions_days integer NOT NULL DEFAULT 365 CHECK (versions_days BETWEEN 30 AND 3650);
ALTER TABLE log_settings ADD COLUMN access_days integer NOT NULL DEFAULT 90 CHECK (access_days BETWEEN 7 AND 365);
ALTER TABLE log_settings ADD COLUMN access_on boolean NOT NULL DEFAULT false;
-- Who confirmed, when switching the access class on, that a works agreement or the information of the people is in
-- place; empty while it is off.
ALTER TABLE log_settings ADD COLUMN access_confirmed text NOT NULL DEFAULT '' CHECK (length(access_confirmed) <= 200);
