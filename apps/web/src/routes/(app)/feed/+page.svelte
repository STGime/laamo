<script lang="ts">
	import HelperIcon from '#lib/components/HelperIcon.svelte';
	import { page } from '$app/state';
	import FeedItem from '#lib/components/FeedItem.svelte';
	import PageHeader from '#lib/components/PageHeader.svelte';
	import { feed, listen, type Filter } from '#lib/feed.svelte.ts';
	import { t, type Key } from '#lib/i18n/index.svelte.ts';
	import { api, session } from '#lib/session.svelte.ts';
	import type { Schemas } from '#lib/api/client.ts';
	import { busy, progressText } from '#lib/progress.ts';
	import { push } from '#lib/push.svelte.ts';

	const filters: { id: Filter; key: Key }[] = [
		{ id: 'all', key: 'feed.filter.all' },
		{ id: 'needs_me', key: 'feed.filter.needsMe' },
		{ id: 'results', key: 'feed.filter.results' }
	];

	// A link can open a tab: /feed?filter=needs_me (e.g. from a waiting brick).
	const linked = page.url.searchParams.get('filter');
	$effect(() => {
		if (!session.workspace) return;
		feed.load(filters.some((f) => f.id === linked) ? (linked as Filter) : undefined);
		return listen(
			() => feed.load(),
			() => session.fresh()
		);
	});

	// Helpers: how many (the empty Feed says "waiting" instead of offering a
	// first helper), and which are running now (a working card on top).
	let helpers = $state<Schemas['Helper'][] | null>(null);
	const helperCount = $derived(helpers?.length ?? null);
	const working = $derived((helpers ?? []).filter((h) => h.run && busy(h.run)));
	// Answers can arrive out of order while a run moves fast: only the answer
	// to the latest question counts, or an old "step 2 of 5" would stay.
	let asked = 0;
	function loadHelpers() {
		const ws = session.workspace;
		if (!ws) return;
		const mine = ++asked;
		api
			.GET('/workspaces/{workspaceId}/helpers', { params: { path: { workspaceId: ws.id } } })
			.then(({ data }) => {
				if (!data || mine !== asked) return;
				const before = working.length;
				helpers = data.helpers;
				// A run just ended: its result card belongs in the Feed now.
				if (data.helpers.filter((h) => h.run && busy(h.run)).length < before) feed.load();
			});
	}
	$effect(() => {
		if (!session.workspace) return;
		loadHelpers();
		// While a working card shows, look again every few seconds too: a
		// missed live update must not leave it there after the run is done.
		return listen(
			loadHelpers,
			() => session.fresh(),
			['run', 'step', 'reload'],
			() => working.length > 0
		);
	});

	const pct = $derived(
		feed.brain && feed.brain.allowance_credits > 0
			? Math.round((feed.brain.credits_left / feed.brain.allowance_credits) * 100)
			: null
	);

	// The meter: the bar is the plan's credits, the number what you have in
	// all (bought credits are extra and stay from period to period).
	const creditsLeft = $derived(
		feed.brain ? Math.floor(feed.brain.credits_left) + Math.floor(feed.brain.bought_credits) : 0
	);
	const creditsTitle = $derived.by(() => {
		const b = feed.brain;
		if (!b) return '';
		if (b.state === 'overrun') return t('feed.creditsOverrun');
		if (b.state === 'used_up') return t('feed.creditsUsedUp');
		const plan = { left: Math.floor(b.credits_left), total: Math.round(b.allowance_credits) };
		return b.bought_credits > 0
			? t('feed.creditsTitleBought', { ...plan, bought: Math.floor(b.bought_credits) })
			: t('feed.creditsTitle', plan);
	});
</script>

