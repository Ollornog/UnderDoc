-- The role of UnderDoc's pool (T-157, docs/secrets.md#two-roles-of-the-database): a LOGIN role with the password of
-- secrets/postgres/app-password and no other right. The image runs this once, when its database is new; on a database
-- that is there already, run these two lines once by hand. UnderDoc grants the tables to it at every start.
\set password `cat /run/postgres/app-password`
CREATE ROLE underdoc_app LOGIN PASSWORD :'password';
