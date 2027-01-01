-- SPDX-License-Identifier: MIT
-- A large import brings the statistics of the planner up to date inside its own transaction (T-213). Its rows are not
-- committed, so no autovacuum counts them, and the tables may look all but empty: a run that was rolled back, such as a
-- dry run, leaves dead rows, and the autovacuum that removes them notes that the tables hold nothing. The planner then
-- takes the key on the tenant alone for the walk below an object, and every entry of rights reads every object. ANALYZE
-- counts the rows of its own transaction, and holds its lock to the end of it, so no autovacuum of these tables comes in
-- between. The role of the pool may not analyze (it owns nothing), so this function does, with the rights of the owner
-- of the schema. It takes no argument and names its tables itself; a table something else holds is left out.
CREATE FUNCTION import_statistics() RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    ANALYZE (SKIP_LOCKED) public.objects, public.grants, public.blocks, public.block_versions;
END
$$;
REVOKE ALL ON FUNCTION import_statistics() FROM PUBLIC;
