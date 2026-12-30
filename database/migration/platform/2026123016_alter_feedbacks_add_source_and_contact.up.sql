ALTER TABLE public.feedbacks
    ALTER COLUMN user_id DROP NOT NULL,
    ADD COLUMN IF NOT EXISTS source VARCHAR(20) NOT NULL DEFAULT 'app',
    ADD COLUMN IF NOT EXISTS product VARCHAR(50) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS topic VARCHAR(80) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS contact_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS contact_email TEXT NOT NULL DEFAULT '';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'feedbacks_source_check'
          AND conrelid = 'public.feedbacks'::regclass
    ) THEN
        ALTER TABLE public.feedbacks
            ADD CONSTRAINT feedbacks_source_check CHECK (source IN ('app', 'web'));
    END IF;
END $$;

ALTER TABLE public.feedback_messages
    ALTER COLUMN sender_id DROP NOT NULL;

CREATE INDEX IF NOT EXISTS idx_feedbacks_source_status_created_at
    ON public.feedbacks(source, status, created_at ASC);
