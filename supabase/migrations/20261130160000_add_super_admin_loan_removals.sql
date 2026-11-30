CREATE TABLE IF NOT EXISTS public.loan_removals (
    id TEXT PRIMARY KEY,
    member_id TEXT NOT NULL REFERENCES public.members(id),
    removed_by TEXT NOT NULL REFERENCES public.users(id),
    removed_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    removal_reason TEXT NOT NULL,
    source_snapshot TEXT NOT NULL,
    journal_history TEXT NOT NULL DEFAULT '[]'
);

CREATE INDEX IF NOT EXISTS idx_loan_removals_member_date
    ON public.loan_removals(member_id, removed_at, id);

ALTER TABLE public.loan_removals ENABLE ROW LEVEL SECURITY;

CREATE OR REPLACE FUNCTION public.protect_loan_removal_audit_rows()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
    IF TG_OP IN ('UPDATE', 'DELETE') THEN
        RAISE EXCEPTION 'loan removal audit rows are append-only';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM public.users
        WHERE id = NEW.removed_by
          AND role = 'super_admin'
          AND active = TRUE
          AND historical_identity = FALSE
    ) THEN
        RAISE EXCEPTION 'active super admin actor is required';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS loan_removals_append_only ON public.loan_removals;

CREATE TRIGGER loan_removals_append_only
BEFORE INSERT OR UPDATE OR DELETE ON public.loan_removals
FOR EACH ROW EXECUTE FUNCTION public.protect_loan_removal_audit_rows();

INSERT INTO public.schema_migrations (version, name)
VALUES (57, 'add_super_admin_loan_removals')
ON CONFLICT (version) DO NOTHING;
