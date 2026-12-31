-- SPDX-License-Identifier: MIT
-- Reference fields (T-195, ADR-48): a page names other pages in its fields (fields -> 'refs', a list of key, to and
-- name), and the page named lists the pages that name it. This index finds them by the page they name
-- (fields -> 'refs' @> '[{"to": "<id>"}]').

CREATE INDEX objects_field_refs ON objects USING gin ((fields -> 'refs') jsonb_path_ops) WHERE fields ? 'refs';
