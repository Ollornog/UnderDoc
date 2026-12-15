-- SPDX-License-Identifier: MIT
-- Whether every account of one list of readers is in another, by a set difference (T-71).
--
-- The checks of moves and copies by agents compared two lists of readers with <@. For arrays it compares every element
-- of the one with the elements of the other, one by one: at 10,000 accounts one comparison of two full lists took about
-- 0.3 s, and an agent's copy of 20 pages that carry entries of their own about 9 s. A set difference hashes both lists
-- once. A list of readers holds no NULL, so it answers as <@ does.
CREATE FUNCTION readers_within(inner_ids text[], outer_ids text[]) RETURNS boolean LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT NOT EXISTS (SELECT unnest(inner_ids) EXCEPT SELECT unnest(outer_ids))
$$;
