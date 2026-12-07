<!--
  One Feed item, edge to edge. Result and Problem cards inform (hide with ✕);
  Check first, Let me pick and Ask me something wait for an answer.
  Check first also swipes: right approves all, left skips all.
-->
<script lang="ts">
	import { onDestroy } from 'svelte';
	import { slide } from 'svelte/transition';
	import HelperIcon from '#lib/components/HelperIcon.svelte';
	import type { Schemas } from '#lib/api/client.ts';
	import { feed, type FeedCard } from '#lib/feed.svelte.ts';
	import { i18n, t, type Key } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/session.svelte.ts';
	import { hostOf, safeURL } from '#lib/links.ts';
	import { columnLabel } from '#lib/lists.ts';
	import { ago, eventWhen, when } from '#lib/time.ts';
	import AddToList from './AddToList.svelte';
	import Picture from './Picture.svelte';
	import BottomSheet from './BottomSheet.svelte';
	import CardView from './CardView.svelte';
	import { textLength } from '#lib/text.ts';
	import SwipeStack from './SwipeStack.svelte';

	let { card }: { card: FeedCard } = $props();

	const isOpen = $derived(card.state === 'open');
	const asks = $derived(['approval', 'pick', 'question'].includes(card.type));
	const count = $derived(Number(card.payload.cards ?? 0));
	const group = $derived(
		card.type === 'problem' ? 'problem' : asks ? 'ask' : card.payload.test ? 'test' : 'result'
	);

	let busy = $state(false);
	let failed = $state(false);
	let sheet = $state(false);
	let pile = $state<Schemas['Card'][]>([]);

	// Check first: per card, skip or keep, and the user's edits.
	let skip = $state<Record<string, boolean>>({});
	let edits = $state<Record<string, Record<string, string>>>({});
	let editing = $state<string | null>(null);
	// Let me pick
	let picked = $state<string[]>([]);
	// A result: the cards (or source links) chosen for "Add to list" (none = all).
	let chosen = $state<string[]>([]);
	let chosenLinks = $state<string[]>([]);
	const toggleLink = (u: string) =>
		(chosenLinks = chosenLinks.includes(u)
			? chosenLinks.filter((x) => x !== u)
			: [...chosenLinks, u]);
	// Ask me something
	let answer = $state('');

	async function openPile() {
		busy = true;
		const { data } = await api.GET('/feed-cards/{feedCardId}', {
			params: { path: { feedCardId: card.id } }
		});
		busy = false;
		if (!data) return (failed = true);
		pile = data.cards;
		skip = {};
		edits = {};
		picked = [];
		chosen = [];
		sheet = true;
	}

	async function decide(body: Schemas['FeedDecision']) {
		busy = true;
		failed = false;
		try {
			const { data } = await api.POST('/feed-cards/{feedCardId}/decision', {
				params: { path: { feedCardId: card.id } },
				body
			});
			if (!data) throw new Error('decision');
			sheet = false;
			feed.update({ ...data, helper: card.helper });
		} catch {
			failed = true;
		} finally {
			busy = false;
		}
	}

	// An email was ignored (sender not on the helper's list): Allow adds
	// the sender to Email this helper's list, then the note goes away.
	const canAllow = $derived(
		card.type === 'problem' &&
			card.payload.ignored_mail === true &&
			card.payload.can_allow === true &&
			!!card.helper_id
	);
	// The list as the API reads it: an array, or tags typed as one line.
	function senderList(v: unknown): string[] {
		if (Array.isArray(v)) return v.filter((x): x is string => typeof x === 'string');
		if (typeof v === 'string') return v.split(/[,; ]+/).filter(Boolean);
		return [];
	}
	async function allowSender() {
		const helperId = card.helper_id!;
		const from = String(card.payload.from ?? '');
		busy = true;
		failed = false;
		try {
			const { data } = await api.GET('/helpers/{helperId}/stack', {
				params: { path: { helperId } }
			});
			const stack = data && structuredClone(data.stack);
			const first = stack?.bricks[0];
			if (!data || !stack || first?.type !== 'when.email' || !from) throw new Error('stack');
			const senders = senderList(first.config.senders);
			if (!senders.includes(from)) first.config = { ...first.config, senders: [...senders, from] };
			const saved = await api.PUT('/helpers/{helperId}/stack', {
				params: { path: { helperId } },
				body: { stack, version: data.version }
			});
			if (!saved.data) throw new Error('save');
			await dismiss();
		} catch {
			failed = true;
		} finally {
			busy = false;
		}
	}

	async function dismiss() {
		const { data } = await api.POST('/feed-cards/{feedCardId}/dismiss', {
			params: { path: { feedCardId: card.id } }
		});
		if (data) feed.update(data);
	}

	// ✕ doesn't remove the card at once: it shrinks to a line with Undo, so
	// you see what went and a second tap can't land on the card below. The
	// card is hidden for good after a few seconds, or when you leave the Feed.
	const HIDE_AFTER = 2500;
	const calm =
		typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
	let hiding = $state(false);
	let closing = $state(false);
	let hideTimer: ReturnType<typeof setTimeout> | undefined;
	let sent = false;

	function hide() {
		hiding = true;
		hideTimer = setTimeout(() => {
			closing = true;
			hideTimer = setTimeout(hideNow, calm ? 0 : 220);
		}, HIDE_AFTER);
	}
	function undo() {
		clearTimeout(hideTimer);
		hiding = closing = false;
	}
	function hideNow() {
		if (sent) return;
		sent = true;
		clearTimeout(hideTimer);
		void dismiss();
	}
	onDestroy(() => {
		if (hiding) hideNow();
	});

	// What follows takes short texts only (Bluesky: 300 characters). A
	// longer one can't be sent on: it is shortened here or skipped.
	const maxChars = $derived(Number(card.payload.max_chars ?? 0));
	const maxFor = $derived(String(card.payload.max_chars_for ?? ''));
	const tooLong = $derived(
		maxChars > 0 &&
			pile.some((c) => {
				const own = typeof c.fields.body === 'string' ? c.fields.body : '';
				return !skip[c.id] && textLength(edits[c.id]?.body ?? own) > maxChars;
			})
	);
	// Known before the pile is opened: a text was too long when it arrived.
	const mustLook = $derived(card.payload.too_long === true);

	function sendChoices() {
		const skipped = pile.filter((c) => skip[c.id]).map((c) => c.id);
		const changed = Object.fromEntries(
			Object.entries(edits).filter(([id, e]) => !skip[id] && Object.keys(e).length > 0)
		);
		if (skipped.length === pile.length) return decide({ state: 'skipped' });
		const hasEdits = Object.keys(changed).length > 0;
		decide({
			state: hasEdits ? 'edited' : 'approved',
			skip: skipped,
			...(hasEdits ? { edits: changed } : {})
		});
	}

	// Swipe on the item (Check first only).
	let dx = $state(0);
	let dragging = false;
	let startX = 0;
	let startT = 0;
	const swipeable = $derived(card.type === 'approval' && isOpen && !busy);
	function down(e: PointerEvent) {
		if (!swipeable || (e.target as HTMLElement).closest('button, a, input, textarea')) return;
		dragging = true;
		startX = e.clientX;
		startT = e.timeStamp;
	}
	function move(e: PointerEvent) {
		if (dragging) dx = e.clientX - startX;
	}
	function up(e: PointerEvent) {
		if (!dragging) return;
		dragging = false;
		const v = dx / Math.max(1, e.timeStamp - startT);
		const width = (e.currentTarget as HTMLElement).clientWidth;
		if (Math.abs(dx) > width * 0.35 || Math.abs(v) > 0.8) {
			if (dx > 0 && mustLook) openPile();
			else decide({ state: dx > 0 ? 'approved' : 'skipped' });
		}
		dx = 0;
	}

	// Where a result came from: links people can open (http(s) only).
	const links = $derived(
		((card.payload.links as { title?: string; url?: string }[] | undefined) ?? [])
			.map((l) => ({ title: l.title ?? '', url: safeURL(l.url) }))
			.filter((l): l is { title: string; url: string } => !!l.url)
	);

	const stateKey = $derived(`feed.state.${card.state}` as Key);

	// The helper saved these to a list itself: no "Add to list" on top.
	const savedTo = $derived(card.payload.saved_to as { id: string; name: string } | undefined);

	// Check first: what's waiting. Drafts nothing will send are "drafts to
	// check"; the first few show right here.
	const drafts = $derived(card.payload.drafts === true);
	const sends = $derived(card.payload.sends !== false);
	// All that follows is Save to a list: the card is an offer to keep
	// them, and shows what the helper found out right away.
	const offerList = $derived(typeof card.payload.list === 'string' ? card.payload.list : '');
	// All that follows is Put in my calendar: the card offers calendar
	// entries, each with its day.
	const forCalendar = $derived(card.payload.calendar === true);
	const checkTitle = $derived(
		offerList
			? t('feed.check.saveTitle', { n: count, name: offerList })
			: forCalendar
				? t('feed.check.calTitle', { n: count })
				: drafts && !sends
					? t('feed.check.draftsTitle', { n: count })
					: sends
						? t('feed.check.title', { n: count })
						: t('feed.check.goOnTitle', { n: count })
	);
	type Preview = {
		title?: string;
		to?: string;
		when?: string;
		subject?: string;
		summary?: string;
		details?: { key: string; value: string }[];
	};
	const checkPreview = $derived(
		((card.payload.preview as Preview[] | undefined) ?? []).filter((p) => p.title)
	);
	// "2026-12-10 19:00" from the helper, said for people.
	function previewWhen(w: string) {
		const [date, time] = w.split(' ');
		return eventWhen(date, time, '', i18n.lang);
	}
