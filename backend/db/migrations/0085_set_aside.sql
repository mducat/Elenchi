-- 0085_set_aside.sql: a moderator takes a debate that is over out of the way. Archived, it is in no list any more, and can
-- be read at its address without anything changing in it. Deleted, nobody can read it, until a moderator restores it.
ALTER TYPE moderation_action_kind ADD VALUE IF NOT EXISTS 'ARCHIVE';
ALTER TYPE moderation_action_kind ADD VALUE IF NOT EXISTS 'UNARCHIVE';
ALTER TYPE moderation_action_kind ADD VALUE IF NOT EXISTS 'DELETE';
ALTER TYPE moderation_action_kind ADD VALUE IF NOT EXISTS 'UNDELETE';

-- A deleted debate is neither public nor in a group: whatever asks who can see it finds nobody. What it was is kept.
ALTER TABLE debate ADD COLUMN archived_at timestamptz,
  ADD COLUMN deleted_at timestamptz,
  ADD COLUMN kept_visibility text,
  ADD COLUMN kept_group uuid REFERENCES debate_group(id),
  DROP CONSTRAINT debate_visibility_check,
  ADD CONSTRAINT debate_visibility_check CHECK (
    CASE visibility WHEN 'PUBLIC' THEN deleted_at IS NULL
      WHEN 'PRIVATE' THEN deleted_at IS NULL AND group_id IS NOT NULL
      WHEN 'DELETED' THEN deleted_at IS NOT NULL AND group_id IS NULL AND kept_visibility IS NOT NULL
      ELSE false END);

-- The pages that show it follow.
CREATE FUNCTION debate_set_aside() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM announce_debate_change(NEW.id, 'debate');
  PERFORM announce_debate_change(NEW.parent_id, 'debate');
  RETURN NULL;
END $$;
CREATE TRIGGER debate_aside_live AFTER UPDATE OF archived_at, deleted_at ON debate FOR EACH ROW EXECUTE FUNCTION debate_set_aside();
