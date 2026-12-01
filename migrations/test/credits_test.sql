-- Tests for the credit functions (0022). Runs as tenant_func.
\set ON_ERROR_STOP on
\o /dev/null
SET search_path = tenant_test, public;

CREATE FUNCTION pg_temp.act(role text, uid uuid) RETURNS void LANGUAGE sql AS $$
  SELECT set_config('app.end_user_role', role, false),
         set_config('app.end_user_id', coalesce(uid::text, ''), false);
$$;
SELECT pg_temp.act('service', NULL);

DO $$
DECLARE ws jsonb; wid uuid; b jsonb; old_pack uuid;
BEGIN
  ws := create_workspace('bbbbbbbb-0000-0000-0000-000000000002', 'Credits test');
  wid := (ws->>'id')::uuid;
  -- The brain test may have used this workspace: start clean.
  UPDATE brains SET used_credits_this_period = 0, warned = 0, status = 'ok' WHERE workspace_id = wid;

  -- Free: 200 plan credits, no overrun.
  b := spend_credits(wid, 150);
  ASSERT (b->>'used_credits_this_period')::numeric = 150 AND b->>'status' = 'ok' AND (b->>'warn')::int = 0, 'free 150: ' || b::text;
  b := spend_credits(wid, 20);
  ASSERT (b->>'warn')::int = 80, '80 percent warns once: ' || b::text;
  b := spend_credits(wid, 5);
  ASSERT (b->>'warn')::int = 0, 'no second 80 warning: ' || b::text;
  b := spend_credits(wid, 30);
  ASSERT (b->>'used_credits_this_period')::numeric = 205 AND b->>'status' = 'allowance_used' AND (b->>'warn')::int = 100,
    'free used up: ' || b::text;

  -- A pack lifts the stop. Bought credits are spent, the plan count stays.
  b := add_credit_pack(wid, 100, 12, 'purchase', 'tr_test_1');
  ASSERT (b->>'bought_credits')::numeric = 100 AND b->>'status' = 'ok', 'pack: ' || b::text;
  b := add_credit_pack(wid, 100, 12, 'purchase', 'tr_test_1');
  ASSERT (b->>'bought_credits')::numeric = 100, 'the same payment adds nothing: ' || b::text;
  b := spend_credits(wid, 40);
  ASSERT (b->>'bought_credits')::numeric = 60 AND (b->>'used_credits_this_period')::numeric = 205 AND b->>'status' = 'ok',
    'spent from the pack: ' || b::text;

  -- The pack that expires first goes first; an expired one doesn't count.
  INSERT INTO credit_packs (workspace_id, user_id, credits, credits_left, expires_at)
  VALUES (wid, 'bbbbbbbb-0000-0000-0000-000000000002', 50, 50, now() + interval '1 day') RETURNING id INTO old_pack;
  INSERT INTO credit_packs (workspace_id, user_id, credits, credits_left, expires_at)
  VALUES (wid, 'bbbbbbbb-0000-0000-0000-000000000002', 500, 500, now() - interval '1 day');
  b := spend_credits(wid, 30);
  ASSERT (SELECT credits_left FROM credit_packs WHERE id = old_pack) = 20, 'soonest expiry first';
  ASSERT (b->>'bought_credits')::numeric = 80, 'expired pack not counted: ' || b::text;

  -- A new month: plan credits are back, bought ones stay.
  UPDATE brains SET period_start = date_trunc('month', now()) - interval '1 month' WHERE workspace_id = wid;
  b := spend_credits(wid, 10);
  ASSERT (b->>'used_credits_this_period')::numeric = 10 AND (b->>'bought_credits')::numeric = 80 AND (b->>'warned')::int = 0,
    'new period: ' || b::text;

  -- Pro: 1500 credits and an overrun of 300.
  b := set_workspace_plan(wid, 'pro');
  ASSERT (b->>'allowance_credits')::numeric = 1500 AND (b->>'overrun_credits')::numeric = 300, 'pro: ' || b::text;
  ASSERT (SELECT plan FROM workspaces WHERE id = wid) = 'pro', 'workspace plan';
  UPDATE credit_packs SET credits_left = 0 WHERE workspace_id = wid;
  b := spend_credits(wid, 1500);
  ASSERT b->>'status' = 'overrun' AND (b->>'bought_credits')::numeric = 0, 'pro in the overrun: ' || b::text;
  b := spend_credits(wid, 290);
  ASSERT b->>'status' = 'allowance_used', 'pro past the overrun: ' || b::text;

  -- Daily: a pack past its date stops counting.
  PERFORM add_credit_pack(wid, 25, 12, 'gift', NULL);
  UPDATE credit_packs SET expires_at = now() - interval '1 hour' WHERE workspace_id = wid AND credits_left = 25;
  PERFORM expire_credit_packs();
  ASSERT (SELECT bought_credits FROM brains WHERE workspace_id = wid) = 0, 'expired pack still counted';
  ASSERT (SELECT status FROM brains WHERE workspace_id = wid) = 'allowance_used', 'status after expiry';

  BEGIN PERFORM spend_credits(wid, -1); RAISE EXCEPTION 'negative credits accepted';
  EXCEPTION WHEN invalid_parameter_value THEN NULL; END;
  BEGIN PERFORM set_workspace_plan(wid, 'gold'); RAISE EXCEPTION 'unknown plan accepted';
  EXCEPTION WHEN invalid_parameter_value THEN NULL; END;
  BEGIN PERFORM spend_credits(gen_random_uuid(), 1); RAISE EXCEPTION 'unknown workspace accepted';
  EXCEPTION WHEN no_data_found THEN NULL; END;
END $$;

SELECT pg_temp.act('authenticated', 'bbbbbbbb-0000-0000-0000-000000000002');
DO $$ BEGIN
  BEGIN PERFORM spend_credits(gen_random_uuid(), 1); RAISE EXCEPTION 'user called spend_credits';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM add_credit_pack(gen_random_uuid(), 1, 12, 'gift', NULL); RAISE EXCEPTION 'user called add_credit_pack';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  BEGIN PERFORM set_workspace_plan(gen_random_uuid(), 'pro'); RAISE EXCEPTION 'user called set_workspace_plan';
  EXCEPTION WHEN insufficient_privilege THEN NULL; END;
  ASSERT (SELECT count(*) FROM plans) = 0, 'a user can read plans';
END $$;

\echo 'Credits tests passed'
