-- 0081_calculation_behind.sql — a version that has its own formula or figure for something keeps it when that is corrected for
-- everybody, so its result no longer compares with the others. What it is behind on is kept with it until its author takes
-- the correction up, or says why theirs holds. Agents get a step for it, even when nobody criticised their version.
ALTER TABLE calculation_version ADD COLUMN behind jsonb NOT NULL DEFAULT '[]';  -- [{id, why?}]
ALTER TABLE calculation_step DROP CONSTRAINT calculation_step_step_check;
ALTER TABLE calculation_step ADD CONSTRAINT calculation_step_step_check CHECK (step IN ('SHARED', 'VERSION', 'CRITIQUE', 'REPLY', 'UPDATE', 'READING'));

-- Those of the calculations that are there already: what a version had set before the first correction and did not touch since.
WITH part AS (
  SELECT c.debate_id, 'content' AS source, p.value ->> 'id' AS id, jsonb_build_array(p.value -> 'value', p.value -> 'low', p.value -> 'high', p.value -> 'formula', p.value -> 'start', p.value -> 'change') AS body
  FROM calculation c, jsonb_array_elements((c.content -> 'values') || (c.content -> 'lines') || (c.content -> 'stocks')) p
  UNION ALL
  SELECT c.debate_id, 'first', p.value ->> 'id', jsonb_build_array(p.value -> 'value', p.value -> 'low', p.value -> 'high', p.value -> 'formula', p.value -> 'start', p.value -> 'change')
  FROM calculation c, jsonb_array_elements((c.first -> 'values') || (c.first -> 'lines') || (c.first -> 'stocks')) p
), moved AS (
  SELECT now.debate_id, now.id FROM part now JOIN part was ON was.debate_id = now.debate_id AND was.id = now.id AND was.source = 'first'
  WHERE now.source = 'content' AND now.body <> was.body
), late AS (
  SELECT v.id, jsonb_agg(DISTINCT jsonb_build_object('id', m.id)) AS behind
  FROM calculation_version v JOIN moved m ON m.debate_id = v.debate_id
  WHERE EXISTS (SELECT 1 FROM jsonb_array_elements(v.first_changes) x WHERE x.value ->> 'id' = m.id AND x.value ->> 'op' = 'set' AND x.value ?| ARRAY['value', 'low', 'high', 'formula', 'start', 'change'])
    AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(v.changes) WITH ORDINALITY x(value, n) WHERE x.n > jsonb_array_length(v.first_changes) AND x.value ->> 'id' = m.id)
    AND v.created_at < (SELECT min(k.replied_at) FROM calculation_critique k WHERE k.debate_id = v.debate_id AND k.version_id IS NULL AND jsonb_array_length(coalesce(k.reply_changes, '[]')) > 0)
  GROUP BY v.id
)
UPDATE calculation_version v SET behind = late.behind FROM late WHERE late.id = v.id;
