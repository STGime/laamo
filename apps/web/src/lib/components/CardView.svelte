<!-- One card from a pile (a search result, a business, a draft, a photo of a receipt). With `edits`, text fields become editable. -->
<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { i18n, t, type Key } from '#lib/i18n/index.svelte.ts';
	import { mailto, safeURL } from '#lib/links.ts';
	import { eventWhen } from '#lib/time.ts';
	import { textLength } from '#lib/text.ts';
	import { columnLabel, morePictures, osmSource, READING } from '#lib/lists.ts';
	import { homesOf, pinsOf } from '#lib/homes.ts';
	import HomePhoto from './HomePhoto.svelte';
	import MapThumb from './MapThumb.svelte';
	import Picture from './Picture.svelte';

	let {
		card,
		edits = $bindable(),
		editing = false,
		maxChars = 0,
		maxFor = ''
	}: {
		card: Schemas['Card'];
		edits?: Record<string, string>;
		editing?: boolean;
		/** The most characters the text may have where it goes next (0: any), and who says so. */
		maxChars?: number;
		maxFor?: string;
	} = $props();

	const text = (k: string) => {
		const v = card.fields[k];
		return typeof v === 'string' ? v.trim() : '';
	};
	// A photo the helper read (Read the photo), e.g. a receipt: the details
	// pulled out of it. All of them can be corrected or filled in, also the
	// ones that weren't found.
	const RECEIPT = [
		'vendor',
		'date',
		'total',
		'net',
		'vat_rate',
		'vat_amount',
		'currency',
		'invoice_number'
	];
	const photo = $derived(card.kind === 'photo');
	const details = $derived(photo ? RECEIPT.filter((k) => k in card.fields) : []);
	const heading = $derived(
		text('title') ||
			text('name') ||
			text('subject') ||
			text('page_title') ||
			(photo ? text('vendor') || text('image_alt') : '')
	);
	const body = $derived(text('summary') || text('body') || text('snippet') || text('page_text'));
	const email = $derived(text('email'));
	// A summary the helper wrote is read whole; a page's text only starts.
	const bodyMax = $derived(text('summary') ? 2000 : 320);
	// What a helper read out of an email or a letter: what to do, the
	// dates, the amounts.
	// Also the things to get (a recipe's ingredients), which go onto a
	// checklist one by one.
	const reading = $derived([...READING, 'items'].filter((k) => k !== 'summary' && text(k) !== ''));
	const host = $derived.by(() => {
		const u = text('url') || text('website');
		try {
			return u
				? new URL(u.includes('://') ? u : `https://${u}`).hostname.replace(/^www\./, '')
				: '';
		} catch {
			return '';
		}
	});
	// Fields a person may change before something goes out.
	const href = $derived(safeURL(text('url') || text('website')));
	// A calendar entry a helper proposes: its day, time and place can all be
	// set right before it goes into the calendar, also the ones not found.
	const event = $derived(card.kind === 'event');
	const EVENT = ['title', 'date', 'time', 'end_time', 'place', 'summary'];
	const editable = $derived(
		event
			? EVENT
			: [
					...['email', 'subject', 'title', 'body', 'items'].filter((k) => text(k) !== ''),
					...details
				]
	);
	const OWN_LABEL = ['email', 'subject', 'title', 'body'];
	const label = (k: string) =>
		event && k === 'summary'
			? t('field.note')
			: OWN_LABEL.includes(k)
				? t(`field.${k}` as Key)
				: columnLabel(k, i18n.lang);
	const hint = (k: string) =>
		event && k === 'date' ? 'YYYY-MM-DD' : event && k.endsWith('time') ? 'HH:MM' : undefined;
	const untrusted = (k: string) => card.trust[k] === 'untrusted';
	// An email the helper received: who sent it, and whether Laamo could
	// check the sender (anyone can write any From).
	const sender = $derived(
		untrusted('from') && text('from')
			? [text('from_name'), text('from_name') ? `(${text('from')})` : text('from')]
					.filter(Boolean)
					.join(' ')
			: ''
	);
	const senderChecked = $derived(
		text('from_signed') === 'yes' && card.trust.from_signed === 'user_entered'
	);
	// Map data must name its source (OpenStreetMap's licence).
	const fromMap = $derived(osmSource(card.source_url));
	// A business: where it is, how far, when it's open, how to call.
	const business = $derived(card.kind === 'business');
	const location = $derived(text('location'));
	const km = $derived(typeof card.fields.distance_km === 'number' ? card.fields.distance_km : null);
	const from = $derived(text('distance_from'));
	const away = $derived(
		km == null
			? ''
			: km < 1
				? t(from ? 'osm.metersFrom' : 'osm.metersAway', { n: Math.round(km * 1000), place: from })
				: t(from ? 'osm.kmFrom' : 'osm.kmAway', { n: km, place: from })
	);
	const phone = $derived(text('phone'));
	// Something with a price found on the web (a dish on a menu, a product):
	// the price is the news. The page's text it was read from is left out.
	const price = $derived(text('price'));
	const offer = $derived(price !== '' && !photo);
	// Homes for several families: one each, with what it costs them.
	const homes = $derived(homesOf(card.fields.homes));
	const mapSearch = $derived(
		text('address')
			? `https://www.openstreetmap.org/search?query=${encodeURIComponent(text('address'))}`
			: null
	);
	// A draft to someone: open it in the user's own mail app, or copy it.
	const draft = $derived(
		text('body') && email
			? mailto(
					edits?.email ?? email,
					edits?.subject ?? text('subject'),
					edits?.body ?? text('body')
				)
			: null
	);
	let copied = $state(false);
	async function copyDraft() {
		const subject = edits?.subject ?? text('subject');
		await navigator.clipboard?.writeText(
			(subject ? subject + '\n\n' : '') + (edits?.body ?? text('body'))
		);
		copied = true;
		setTimeout(() => (copied = false), 2000);
	}

	function value(k: string) {
		return edits?.[k] ?? text(k);
	}
	// The text as it will go out, counted the way the networks count.
	const chars = $derived(textLength(edits?.body ?? text('body')));
	const over = $derived(maxChars > 0 ? chars - maxChars : 0);
	function set(k: string, v: string) {
		const next = { ...(edits ?? {}) };
		if (v === text(k)) delete next[k];
		else next[k] = v;
		edits = next;
	}
