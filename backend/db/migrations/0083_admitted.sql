-- 0083_admitted.sql: a side that grants an objection which contradicts its answer can word this answer again when it ends
-- its turn: the version that says it. The objection was made to the former words, and is answered by the new ones.
ALTER TABLE llm_turn ADD COLUMN answer_id uuid REFERENCES statement(id);
