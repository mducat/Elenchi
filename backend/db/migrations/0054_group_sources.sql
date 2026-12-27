-- 0054_group_sources.sql — a source added to a claim by a member of a group that debates it in
-- private belongs to that group: a public debate that has the same claim neither shows nor counts it.
ALTER TABLE statement_source ADD COLUMN group_id uuid REFERENCES debate_group(id);

-- The group that a source stays in, from who adds it and when: none when they add it to a public claim.
CREATE FUNCTION source_group(stmt uuid, author uuid, at timestamptz) RETURNS uuid LANGUAGE sql STABLE AS $$
  SELECT d.group_id
  FROM statement s JOIN statement v ON v.canonical_id = s.canonical_id
  JOIN debate_statement ds ON ds.statement_id = v.id JOIN debate d ON d.id = ds.debate_id
  JOIN group_member m ON m.group_id = d.group_id AND m.user_id = author
  WHERE s.id = stmt AND d.visibility = 'PRIVATE' AND ds.added_at <= at
  ORDER BY ds.added_at, d.id LIMIT 1
$$;
CREATE FUNCTION source_shown_to(of_group uuid, viewer uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
  SELECT of_group IS NULL OR EXISTS (SELECT 1 FROM group_member m WHERE m.group_id = of_group AND m.user_id = viewer)
$$;
CREATE FUNCTION source_shown_in(of_group uuid, debate uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
  SELECT of_group IS NULL OR EXISTS (SELECT 1 FROM debate d WHERE d.id = debate AND d.visibility = 'PRIVATE' AND d.group_id = of_group)
$$;

UPDATE statement_source SET group_id = source_group(statement_id, created_by, created_at);
