ALTER TABLE batch_image_jobs
    ADD COLUMN IF NOT EXISTS private_pool_bill BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN batch_image_jobs.private_pool_bill IS
    'Whether this batch image job uses a user-owned private pool and skips user balance billing';