</script>

{#snippet savedNote()}
	{#if card.payload.test}
		{t('feed.savedTest', { name: savedTo?.name ?? '' })}
	{:else}
		{t('feed.saved', { name: savedTo?.name ?? '' })}
		<a href="/lists/{savedTo?.id}">{t('lists.open')} →</a>
	{/if}
{/snippet}

{#if hiding}
	<div class="gone" class:closing role="status" in:slide={{ duration: calm ? 0 : 200 }}>
		<div class="gone-in">
			<p>
				<span class="gone-what">{t('feed.hidden')}: {card.title}</span>
				<button class="gone-undo" type="button" onclick={undo}>{t('feed.undo')}</button>
			</p>
			<span class="gone-bar" aria-hidden="true" style:animation-duration="{HIDE_AFTER}ms"></span>
		</div>
	</div>
{:else}
	<article
		class="item {group}"
		class:open={isOpen && asks}
		out:slide={{ duration: calm ? 0 : 200 }}
		style:transform={dx ? `translateX(${dx}px)` : undefined}
		onpointerdown={down}
		onpointermove={move}
		onpointerup={up}
		onpointercancel={() => ((dragging = false), (dx = 0))}
	>
		<p class="meta">
			<span class="avatar" aria-hidden="true"
				><HelperIcon avatar={card.helper?.avatar} size={20} /></span
			>
			<span class="who">{card.helper?.name ?? 'Laamo'}</span>
			<span>· {ago(card.created_at)}</span>
			{#if card.payload.test}<span class="tag">{t('feed.test')}</span>{/if}
			{#if !isOpen || !asks}
				<button class="hide" type="button" aria-label={t('feed.dismiss')} onclick={hide}>
					<svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"
						><path
							d="M6 6l12 12M18 6L6 18"
							stroke="currentColor"
							stroke-width="2.5"
							stroke-linecap="round"
						/></svg
					>
				</button>
			{/if}
		</p>

		{#if card.type === 'approval' && isOpen && offerList && checkPreview.length}
			<!-- An offer to keep what the helper read: all of it is right here. -->
			{#each checkPreview as p, i (i)}
				<div class="found">
					<h3 class="display">{p.title}</h3>
					{#if p.summary}<p class="body lines">{p.summary}</p>{/if}
					{#each p.details ?? [] as d (d.key)}
						<h4>{columnLabel(d.key, i18n.lang) || d.key}</h4>
						<p class="lines">{d.value}</p>
					{/each}
				</div>
			{/each}
			{#if count > checkPreview.length}
				<p class="note">{t('feed.check.more', { n: count - checkPreview.length })}</p>
			{/if}
			<p class="ask">{checkTitle}</p>
		{:else if card.type === 'approval'}
			<h3 class="display">
				{isOpen ? checkTitle : card.title}
			</h3>
			{#if isOpen && checkPreview.length}
				<ul class="preview">
					{#each checkPreview as p, i (i)}
						<li>
							<strong>{p.title}</strong>
							{#if p.when}<span>{previewWhen(p.when)}</span>{/if}
							{#if forCalendar && p.summary}<span class="subject">{p.summary}</span>{/if}
							{#if p.to}<span>→ {p.to}</span>{/if}
							{#if p.subject && p.subject !== p.title}<span class="subject">{p.subject}</span>{/if}
						</li>
					{/each}
					{#if count > checkPreview.length}
						<li class="more">{t('feed.check.more', { n: count - checkPreview.length })}</li>
					{/if}
				</ul>
			{/if}
			{#if isOpen && drafts && !sends}<p class="note">{t('feed.check.draftsHint')}</p>{/if}
		{:else if card.type === 'pick'}
			<h3 class="display">{t('feed.pick.title')}</h3>
		{:else}
			<h3 class="display">{card.type === 'question' ? (card.body ?? card.title) : card.title}</h3>
		{/if}
		{#if card.type === 'result' && typeof card.payload.image === 'string'}
			<Picture path={card.payload.image} alt={card.body ?? ''} />
		{/if}
		{#if card.body && card.type !== 'question' && card.type !== 'approval' && card.type !== 'pick'}
			<p class="body">{card.body}</p>
		{/if}

		{#if isOpen && asks}
			{#if card.expires_at}<p class="due">
					{t('feed.expires', { when: when(card.expires_at, i18n.lang) })}
				</p>{/if}
			{#if card.type === 'approval'}
				{#if mustLook}<p class="due long">
						{t('feed.check.mustShorten', { who: maxFor, max: maxChars })}
					</p>{/if}
				<div class="actions three">
					<button
						class="btn primary"
						disabled={busy || mustLook}
						onclick={() => decide({ state: 'approved' })}
						>{offerList
							? t('feed.check.save')
							: forCalendar
								? t('feed.check.calAdd')
								: t('feed.check.approveAll')}</button
					>
					<button class="btn" disabled={busy} onclick={openPile}>{t('feed.check.look')}</button>
					<button class="btn" disabled={busy} onclick={() => decide({ state: 'skipped' })}
						>{offerList ? t('feed.check.dontSave') : t('feed.check.skipAll')}</button
					>
				</div>
			{:else if card.type === 'pick'}
				<div class="actions">
					<button class="btn primary wide" disabled={busy} onclick={openPile}
						>{t('feed.pick.swipe', { n: Number(card.payload.cards ?? 0) })} →</button
					>
				</div>
			{:else if card.type === 'question'}
				{@const answers = (card.payload.answers as string[] | undefined) ?? []}
				{#if answers.length}
					<div class="answers">
						{#each answers as a (a)}
							<button
								class="btn"
								disabled={busy}
								onclick={() => decide({ state: 'answered', answer: a })}>{a}</button
							>
						{/each}
					</div>
				{/if}
				{#if card.payload.free_text !== false}
					<form
						class="free"
						onsubmit={(e) => {
							e.preventDefault();
							if (answer.trim()) decide({ state: 'answered', answer: answer.trim() });
						}}
					>
						<input
							bind:value={answer}
							placeholder={t('feed.question.placeholder')}
							aria-label={t('feed.question.placeholder')}
						/>
						<button class="btn primary" disabled={busy || !answer.trim()}
							>{t('feed.question.send')}</button
						>
					</form>
				{/if}
			{/if}
		{:else if asks}
			<p class="done">{t(stateKey)}</p>
		{:else if card.type === 'result' && links.length}
			<ul class="links" aria-label={t('feed.sources')}>
				{#each links as l (l.url)}
					<li>
						<a href={l.url} target="_blank" rel="noopener noreferrer nofollow">
							<span class="ltitle">{l.title || hostOf(l.url)}</span>
							<span class="lhost">{hostOf(l.url)} ↗</span>
						</a>
						{#if !savedTo}<button
								class="pick-link"
								aria-pressed={chosenLinks.includes(l.url)}
								aria-label={t('lists.choose')}
								onclick={() => toggleLink(l.url)}>{chosenLinks.includes(l.url) ? '✓' : '+'}</button
							>{/if}
					</li>
				{/each}
			</ul>
			{#if !savedTo}<AddToList
					feedCardId={card.id}
					links={{ chosen: chosenLinks, all: links.map((l) => l.url) }}
					quiet
					ondone={() => (chosenLinks = [])}
				/>{/if}
		{/if}
		{#if card.type === 'result' && savedTo}
			<p class="saved">{@render savedNote()}</p>
		{/if}
		{#if card.type === 'result' && count > 1}
			<button class="link" type="button" onclick={openPile}
				>{t('feed.showAll', { n: count })} →</button
			>
		{/if}
		{#if canAllow}
			<button class="btn" type="button" disabled={busy} onclick={allowSender}
				>{t('feed.allowSender')}</button
			>
		{/if}
		{#if card.type === 'problem' && card.helper_id}
			<a class="link" href="/helpers/{card.helper_id}">{t('feed.openHelper')} →</a>
		{/if}
		{#if failed}<p class="failed" role="alert">{t('feed.failed')}</p>{/if}
	</article>
{/if}

{#if card.type === 'pick'}
	<BottomSheet bind:open={sheet} title={t('feed.pick.title')}>
		<SwipeStack
			items={pile}
			ondecide={(c, keep) => {
				if (keep) picked = [...picked, c.id];
				if (c === pile[pile.length - 1]) decide({ state: 'answered', picked });
			}}
		>
			{#snippet item(c)}<CardView card={c} />{/snippet}
		</SwipeStack>
	</BottomSheet>
{:else if card.type === 'approval'}
	<BottomSheet bind:open={sheet} title={checkTitle}>
		<ul class="pile">
			{#each pile as c (c.id)}
				<li class:skipped={skip[c.id]}>
					<CardView
						card={c}
						bind:edits={edits[c.id]}
						editing={editing === c.id}
						{maxChars}
						{maxFor}
					/>
					<div class="row">
						<button
							class="btn"
							type="button"
							aria-pressed={!skip[c.id]}
							onclick={() => (skip = { ...skip, [c.id]: !skip[c.id] })}
							>{skip[c.id] ? t('feed.check.approve') : t('swipe.skip')}</button
						>
						{#if !skip[c.id]}
							<button
								class="btn"
								type="button"
								onclick={() => (editing = editing === c.id ? null : c.id)}
								>{editing === c.id ? t('sheet.close') : t('feed.check.edit')}</button
							>
						{/if}
					</div>
				</li>
			{/each}
		</ul>
		{#snippet footer()}
			<button class="btn primary wide" disabled={busy || tooLong} onclick={sendChoices}
				>{offerList
					? pile.every((c) => skip[c.id])
						? t('feed.check.dontSave')
						: t('feed.check.saveTo', { name: offerList })
					: forCalendar && !pile.every((c) => skip[c.id])
						? t('feed.check.calAdd')
						: t('feed.check.done')}</button
			>
		{/snippet}
	</BottomSheet>
{:else}
	<BottomSheet bind:open={sheet} title={card.title}>
		<ul class="pile">
			{#each pile as c (c.id)}
				<li class="pick-row">
					<div class="grow"><CardView card={c} /></div>
					{#if !savedTo}<button
							class="pick-link"
							aria-pressed={chosen.includes(c.id)}
							aria-label={t('lists.choose')}
							onclick={() =>
								(chosen = chosen.includes(c.id)
									? chosen.filter((x) => x !== c.id)
									: [...chosen, c.id])}>{chosen.includes(c.id) ? '✓' : '+'}</button
						>{/if}
				</li>
			{/each}
		</ul>
		{#snippet footer()}
			{#if savedTo}
				<p class="saved">{@render savedNote()}</p>
			{:else if pile.length}
				<AddToList feedCardId={card.id} cardIds={chosen} ondone={() => (chosen = [])} />
			{/if}
		{/snippet}
	</BottomSheet>
{/if}

<style>
	/* A hidden card's line: what went, Undo on the left (the ✕ was on the
	   right, so a second tap there hits nothing). */
	.gone {
		display: grid;
		grid-template-rows: 1fr;
		background: var(--gray-50);
		border-bottom: var(--border);
		transition: grid-template-rows 200ms ease;
	}
	.gone.closing {
		grid-template-rows: 0fr;
		border-bottom-width: 0;
	}
	.gone-in {
		overflow: hidden;
		min-height: 0;
		position: relative;
	}
	.gone p {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		margin: 0;
		padding: var(--space-2) var(--gutter);
		min-height: var(--tap-min);
		color: var(--muted);
	}
	.gone-what {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.gone-undo {
		flex: none;
		min-height: var(--tap-min);
		padding: 0 var(--space-2);
		border: 0;
		background: none;
		font: inherit;
		font-weight: 700;
		color: var(--ink);
		text-decoration: underline;
		cursor: pointer;
	}
	.gone-bar {
		position: absolute;
		left: 0;
		bottom: 0;
		height: 2px;
		width: 100%;
		background: var(--muted);
		transform-origin: left;
		animation: gone-run linear forwards;
	}
	@keyframes gone-run {
		to {
			transform: scaleX(0);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.gone {
			transition: none;
		}
		.gone-bar {
			animation: none;
			display: none;
		}
	}
	.pick-link {
		flex: none;
		width: var(--tap-min);
		height: var(--tap-min);
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
		background: var(--white);
		font: inherit;
		font-weight: 700;
		cursor: pointer;
	}
	.pick-link[aria-pressed='true'] {
		background: var(--ink);
		color: var(--white);
	}
	.pick-row {
		display: flex;
		align-items: flex-start;
		gap: var(--space-3);
	}
	.grow {
		flex: 1;
		min-width: 0;
	}
	.item {
		position: relative;
		padding: var(--space-4) var(--gutter);
		border-bottom: var(--border);
		background: var(--white);
		touch-action: pan-y;
		transition: transform var(--motion-base) var(--ease);
	}
	/* Waiting for you: a red Ask me bar on the left. */
	.item.open::before {
		content: '';
		position: absolute;
		left: 0;
		top: 0;
		bottom: 0;
		width: 4px;
		background: var(--brick-red);
	}
	.meta {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		margin: 0 0 var(--space-1);
		color: var(--muted);
		font-size: var(--text-sm);
		font-weight: 600;
	}
	.who {
		color: var(--ink);
	}
	.tag {
		padding: 0 var(--space-2);
		border-radius: var(--radius-small);
		background: var(--brick-yellow);
		color: var(--on-yellow);
		font-size: 12px;
	}
	.hide {
		margin: calc(var(--space-3) * -1) calc(var(--space-3) * -1) calc(var(--space-3) * -1) auto;
		width: 44px;
		height: 44px;
		border: 0;
		background: none;
		color: var(--muted);
		cursor: pointer;
	}
	h3 {
		margin: 0;
		font-size: var(--text-lg);
	}
	.problem h3 {
		color: var(--danger);
	}
	.body {
		margin: var(--space-1) 0 0;
		white-space: pre-line;
	}
	.due.long {
		color: var(--danger);
		font-weight: 600;
	}
	.due,
	.done {
		margin: var(--space-1) 0 0;
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.done {
		font-weight: 700;
	}
	.actions {
		display: flex;
		gap: var(--space-2);
		margin-top: var(--space-3);
	}
	/* Check first: the primary action gets its own row on a phone. */
	.actions.three {
		display: grid;
		grid-template-columns: 1fr 1fr;
	}
	.actions.three .btn {
		padding: 0 var(--space-2);
		white-space: nowrap;
	}
	.actions.three .btn.primary {
		grid-column: 1 / -1;
	}
	.answers {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
		margin-top: var(--space-3);
	}
	.free {
		display: flex;
		gap: var(--space-2);
		margin-top: var(--space-3);
	}
	.free input {
		flex: 1;
		min-width: 0;
		min-height: var(--tap-min);
		padding: 0 var(--space-3);
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
		font: inherit;
	}
	.link {
		display: inline-flex;
		align-items: center;
		margin-top: var(--space-2);
		padding: 0;
		color: inherit;
		text-decoration: none;
		min-height: 40px;
		border: 0;
		background: none;
		font-weight: 700;
		cursor: pointer;
	}
	.links {
		list-style: none;
		margin: var(--space-3) 0 0;
		padding: 0;
		border-top: var(--border);
	}
	.links li {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		border-bottom: var(--border);
	}
	.links a {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		padding: var(--space-2) 0;
		min-height: var(--tap-min);
		justify-content: center;
		color: var(--ink);
		text-decoration: none;
	}
	.ltitle {
		font-weight: 600;
		line-height: 1.3;
	}
	.lhost {
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.failed {
		margin: var(--space-2) 0 0;
		color: var(--danger);
		font-weight: 600;
	}
	.pile {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.pile li {
		padding: var(--space-4) 0;
		border-bottom: var(--border);
	}
	.pile li.skipped {
		opacity: 0.45;
	}
	.row {
		display: flex;
		gap: var(--space-2);
		margin-top: var(--space-3);
	}
	.preview {
		list-style: none;
		margin: var(--space-2) 0 0;
		padding: 0;
		border-top: var(--border);
	}
	.preview li {
		display: flex;
		flex-direction: column;
		padding: var(--space-2) 0;
		border-bottom: var(--border);
		font-size: var(--text-sm);
	}
	.preview span {
		color: var(--muted);
	}
	.preview .subject {
		color: var(--ink);
	}
	.preview .more {
		color: var(--muted);
	}
	.found {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.found + .found {
		margin-top: var(--space-3);
		padding-top: var(--space-3);
		border-top: var(--border);
	}
	.found h4 {
		margin: var(--space-3) 0 0;
		font-size: var(--text-sm);
		color: var(--muted);
		font-weight: 700;
	}
	.found p {
		margin: var(--space-1) 0 0;
	}
	.lines {
		white-space: pre-line;
	}
	.ask {
		margin: var(--space-3) 0 0;
		font-weight: 700;
	}
	.note {
		margin: var(--space-2) 0 0;
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.saved {
		margin: var(--space-2) 0 0;
		color: var(--muted);
		font-size: var(--text-sm);
	}
</style>
