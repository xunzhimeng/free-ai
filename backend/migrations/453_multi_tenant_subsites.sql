-- Allow administrators to operate multiple white-label tenant subsites under the
-- same service instance (previously capped at one active subsite per owner).
DROP INDEX IF EXISTS uq_subsites_owner;
