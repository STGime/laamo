-- Credits: plan credits, bought credits and the Pro overrun.
--
-- A workspace has two kinds of credits:
--   * plan credits: plans.credits per period, reset when a new period
--     starts; what is left is gone;
--   * bought credits: packs paid for once, kept until used or until they
--     expire (12 months).
-- A run spends plan credits first, then bought credits (the pack that
-- expires first), and what is left over runs past the plan. A plan with an
-- overrun (Pro) lets helpers keep running that far; without credits no new
-- helper can be added.
--
-- add_brain_usage (0009) stays for workers still on the old code; new code
-- calls spend_credits.

-- ---- plans -----------------------------------------------------------------

CREATE TABLE plans (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  code            text NOT NULL UNIQUE,
  credits         numeric NOT NULL CHECK (credits >= 0),         -- per period
  overrun_credits numeric NOT NULL DEFAULT 0 CHECK (overrun_credits >= 0),
  -- Service-only config: rows belong to nobody (see README, "user_id").
  user_id         uuid NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000'
                  CHECK (user_id = '00000000-0000-0000-0000-000000000000'),
  created_at      timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE plans ENABLE ROW LEVEL SECURITY;
CREATE POLICY service_all ON plans USING (public.is_service_role()) WITH CHECK (public.is_service_role());

INSERT INTO plans (code, credits, overrun_credits) VALUES
  ('free', 200, 0),
  ('pro', 1500, 300); -- overrun: 20% of the plan credits

ALTER TABLE workspaces DROP CONSTRAINT workspaces_plan_check;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_plan_check
  CHECK (plan IN ('free', 'pro', 'starter', 'business'));

-- ---- brains ----------------------------------------------------------------

ALTER TABLE brains ADD COLUMN overrun_credits numeric NOT NULL DEFAULT 0;
-- bought_credits: what is left in the workspace's packs that haven't
-- expired. Kept here so reading the brain is one row; spend_credits,
-- add_credit_pack and expire_credit_packs keep it right.
ALTER TABLE brains ADD COLUMN bought_credits numeric NOT NULL DEFAULT 0;
-- warned: the highest "credits are running low" notice sent this period
-- (0, 80 or 100 percent of the plan credits).
ALTER TABLE brains ADD COLUMN warned integer NOT NULL DEFAULT 0;

ALTER TABLE brains DROP CONSTRAINT brains_status_check;
ALTER TABLE brains ADD CONSTRAINT brains_status_check
  CHECK (status IN ('ok', 'invalid', 'over_budget', 'allowance_used', 'overrun'));

-- The free plan: 200 credits a month (was 500).
ALTER TABLE brains ALTER COLUMN allowance_credits SET DEFAULT 200;
UPDATE brains b SET allowance_credits = 200
  FROM workspaces w
 WHERE w.id = b.workspace_id AND w.plan = 'free' AND b.allowance_credits = 500;

-- ---- runs ------------------------------------------------------------------

-- credits: whole credits this run has been charged so far. One credit is
-- the smallest amount: a run that used anything is charged at least one.
ALTER TABLE runs ADD COLUMN credits integer NOT NULL DEFAULT 0;

-- ---- credit packs ----------------------------------------------------------

CREATE TABLE credit_packs (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  credits      numeric NOT NULL CHECK (credits > 0),
  credits_left numeric NOT NULL CHECK (credits_left >= 0),
  source       text NOT NULL DEFAULT 'purchase' CHECK (source IN ('purchase', 'gift')),
  reference    text, -- the payment it came from, once there is billing
  expires_at   timestamptz NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX credit_packs_workspace ON credit_packs (workspace_id, expires_at);
CREATE UNIQUE INDEX credit_packs_reference ON credit_packs (reference) WHERE reference IS NOT NULL;

ALTER TABLE credit_packs ENABLE ROW LEVEL SECURITY;
CREATE POLICY service_all ON credit_packs USING (public.is_service_role()) WITH CHECK (public.is_service_role());
CREATE POLICY member_read ON credit_packs FOR SELECT USING (is_workspace_member(workspace_id));

-- ---- functions -------------------------------------------------------------

-- credit_state: the brain's status from its numbers.
CREATE FUNCTION credit_state(b brains)
RETURNS text
LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE
    WHEN b.mode <> 'included' THEN b.status
    WHEN b.used_credits_this_period < b.allowance_credits OR b.bought_credits > 0 THEN
      CASE WHEN b.status IN ('allowance_used', 'overrun') THEN 'ok' ELSE b.status END
    WHEN b.used_credits_this_period < b.allowance_credits + b.overrun_credits THEN 'overrun'
    ELSE 'allowance_used'
  END;
$$;

-- spend_credits: take credits off a workspace, atomically. Plan credits
-- first, then bought ones, the rest past the plan. Starts a new period when
-- the month has changed. Returns the brain row plus "warn": 80 or 100 the
-- first time this period that so much of the plan credits is used, else 0.
CREATE FUNCTION spend_credits(ws uuid, credits numeric)
RETURNS jsonb
LANGUAGE plpgsql AS $$
DECLARE
  b     brains;
  p     record;
  need  numeric;
  take  numeric;
  warn  integer := 0;
BEGIN
  IF NOT public.is_service_role() THEN
    RAISE EXCEPTION 'spend_credits is service only' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF credits IS NULL OR credits < 0 THEN
    RAISE EXCEPTION 'credits must be zero or more' USING ERRCODE = 'invalid_parameter_value';
  END IF;

  SELECT * INTO b FROM brains WHERE workspace_id = ws FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'workspace % has no brain', ws USING ERRCODE = 'no_data_found';
  END IF;

  IF b.period_start < date_trunc('month', now()) THEN
    b.used_credits_this_period := 0;
    b.period_start := date_trunc('month', now());
    b.warned := 0;
  END IF;

  need := credits;
  take := least(need, greatest(b.allowance_credits - b.used_credits_this_period, 0));
  b.used_credits_this_period := b.used_credits_this_period + take;
  need := need - take;

  IF need > 0 THEN
    FOR p IN
      SELECT id, credits_left FROM credit_packs
       WHERE workspace_id = ws AND credits_left > 0 AND expires_at > now()
       ORDER BY expires_at, created_at
         FOR UPDATE
    LOOP
      EXIT WHEN need <= 0;
      take := least(need, p.credits_left);
      UPDATE credit_packs SET credits_left = credits_left - take WHERE id = p.id;
      need := need - take;
    END LOOP;
  END IF;

  -- What nothing covered runs past the plan (the overrun, or beyond).
  b.used_credits_this_period := b.used_credits_this_period + need;

  SELECT coalesce(sum(credits_left), 0) INTO b.bought_credits
    FROM credit_packs WHERE workspace_id = ws AND expires_at > now();

  IF b.mode = 'included' AND b.allowance_credits > 0 THEN
    IF b.used_credits_this_period >= b.allowance_credits AND b.warned < 100 THEN
      warn := 100;
    ELSIF b.used_credits_this_period >= b.allowance_credits * 0.8 AND b.warned < 80 THEN
      warn := 80;
    END IF;
  END IF;
  b.warned := greatest(b.warned, warn);
  b.status := credit_state(b);

  UPDATE brains
     SET used_credits_this_period = b.used_credits_this_period,
         period_start = b.period_start,
         bought_credits = b.bought_credits,
         warned = b.warned,
         status = b.status
   WHERE id = b.id
  RETURNING * INTO b;

  RETURN to_jsonb(b) || jsonb_build_object('warn', warn);
END;
$$;

-- add_credit_pack: bought (or given) credits that stay for `months`.
-- A reference (the payment) is taken once: a second call with the same one
-- adds nothing. Returns the brain row.
CREATE FUNCTION add_credit_pack(ws uuid, credits numeric, months integer, source text, reference text)
RETURNS jsonb
LANGUAGE plpgsql AS $$
DECLARE
  b     brains;
  owner uuid;
BEGIN
  IF NOT public.is_service_role() THEN
    RAISE EXCEPTION 'add_credit_pack is service only' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF credits IS NULL OR credits <= 0 OR months IS NULL OR months < 1 OR months > 60 THEN
    RAISE EXCEPTION 'credits must be above zero and months between 1 and 60' USING ERRCODE = 'invalid_parameter_value';
  END IF;

  SELECT * INTO b FROM brains WHERE workspace_id = ws FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'workspace % has no brain', ws USING ERRCODE = 'no_data_found';
  END IF;
  SELECT user_id INTO owner FROM workspaces WHERE id = ws;

  INSERT INTO credit_packs (workspace_id, user_id, credits, credits_left, source, reference, expires_at)
  VALUES (ws, owner, credits, credits, coalesce(source, 'purchase'), reference, now() + make_interval(months => months))
  ON CONFLICT DO NOTHING;

  SELECT coalesce(sum(credits_left), 0) INTO b.bought_credits
    FROM credit_packs WHERE workspace_id = ws AND expires_at > now();
  b.status := credit_state(b);
  UPDATE brains SET bought_credits = b.bought_credits, status = b.status WHERE id = b.id
  RETURNING * INTO b;
  RETURN to_jsonb(b);
END;
$$;

-- expire_credit_packs: daily. Packs past their date stop counting.
CREATE FUNCTION expire_credit_packs()
RETURNS jsonb
LANGUAGE plpgsql AS $$
DECLARE
  n integer;
BEGIN
  IF NOT public.is_service_role() THEN
    RAISE EXCEPTION 'expire_credit_packs is service only' USING ERRCODE = 'insufficient_privilege';
  END IF;
  WITH fresh AS (
    SELECT b.id, coalesce((SELECT sum(p.credits_left) FROM credit_packs p
                            WHERE p.workspace_id = b.workspace_id AND p.expires_at > now()), 0) AS bought
      FROM brains b WHERE b.bought_credits > 0
  ), changed AS (
    UPDATE brains b SET bought_credits = f.bought
      FROM fresh f WHERE f.id = b.id AND f.bought <> b.bought_credits
    RETURNING b.id
  )
  SELECT count(*) INTO n FROM changed;
  UPDATE brains b SET status = credit_state(b) WHERE b.mode = 'included' AND b.status <> credit_state(b);
  RETURN jsonb_build_object('changed', n);
END;
$$;

-- set_workspace_plan: put a workspace on a plan and give it that plan's
-- credits. Called by billing; by hand until there is billing.
CREATE FUNCTION set_workspace_plan(ws uuid, plan_code text)
RETURNS jsonb
LANGUAGE plpgsql AS $$
DECLARE
  pl plans;
  b  brains;
BEGIN
  IF NOT public.is_service_role() THEN
    RAISE EXCEPTION 'set_workspace_plan is service only' USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT * INTO pl FROM plans WHERE code = plan_code;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'no plan %', plan_code USING ERRCODE = 'invalid_parameter_value';
  END IF;
  UPDATE workspaces SET plan = pl.code WHERE id = ws;
  SELECT * INTO b FROM brains WHERE workspace_id = ws FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'workspace % has no brain', ws USING ERRCODE = 'no_data_found';
  END IF;
  b.allowance_credits := pl.credits;
  b.overrun_credits := pl.overrun_credits;
  b.status := credit_state(b);
  UPDATE brains SET allowance_credits = b.allowance_credits, overrun_credits = b.overrun_credits, status = b.status
   WHERE id = b.id
  RETURNING * INTO b;
  RETURN to_jsonb(b);
END;
$$;
