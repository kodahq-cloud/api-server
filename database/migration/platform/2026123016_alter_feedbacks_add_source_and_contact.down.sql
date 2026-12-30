DROP INDEX IF EXISTS idx_feedbacks_source_status_created_at;

ALTER TABLE public.feedbacks
    DROP CONSTRAINT IF EXISTS feedbacks_source_check,
    DROP COLUMN IF EXISTS contact_email,
    DROP COLUMN IF EXISTS contact_name,
    DROP COLUMN IF EXISTS topic,
    DROP COLUMN IF EXISTS product,
    DROP COLUMN IF EXISTS source;

-- Note: restoring NOT NULL on user_id / sender_id requires no NULL rows exist.
DELETE FROM public.feedbacks WHERE user_id IS NULL;

ALTER TABLE public.feedback_messages
    ALTER COLUMN sender_id SET NOT NULL;

ALTER TABLE public.feedbacks
    ALTER COLUMN user_id SET NOT NULL;