</script>

<div class="card">
	{#if editing}
		{#each editable as k (k)}
			<label>
				<span>{label(k)}</span>
				{#if k === 'body' || k === 'items'}
					<textarea
						rows={k === 'items' ? 8 : 5}
						value={value(k)}
						aria-invalid={k === 'body' && over > 0}
						oninput={(e) => set(k, e.currentTarget.value)}></textarea>
					{#if k === 'body' && maxChars > 0}
						<span class="count" class:over={over > 0} aria-live="polite"
							>{over > 0
								? t('feed.check.tooLong', { over, who: maxFor })
								: t('feed.check.chars', { n: chars, max: maxChars, who: maxFor })}</span
						>
					{/if}
				{:else}
					<input
						type={k === 'email'
							? 'email'
							: event && k === 'date'
								? 'date'
								: event && k.endsWith('time')
									? 'time'
									: 'text'}
						placeholder={hint(k)}
						value={value(k)}
						oninput={(e) => set(k, e.currentTarget.value)}
					/>
				{/if}
			</label>
		{/each}
	{:else}
		{#if heading}<h3 class="display">
				{edits?.title ?? edits?.subject ?? (photo ? edits?.vendor : undefined) ?? heading}
			</h3>{/if}
		{#if details.length}
			<dl class="details">
				{#each details as k (k)}
					<div>
						<dt>{label(k)}</dt>
						<dd>{value(k) || '–'}</dd>
					</div>
				{/each}
			</dl>
		{/if}
		{#if event}
			<p class="when">
				{eventWhen(value('date'), value('time'), value('end_time'), i18n.lang)}
			</p>
			{#if value('place')}<p class="where">{value('place')}</p>{/if}
		{/if}
		{#if sender}
			<p class="host">
				✉️ {sender} · {t(senderChecked ? 'feed.senderChecked' : 'feed.senderNotChecked')}
			</p>
		{/if}
		{#if offer}
			<p class="price display">{price}</p>
			{#if text('sizes')}<p class="facts">{text('sizes')}</p>{/if}
			{#if text('also')}<p class="facts">{text('also')}</p>{/if}
			{#if !business && text('address')}<p class="where">{text('address')}</p>{/if}
		{/if}
		{#if homes.length}
			<p class="facts">{[t('homes.total'), text('homes_apart')].filter(Boolean).join(' · ')}</p>
			<ul class="homes">
				{#each homes as h, i (i)}
					<li>
						{#if h.photo}<HomePhoto id={h.photo} alt={h.name} />{/if}
						<p class="line"><strong>{h.for}</strong><strong>{h.price}</strong></p>
						{#if h.url}<a href={h.url} target="_blank" rel="noopener noreferrer nofollow"
								>{h.name || t('homes.open')} ↗</a
							>{:else}{h.name}{/if}
						<p class="facts">
							{[
								h.location,
								h.guests && t('homes.guests', { n: h.guests }),
								h.bedrooms &&
									t(h.bedrooms === 1 ? 'homes.bedroom' : 'homes.bedrooms', { n: h.bedrooms }),
								h.rating && `★ ${h.rating.toLocaleString(i18n.lang)}`
							]
								.filter(Boolean)
								.join(' · ')}
						</p>
					</li>
				{/each}
			</ul>
			{#if pinsOf(homes)}<MapThumb pins={pinsOf(homes)} />{/if}
			<p class="host">{t('homes.note')}</p>
		{/if}
		{#if business}
			{#if text('address') || away}
				<p class="where">{[text('address'), away].filter(Boolean).join(' · ')}</p>
			{/if}
			{#if phone || text('opening_hours')}
				<p class="facts">
					{#if phone}<a href="tel:{phone.replace(/[^\d+]/g, '')}">{phone}</a>{/if}
					{#if phone && text('opening_hours')}·{/if}
					{text('opening_hours')}
				</p>
			{/if}
		{/if}
		{#if email}<p class="email">→ {edits?.email ?? email}</p>{/if}
		{#if body && !offer && !homes.length}<p class="body">
				{(edits?.body ?? (event ? edits?.summary : undefined) ?? body).slice(
					0,
					bodyMax
				)}{body.length > bodyMax ? '…' : ''}
			</p>{/if}
		{#if event && text('for')}<p class="host">{text('for')}</p>{/if}
		{#if over > 0}<p class="count over" role="alert">
				{t('feed.check.tooLong', { over, who: maxFor })}
			</p>{/if}
		{#each reading as k (k)}
			<div class="reading">
				<strong>{columnLabel(k, i18n.lang)}</strong>
				<p>{value(k)}</p>
			</div>
		{/each}
		{#if host}
			<p class="host">
				{#if href}<a {href} target="_blank" rel="noopener noreferrer nofollow">{host} ↗</a
					>{:else}{host}{/if}{#if untrusted('url') || untrusted('title')}&nbsp;· {t(
						'feed.fromWeb'
					)}{/if}
			</p>
		{/if}
		{#if draft}
			<div class="send">
				<a class="btn" href={draft}>{t('draft.open')}</a>
				<button type="button" class="btn" onclick={copyDraft}
					>{copied ? t('lists.copied') : t('draft.copy')}</button
				>
			</div>
		{/if}
		{#if text('image')}<Picture path={text('image')} alt={text('image_alt')} />{/if}
		{#each morePictures(card.fields) as more (more)}<Picture path={more} />{/each}
		{#if business && location}<MapThumb {location} href={fromMap} />{/if}
		{#if offer && !location && text('address')}
			<MapThumb address={text('address')} href={mapSearch} />
			<p class="host">
				<a
					href="https://www.openstreetmap.org/copyright"
					target="_blank"
					rel="noopener noreferrer nofollow">{t('osm.credit')}</a
				>
				·
				<a href="https://www.geoapify.com/" target="_blank" rel="noopener noreferrer"
					>{t('osm.poweredBy')}</a
				>
			</p>
		{/if}
		{#if fromMap}
			<p class="host">
				<a href={fromMap} target="_blank" rel="noopener noreferrer nofollow">{t('osm.credit')}</a>
				·
				<a href="https://www.geoapify.com/" target="_blank" rel="noopener noreferrer"
					>{t('osm.poweredBy')}</a
				>
			</p>
		{/if}
	{/if}
</div>

<style>
	.reading strong {
		font-size: var(--text-sm);
		color: var(--muted);
	}
	.reading p {
		margin: 0;
		white-space: pre-line;
		overflow-wrap: anywhere;
	}
	.card {
		display: flex;
		flex-direction: column;
		gap: var(--space-1);
	}
	h3 {
		margin: 0;
		font-size: var(--text-lg);
	}
	.price {
		font-size: var(--text-h2);
		font-weight: 800;
		line-height: 1.1;
	}
	p {
		margin: 0;
	}
	.body {
		white-space: pre-line;
	}
	.email,
	.when {
		font-weight: 700;
	}
	.host {
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.host a {
		color: var(--ink);
		font-weight: 600;
	}
	label {
		display: flex;
		flex-direction: column;
		gap: var(--space-1);
		font-size: var(--text-sm);
		font-weight: 700;
	}
	input,
	.count {
		display: block;
		margin: var(--space-1) 0 0;
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.count.over {
		color: var(--danger);
		font-weight: 600;
	}
	textarea {
		min-height: var(--tap-min);
		padding: var(--space-2) var(--space-3);
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
		font: inherit;
		font-weight: 400;
		text-transform: none;
	}
	.where,
	.facts {
		margin: var(--space-1) 0 0;
		font-size: var(--text-sm);
	}
	.homes {
		display: flex;
		flex-direction: column;
		gap: var(--space-3);
		margin: var(--space-2) 0 0;
		padding: 0;
		list-style: none;
		overflow-wrap: anywhere;
	}
	.homes a {
		color: var(--ink);
		font-weight: 600;
	}
	.line {
		display: flex;
		justify-content: space-between;
		gap: var(--space-3);
	}
	.details {
		display: grid;
		gap: var(--space-1);
		margin: var(--space-1) 0 0;
	}
	.details div {
		display: flex;
		justify-content: space-between;
		gap: var(--space-3);
	}
	.details dt {
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.details dd {
		margin: 0;
		font-weight: 600;
		text-align: right;
		overflow-wrap: anywhere;
	}
	.facts {
		color: var(--muted);
	}
	.send {
		display: flex;
		gap: var(--space-2);
		margin-top: var(--space-2);
	}
</style>
