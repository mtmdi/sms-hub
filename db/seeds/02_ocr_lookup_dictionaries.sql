-- DBEAVER_GRID_12COL. Approve source-specific codes before passing overrides.
-- Geography catalog IDs are never treated as source city codes by default.
CREATE OR REPLACE FUNCTION public.ocr_lookup_dictionaries(overrides jsonb DEFAULT '{}'::jsonb) RETURNS jsonb
LANGUAGE plpgsql IMMUTABLE STRICT
SET search_path = pg_catalog
AS $$
DECLARE
    starter jsonb := '{
        "SEX": {"0": "MALE", "1": "FEMALE"},
        "BTHCTY": {},
        "TRNSCT": {},
        "JBCD": {"0": "UNSPECIFIED"},
        "EDU": {}
    }'::jsonb;
    column_key text;
    dictionary jsonb;
BEGIN
    IF jsonb_typeof(overrides) IS DISTINCT FROM 'object' THEN
        RAISE EXCEPTION 'OCR lookup overrides must be an object';
    END IF;
    FOR column_key, dictionary IN SELECT key, value FROM jsonb_each(overrides) LOOP
        IF NOT starter ? column_key OR jsonb_typeof(dictionary) <> 'object'
           OR EXISTS (SELECT FROM jsonb_each(dictionary) WHERE key !~ '^[0-9]+$') THEN
            RAISE EXCEPTION 'Invalid OCR dictionary overrides';
        END IF;
        starter := jsonb_set(starter, ARRAY[column_key], (starter -> column_key) || dictionary);
    END LOOP;
    RETURN starter;
END
$$;

\if :{?app_role}
\else
\set app_role smshub_dev_app
\endif

REVOKE ALL ON FUNCTION public.ocr_lookup_dictionaries(jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.ocr_lookup_dictionaries(jsonb) TO :"app_role";
