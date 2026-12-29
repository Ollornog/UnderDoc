-- SPDX-License-Identifier: MIT
-- Feeds of the module News (M-26, T-120, ADR-40). A subscription belongs to the person alone: nobody else sees it, an
-- administrator included. The server fetches each address once for the tenant, for all who subscribe to it (a feed
-- source); a source nobody subscribes to any longer is removed with its entries. Entries are text only, as the package
-- feeds reads them, and a source keeps its last entries when its feed is down.
CREATE TABLE feed_sources (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    id text NOT NULL,
    url text NOT NULL CHECK (length(url) BETWEEN 1 AND 4096 AND url ~ '^https?://'),
    title text NOT NULL DEFAULT '' CHECK (length(title) <= 300),
    site text NOT NULL DEFAULT '' CHECK (length(site) <= 4096),
    etag text NOT NULL DEFAULT '' CHECK (length(etag) <= 1000),
    last_modified text NOT NULL DEFAULT '' CHECK (length(last_modified) <= 100),
    -- When the next fetch is due; a failure moves it back (feeds.Backoff), Retry-After moves it too.
    due timestamptz NOT NULL DEFAULT now(),
    failures integer NOT NULL DEFAULT 0 CHECK (failures >= 0),
    fetched timestamptz,
    -- The last failure as a person reads it (never the reason, ADR-40), empty after a fetch that worked.
    problem text NOT NULL DEFAULT '' CHECK (length(problem) <= 300),
    created timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, id),
    UNIQUE (tenant, url)
);
CREATE INDEX feed_sources_due ON feed_sources (tenant, due);
CREATE TABLE feed_subscriptions (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    id text NOT NULL,
    account text NOT NULL,
    source text NOT NULL,
    -- The title the person gave; empty shows the title of the feed.
    title text NOT NULL DEFAULT '' CHECK (length(title) <= 300),
    created timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, id),
    UNIQUE (tenant, account, source),
    FOREIGN KEY (tenant, account) REFERENCES accounts (tenant, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant, source) REFERENCES feed_sources (tenant, id) ON DELETE CASCADE
);
CREATE TABLE feed_entries (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    source text NOT NULL,
    entry text NOT NULL CHECK (length(entry) BETWEEN 1 AND 500),
    title text NOT NULL DEFAULT '' CHECK (length(title) <= 300),
    link text NOT NULL DEFAULT '' CHECK (length(link) <= 4096 AND (link = '' OR link ~ '^https?://')),
    summary text NOT NULL DEFAULT '' CHECK (length(summary) <= 4000),
    published timestamptz,
    seen timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant, source, entry),
    FOREIGN KEY (tenant, source) REFERENCES feed_sources (tenant, id) ON DELETE CASCADE
);
CREATE INDEX feed_entries_newest ON feed_entries (tenant, source, (coalesce(published, seen)) DESC);
-- What a person read, by subscription; gone with the subscription or the entry.
CREATE TABLE feed_reads (
    tenant text NOT NULL DEFAULT current_setting('underdoc.tenant', true) REFERENCES tenants (id),
    subscription text NOT NULL,
    source text NOT NULL,
    entry text NOT NULL,
    PRIMARY KEY (tenant, subscription, entry),
    FOREIGN KEY (tenant, subscription) REFERENCES feed_subscriptions (tenant, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant, source, entry) REFERENCES feed_entries (tenant, source, entry) ON DELETE CASCADE
);
ALTER TABLE feed_sources ENABLE ROW LEVEL SECURITY;
ALTER TABLE feed_sources FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON feed_sources
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
ALTER TABLE feed_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE feed_subscriptions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON feed_subscriptions
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
ALTER TABLE feed_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE feed_entries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON feed_entries
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
ALTER TABLE feed_reads ENABLE ROW LEVEL SECURITY;
ALTER TABLE feed_reads FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_only ON feed_reads
    USING (tenant = current_setting('underdoc.tenant', true)) WITH CHECK (tenant = current_setting('underdoc.tenant', true));
