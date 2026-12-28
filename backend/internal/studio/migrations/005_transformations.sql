-- Keep full-v1 jobs readable. Old workers only claim full-v1.
ALTER TABLE profile_jobs
  ADD COLUMN plan jsonb,
  ADD CONSTRAINT plan_kind CHECK (
    (profiler='full-v1' AND plan IS NULL) OR
    (profiler='clean-v1' AND plan IS NOT NULL AND jsonb_typeof(plan)='object'
      AND octet_length(plan::text)<=131072)),
  ADD UNIQUE (workspace_id, project_id, dataset_id, version, id);

ALTER TABLE dataset_versions
  ADD COLUMN parent integer,
  ADD COLUMN producer uuid UNIQUE,
  ADD FOREIGN KEY (workspace_id, project_id, dataset_id, parent, producer)
    REFERENCES profile_jobs (workspace_id, project_id, dataset_id, version, id),
  DROP CONSTRAINT dataset_versions_row_count_check,
  DROP CONSTRAINT dataset_versions_dialect_check,
  ADD CHECK (row_count BETWEEN 0 AND 50000),
  ADD CHECK ((dialect IN ('comma','semicolon','tab') AND row_count>0
                AND parent IS NULL AND producer IS NULL)
          OR (dialect='typed-v1' AND producer IS NOT NULL AND parent IS NOT NULL
                AND parent<version));
