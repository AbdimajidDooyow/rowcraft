ALTER TABLE pipeline_revisions
  ADD COLUMN secondary_dataset_id uuid,
  ADD COLUMN secondary_version integer,
  ADD FOREIGN KEY (workspace_id, project_id, secondary_dataset_id, secondary_version)
    REFERENCES dataset_versions ON DELETE CASCADE,
  ADD CHECK ((secondary_dataset_id IS NULL AND secondary_version IS NULL AND graph->>'engine'='clean-v1')
          OR (secondary_dataset_id IS NOT NULL AND secondary_version IS NOT NULL AND graph->>'engine'='multi-v1'));

DO $migration$
DECLARE previous_rule text;
BEGIN
  SELECT conname INTO STRICT previous_rule FROM pg_constraint
    WHERE conrelid='profile_jobs'::regclass AND contype='c'
      AND pg_get_constraintdef(oid) LIKE '%pipeline_id IS NULL%';
  EXECUTE format('ALTER TABLE profile_jobs DROP CONSTRAINT %I', previous_rule);
END $migration$;

ALTER TABLE profile_jobs
  DROP CONSTRAINT plan_kind,
  ADD COLUMN secondary_dataset_id uuid,
  ADD COLUMN secondary_version integer,
  ADD FOREIGN KEY (workspace_id, project_id, secondary_dataset_id, secondary_version)
    REFERENCES dataset_versions ON DELETE CASCADE,
  ADD CONSTRAINT pipeline_kind CHECK (
    (pipeline_id IS NULL AND pipeline_revision IS NULL AND profiler<>'multi-v1') OR
    (pipeline_id IS NOT NULL AND pipeline_revision IS NOT NULL AND profiler IN ('clean-v1','multi-v1'))),
  ADD CONSTRAINT plan_kind CHECK (
    (profiler='full-v1' AND plan IS NULL AND secondary_dataset_id IS NULL AND secondary_version IS NULL) OR
    (profiler='clean-v1' AND plan IS NOT NULL AND jsonb_typeof(plan)='object'
      AND octet_length(plan::text)<=131072 AND secondary_dataset_id IS NULL AND secondary_version IS NULL) OR
    (profiler='multi-v1' AND plan IS NOT NULL AND jsonb_typeof(plan)='object'
      AND octet_length(plan::text)<=131072 AND secondary_dataset_id IS NOT NULL AND secondary_version IS NOT NULL));

ALTER TABLE profile_attempts DROP CONSTRAINT profile_attempts_outcome_check,
  ADD CHECK (outcome IN ('running','succeeded','canceled','expired','transient','timeout','integrity',
                        'resource_limit','access_revoked','missing_key','duplicate_key','cardinality_limit'));

CREATE INDEX pipeline_secondary_input ON pipeline_revisions
  (workspace_id, project_id, secondary_dataset_id, secondary_version) WHERE secondary_dataset_id IS NOT NULL;
CREATE INDEX job_secondary_input ON profile_jobs
  (workspace_id, project_id, secondary_dataset_id, secondary_version) WHERE secondary_dataset_id IS NOT NULL;
