-- 0025_claim_links.sql — two claims of different debates that somebody says are the same.

-- Each claim is named by its first version, the lowest id first. It leads from one debate to the
-- other and changes nothing in what is computed, unlike a DUPLICATE_OF relation.
CREATE TABLE claim_link (
  a          uuid NOT NULL REFERENCES statement(id),
  b          uuid NOT NULL REFERENCES statement(id),
  created_by uuid NOT NULL REFERENCES app_user(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (a, b),
  CHECK (a < b)
);
CREATE INDEX claim_link_b_idx ON claim_link (b);