<PageHeader title={t('feed.title')}>
	{#snippet right()}
		{#if feed.brain && pct !== null && feed.brain.mode === 'included'}
			<span class="brain" title={creditsTitle}>
				<span class="bar" aria-hidden="true"
					><span style:width="{pct}%" class:low={pct < 15}></span></span
				>
				{t('feed.credits', { n: creditsLeft })}
			</span>
		{/if}
	{/snippet}
</PageHeader>

<div class="pills" role="tablist">
	{#each filters as f (f.id)}
		<button
			type="button"
			role="tab"
			aria-selected={feed.filter === f.id}
			onclick={() => feed.load(f.id)}
		>
			{t(f.key)}
			{#if f.id === 'needs_me' && feed.needsMe > 0}<span class="count">{feed.needsMe}</span>{/if}
		</button>
	{/each}
</div>

<!-- Once there are helpers: offer notifications, so nobody has to look in. -->
{#if push.offer && helperCount !== null && helperCount > 0}
	<section class="nudge" aria-labelledby="nudge-title">
		<p id="nudge-title"><strong>{t('push.nudge.title')}</strong></p>
		<p class="nsub">{t('push.nudge.body')}</p>
		<div class="nbtns">
			<button type="button" class="btn primary" disabled={push.busy} onclick={() => push.enable()}
				>{t('push.turnOn')}</button
			>
			<button type="button" class="btn" onclick={() => push.later()}>{t('push.later')}</button>
		</div>
	</section>
{/if}

{#each working as h (h.id)}
	<a class="working" href="/helpers/{h.id}">
		<span class="avatar" aria-hidden="true"><HelperIcon avatar={h.avatar} size={28} /></span>
		<span class="wtext">
			<strong>{h.name}</strong>
			{#if h.run}<span class="wline">{progressText(h.run)}</span>
				{#if h.run.steps > 0}<span class="wbar" aria-hidden="true"
						><span style:width="{(Math.min(h.run.step, h.run.steps) / h.run.steps) * 100}%"
						></span></span
					>{/if}{/if}
		</span>
	</a>
{/each}

{#if feed.cards.length}
	{#each feed.cards as card (card.id)}
		<FeedItem {card} />
	{/each}
	{#if feed.hasMore}
		<div class="more">
			<button class="btn wide" disabled={feed.loading} onclick={() => feed.more()}
				>{t('feed.more')}</button
			>
		</div>
	{/if}
{:else if feed.failed}
	<p class="note">
		{feed.failed < 0 ? t('error.offline') : t('feed.loadFailed', { status: feed.failed })}
	</p>
{:else if feed.loaded && feed.filter === 'all' && helperCount !== null && helperCount > 0 && !working.length}
	<p class="note">{t('feed.empty.waiting')}</p>
	<div class="cta">
		<a class="btn primary wide" href="/helpers">{t('feed.empty.runOne')}</a>
	</div>
{:else if feed.loaded && feed.filter === 'all' && helperCount === 0}
	<!-- Empty state: an example result, not an illustration. -->
	<section class="empty">
		<h2>{t('feed.empty.title')}</h2>
		<p>{t('feed.empty.body')}</p>
	</section>
	<article class="example" aria-label="Example">
		<p class="meta"><span aria-hidden="true">📰</span> {t('feed.empty.exampleHelper')} · 07:30</p>
		<h3 class="display">{t('feed.empty.exampleTitle')}</h3>
		<p>{t('feed.empty.exampleBody')}</p>
	</article>
	<div class="cta">
		<a class="btn primary wide" href="/new">{t('feed.empty.cta')}</a>
	</div>
{:else if feed.loaded && feed.filter !== 'all'}
	<p class="note">{t('feed.empty.title')}</p>
{/if}

<style>
	.nudge {
		margin: var(--space-3) var(--gutter);
		padding: var(--space-3) var(--space-4);
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
	}
	.nudge p {
		margin: 0;
	}
	.nsub {
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.nbtns {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
		margin-top: var(--space-3);
	}
	.working {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		margin: var(--space-3) var(--gutter);
		padding: var(--space-3) var(--space-4);
		border: 2px solid var(--brick-blue);
		border-radius: var(--radius-control);
		color: inherit;
		text-decoration: none;
	}
	.working .avatar {
		font-size: 24px;
	}
	.wtext {
		flex: 1;
		display: flex;
		flex-direction: column;
	}
	.wline {
		font-size: var(--text-sm);
		font-weight: 700;
	}
	.wbar {
		display: block;
		height: 6px;
		margin-top: var(--space-1);
		border-radius: 3px;
		background: var(--gray-200);
		overflow: hidden;
	}
	.wbar span {
		display: block;
		height: 100%;
		background: var(--brick-blue);
		transition: width var(--motion-base) var(--ease);
	}
	.brain {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		white-space: nowrap;
	}
	.bar {
		width: 48px;
		height: 8px;
		border-radius: 4px;
		background: var(--gray-200);
		overflow: hidden;
	}
	.bar span {
		display: block;
		height: 100%;
		background: var(--brick-purple);
	}
	.bar span.low {
		background: var(--brick-red);
	}
	.pills {
		display: flex;
		gap: var(--space-2);
		padding: 0 var(--gutter) var(--space-3);
		border-bottom: var(--border);
		overflow-x: auto;
	}
	.pills button {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		min-height: 40px;
		padding: 0 var(--space-4);
		border: 0;
		border-radius: 20px;
		background: var(--gray-50);
		font-weight: 700;
		white-space: nowrap;
		cursor: pointer;
	}
	.pills button[aria-selected='true'] {
		background: var(--ink);
		color: var(--white);
	}
	.count {
		min-width: 20px;
		height: 20px;
		padding: 0 6px;
		border-radius: 10px;
		background: var(--accent);
		color: var(--on-red);
		font-size: 12px;
		line-height: 20px;
		text-align: center;
	}
	.note {
		padding: var(--space-5) var(--gutter);
		margin: 0;
		color: var(--muted);
	}
	.more {
		padding: var(--space-4) var(--gutter);
	}
	.empty {
		padding: var(--space-5) var(--gutter) var(--space-3);
	}
	.empty p {
		margin: var(--space-2) 0 0;
		color: var(--muted);
	}
	.example {
		padding: var(--space-4) var(--gutter);
		border-top: var(--border);
		border-bottom: var(--border);
		opacity: 0.75;
	}
	.example h3 {
		margin: var(--space-1) 0;
		font-size: var(--text-lg);
	}
	.example p {
		margin: 0;
	}
	.meta {
		color: var(--muted);
		font-size: var(--text-sm);
		font-weight: 600;
	}
	/* One primary action, anchored above the tab bar. */
	.cta {
		position: fixed;
		bottom: calc(var(--tabbar-height) + env(safe-area-inset-bottom));
		left: 50%;
		transform: translateX(-50%);
		width: 100%;
		max-width: var(--column-max);
		padding: var(--space-3) var(--gutter);
		background: var(--white);
	}
</style>
