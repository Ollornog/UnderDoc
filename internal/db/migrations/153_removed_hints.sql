-- What was deleted everywhere keeps the open hints of changes by agents its blocks had (T-170), by block ID:
-- {"wider", "at", "author"}. Bringing it back or keeping a copy opens them again (ADR-33).
ALTER TABLE removed ADD COLUMN hints jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(hints) = 'object');
