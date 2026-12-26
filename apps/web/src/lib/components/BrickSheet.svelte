<!--
  S10 Brick sheet: a brick's settings, rendered from bricks.json. At most 3
  show; the rest wait behind "More". Text settings with pills get chips.
-->
<script lang="ts" module>
	export interface Pill {
		raw: string; // "my city", "title", "answer"
		label: string; // what the chip says: "Berlin", "Title"
		unset?: string; // an About me fact without a value yet: its key
	}
</script>

<script lang="ts">
	import {
		brick,
		catalog,
		matches,
		withDefaults,
		type Setting,
		type StackBrick
	} from '@laamo/catalog';
	import type { Schemas } from '#lib/api/client.ts';
	import BottomSheet from './BottomSheet.svelte';
	import HelperAddress from './HelperAddress.svelte';
	import TimePicker from './TimePicker.svelte';
	import FamiliesInput from './FamiliesInput.svelte';
	import StayInput from './StayInput.svelte';
	import { parseFamilies, parseStay } from '#lib/trip.ts';
	import { i18n, t, type Key } from '#lib/i18n/index.svelte.ts';
	import { api, session } from '#lib/session.svelte.ts';
	import { detailKey, fieldPills } from '#lib/builder.ts';

	let {
		open = $bindable(false),
		sb = $bindable(),
		places,
		lists = $bindable([]),
		lastOut,
		pills = [],
		onfact,
		onleave,
		back,
		onremove,
		emailAddress,
		forwardAddress = $bindable(),
		helperId
	}: {
		open?: boolean;
		sb: StackBrick;
		places: Schemas['Place'][];
		/** The workspace's lists (Save to a list); a new one is added here. */
		lists?: Schemas['ListSummary'][];
		lastOut?: number;
		/** Pills that make sense here: About me facts (value shown, or unset
		 * with a question), then card fields and {answer}. */
		pills?: Pill[];
		/** Remembers an About me fact; false when it didn't save. */
		onfact?: (key: string, value: string) => Promise<boolean>;
		/** Called before going to Connect a chat (to keep an unsaved edit). */
		onleave?: () => void;
		/** Where "Connect a chat" comes back to. */
		back: string;
		onremove: () => void;
		/** Email this helper: the helper's address, once it's saved. */
		emailAddress?: string | null;
		/** …and its forwarding address, for automatic forwarding rules. */
		forwardAddress?: string | null;
		helperId?: string;
	} = $props();

	const lang = $derived(i18n.lang);
	const b = $derived(brick(sb.type));
	const cfg = $derived(b ? withDefaults(b, sb.config) : sb.config);
	const shown = $derived((b?.settings ?? []).filter((s) => matches(s.show_if, cfg)));
	// Required settings still empty: Done waits for them and says which.
	const blank = (v: unknown) =>
		v == null || (typeof v === 'string' && !v.trim()) || (Array.isArray(v) && v.length === 0);
	const missing = $derived(shown.filter((s) => s.required && blank(cfg[s.key])));
	async function done() {
		// A new list typed but not created: that's the one they meant.
		const listSetting = missing.find((s) => s.type === 'list');
		if (listSetting && newList.trim()) await createList(listSetting.key);
		if (missing.length === 0) open = false;
	}
	// Max 3 visible settings per brick; everything else lives behind More.
	const main = $derived(shown.filter((s) => !s.advanced).slice(0, 3));
	const more = $derived(shown.filter((s) => !main.includes(s)));
	let showMore = $state(false);

	function set(key: string, v: unknown) {
		sb.config = { ...sb.config, [key]: v };
	}
	// Save to a list: pick one, or start one right here.
	let newList = $state('');
	let listError = $state('');
	async function createList(key: string) {
		const ws = session.workspace;
		const name = newList.trim();
		if (!ws || !name) return;
		listError = '';
		const { data, response } = await api.POST('/workspaces/{workspaceId}/lists', {
			params: { path: { workspaceId: ws.id } },
			body: { name }
		});
		if (data) {
			lists = [...lists, data];
			set(key, data.id);
			newList = '';
		} else listError = response.status === 409 ? t('lists.taken') : t('lists.failed');
	}
	const str = (v: unknown) => (typeof v === 'string' || typeof v === 'number' ? String(v) : '');
	// Post to social: the accounts to pick from, loaded when the sheet opens.
	// null = not loaded; 'off' = social posting isn't switched on.
	let social = $state<Schemas['SocialChannels'] | 'off' | null>(null);
	$effect(() => {
		const ws = session.workspace;
		if (!open || !ws || !b?.settings?.some((s) => s.type === 'channels')) return;
		api
			.GET('/workspaces/{workspaceId}/social/channels', {
				params: { path: { workspaceId: ws.id } }
			})
			.then(({ data, response }) => {
				social = data ?? (response.status === 404 ? 'off' : null);
			});
	});
	// "Save as draft in Posta" only helps people who can open Posta: those
	// with their own Posta account.
	const offered = (s: Setting) =>
		(s.options ?? []).filter(
			(o) =>
				!(sb.type === 'do.social' && o.value === 'draft') ||
				(social !== null && social !== 'off' && !social.manage) ||
				cfg[s.key] === 'draft'
		);
	const networkName = (id: string) => id.charAt(0).toUpperCase() + id.slice(1);

	const list = (v: unknown) => (Array.isArray(v) ? (v as string[]) : []);
	function toggle(key: string, item: string) {
		const l = list(cfg[key]);
		set(key, l.includes(item) ? l.filter((x) => x !== item) : [...l, item]);
	}
	// A fact without a value: ask for it right here, then use it.
	let asking = $state<{ setting: string; key: string; value: string } | null>(null);
	let askBusy = $state(false);
	async function answer() {
		if (!asking || !onfact || !asking.value.trim()) return;
		askBusy = true;
		const ok = await onfact(asking.key, asking.value);
		askBusy = false;
		if (ok) {
			pill(asking.setting, `my ${asking.key}`);
			asking = null;
		}
	}
	const question = (key: string) =>
		catalog.profile.find((p) => p.key === key)?.question[lang] ?? key;
	// {my city} → Berlin: what the text will say.
	const preview = (v: string) =>
		v.replace(
			/\{my ([a-z_]+)\}/g,
			(m, k: string) => pills.find((p) => p.raw === `my ${k}` && !p.unset)?.label ?? m
		);

	function pill(key: string, p: string) {
		const v = str(cfg[key]);
		set(key, `${v}${v && !v.endsWith(' ') ? ' ' : ''}{${p}}`);
	}
	const fieldLabel = (k: string) =>
		catalog.fields.find((f) => f.key === k)?.label[lang] ?? k.replaceAll('_', ' ');
	// Pull out details: the usual ones, plus the user's own ("opening days").
	let other = $state('');
	function addDetail(key: string) {
		const k = detailKey(other);
		if (k && !list(cfg[key]).includes(k)) set(key, [...list(cfg[key]), k]);
		other = '';
	}
	const days = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'] as const;
	// A setting with a picker (who comes along, the days of a stay) shows it
	// while the text is what the picker writes, or empty. Text from a pill
	// ({answer}) or typed freely keeps the text field.
	let typed = $state<string[]>([]);
	function readable(s: Setting): boolean {
		const v = str(cfg[s.key]).trim();
		return !v || (s.input === 'families' ? parseFamilies(v) : parseStay(v)) !== null;
	}
	const picks = (s: Setting) => !typed.includes(s.key) && readable(s);
	const placesFor = (s: Setting) =>
		places.filter((p) => p.verified_at && (s.place_types ?? []).includes(p.type as never));
</script>

{#snippet field(s: Setting)}
	{@const id = `set-${sb.id}-${s.key}`}
	<div class="setting">
		<label for={id}>{s.label[lang]}</label>
		{#if s.type === 'select'}
			<div class="choices" {id} role="radiogroup">
				{#each offered(s) as o (String(o.value))}
					<button
						type="button"
						role="radio"
						aria-checked={String(cfg[s.key]) === String(o.value)}
						disabled={o.status === 'later'}
						onclick={() => set(s.key, o.value)}>{o.label[lang]}</button
					>
				{/each}
			</div>
		{:else if s.type === 'days'}
			<div class="choices" {id}>
				{#each days as d (d)}
					<button
						type="button"
						aria-pressed={list(cfg[s.key]).includes(d)}
						onclick={() => toggle(s.key, d)}>{t(`day.${d}` as Key)}</button
					>
				{/each}
			</div>
		{:else if s.type === 'fields'}
			<div class="choices" {id}>
				{#each [...fieldPills, ...list(cfg[s.key]).filter((k) => !fieldPills.includes(k))] as f (f)}
					<button
						type="button"
						aria-pressed={list(cfg[s.key]).includes(f)}
						onclick={() => toggle(s.key, f)}>{fieldLabel(f)}</button
					>
				{/each}
			</div>
			<form
				class="other"
				onsubmit={(e) => {
					e.preventDefault();
					addDetail(s.key);
				}}
			>
				<input
					bind:value={other}
					maxlength="40"
					placeholder={t('builder.otherDetail')}
					aria-label={t('builder.otherDetail')}
				/>
				<button class="btn" disabled={!detailKey(other)}>{t('builder.add')}</button>
			</form>
		{:else if s.type === 'channels'}
			{#if social === 'off'}
				<p class="hint">{t('builder.socialOff')}</p>
				<a class="add" href="/places/social" onclick={() => onleave?.()}
					>+ {t('builder.socialOn')}</a
				>
			{:else if social}
				<div class="choices" {id}>
					{#each social.channels as c (c.id)}
						<button
							type="button"
							aria-pressed={list(cfg[s.key]).includes(c.id)}
							disabled={!c.ok && !list(cfg[s.key]).includes(c.id)}
							onclick={() => toggle(s.key, c.id)}
							>{c.name} · {networkName(c.platform)}{c.ok
								? ''
								: ` · ${t('builder.socialBroken')}`}</button
						>
					{/each}
				</div>
				{#if list(cfg[s.key]).some((x) => !social || social === 'off' || !social.channels.some((c) => c.id === x))}
					<p class="error">{t('builder.socialGone')}</p>
				{/if}
				{#if !social.channels.length}<p class="hint">{t('builder.socialNone')}</p>{/if}
				<a class="add" href="/places/social" onclick={() => onleave?.()}
					>+ {t('builder.socialManage')}</a
				>
			{:else}
				<p class="hint">{t('loading')}</p>
			{/if}
		{:else if s.type === 'place'}
			<div class="choices" {id} role="radiogroup">
				{#each placesFor(s) as p (p.id)}
					<button
						type="button"
						role="radio"
						aria-checked={cfg[s.key] === p.id}
						onclick={() => set(s.key, p.id)}>{p.label}</button
					>
				{/each}
			</div>
			<a class="add" href="/places/new?back={encodeURIComponent(back)}" onclick={() => onleave?.()}
				>+ {t('tpl.addChat')}</a
			>
		{:else if s.type === 'list'}
			<div class="choices" {id} role="radiogroup">
				{#each lists as l (l.id)}
					<button
						type="button"
						role="radio"
						aria-checked={cfg[s.key] === l.id}
						onclick={() => set(s.key, l.id)}>{l.name}</button
					>
				{/each}
			</div>
			<form
				class="other"
				onsubmit={(e) => {
					e.preventDefault();
					createList(s.key);
				}}
			>
				<input
					bind:value={newList}
					maxlength="80"
					placeholder={t('lists.newName')}
					aria-label={t('lists.newName')}
				/>
				<button class="btn" disabled={!newList.trim()}>{t('lists.create')}</button>
			</form>
			{#if listError}<p class="error" role="alert">{listError}</p>{/if}
		{:else if s.type === 'toggle'}
			<input
				{id}
				type="checkbox"
				class="toggle"
				checked={cfg[s.key] === true}
				onchange={(e) => set(s.key, e.currentTarget.checked)}
			/>
		{:else if s.type === 'number'}
			<input
				{id}
				type="number"
				inputmode="numeric"
				min={s.min}
				max={s.max}
				value={str(cfg[s.key])}
				oninput={(e) => {
					const n = e.currentTarget.valueAsNumber;
					set(s.key, Number.isNaN(n) ? undefined : n);
				}}
			/>
		{:else if s.type === 'slider'}
			<input
				{id}
				type="range"
				min={s.min ?? 0}
				max={s.max ?? 1}
				step={s.step ?? 0.1}
				value={str(cfg[s.key])}
				oninput={(e) => set(s.key, e.currentTarget.valueAsNumber)}
			/>
			{#if s.ends}<p class="ends">
					<span>{s.ends[0][lang]}</span><span>{s.ends[1][lang]}</span>
				</p>{/if}
		{:else if s.type === 'time'}
			<TimePicker {id} value={str(cfg[s.key])} onchange={(v) => set(s.key, v)} />
		{:else if s.type === 'tags'}
			<input
				{id}
				value={list(cfg[s.key]).join(', ')}
				placeholder={s.placeholder?.[lang] ?? ''}
				onchange={(e) =>
					set(
						s.key,
						e.currentTarget.value
							.split(',')
							.map((x) => x.trim())
							.filter(Boolean)
					)}
			/>
		{:else if s.input && picks(s)}
			{#if s.input === 'families'}
				<FamiliesInput {id} value={str(cfg[s.key])} onchange={(v) => set(s.key, v)} />
			{:else}
				<StayInput {id} value={str(cfg[s.key])} onchange={(v) => set(s.key, v)} />
			{/if}
			<button type="button" class="switch" onclick={() => (typed = [...typed, s.key])}
				>{t('trip.type')}</button
			>
		{:else if s.type === 'longtext'}
			<textarea
				{id}
				rows="4"
				maxlength={s.max_length}
				placeholder={s.placeholder?.[lang] ?? ''}
				value={str(cfg[s.key])}
				oninput={(e) => set(s.key, e.currentTarget.value)}></textarea>
		{:else}
			<input
				{id}
				type={s.type === 'url' ? 'url' : s.type === 'email' ? 'email' : 'text'}
				maxlength={s.max_length}
				placeholder={s.placeholder?.[lang] ?? ''}
				value={str(cfg[s.key])}
				oninput={(e) => set(s.key, e.currentTarget.value)}
			/>
			{#if s.input && typed.includes(s.key) && readable(s)}
				<button
					type="button"
					class="switch"
					onclick={() => (typed = typed.filter((k) => k !== s.key))}>{t('trip.pick')}</button
				>
			{/if}
		{/if}
		{#if s.pills && /\{my [a-z_]+\}/.test(str(cfg[s.key])) && preview(str(cfg[s.key])) !== str(cfg[s.key])}
			<p class="filled">→ {preview(str(cfg[s.key]))}</p>
		{/if}
		{#if s.pills && pills.length}
			<div class="pills" aria-label={t('builder.pills')}>
				{#each pills as p (p.raw)}
					<button
						type="button"
						class="pill"
						class:mine={p.raw.startsWith('my ')}
						class:unset={!!p.unset}
						onclick={() =>
							p.unset ? (asking = { setting: s.key, key: p.unset, value: '' }) : pill(s.key, p.raw)}
						>{p.unset ? `+ ${p.label}` : p.label}</button
					>
				{/each}
			</div>
			{#if asking?.setting === s.key}
				<form
					class="ask"
					onsubmit={(e) => {
						e.preventDefault();
						answer();
					}}
				>
					<label for="ask-{s.key}">{question(asking.key)}</label>
					<input id="ask-{s.key}" bind:value={asking.value} autocomplete="off" />
					<p class="help">{t('tpl.remember')}</p>
					<div class="row">
						<button type="button" class="btn" onclick={() => (asking = null)}
							>{t('helper.cancel')}</button
						>
						<button type="submit" class="btn primary" disabled={askBusy || !asking.value.trim()}
							>{t('builder.use')}</button
						>
					</div>
				</form>
			{/if}
		{/if}
		{#if s.help}<p class="help">{s.help[lang]}</p>{/if}
	</div>
{/snippet}

<BottomSheet bind:open title={b?.title[lang] ?? sb.type}>
	{#if b}<p class="does">{b.does[lang]}</p>{/if}
	{#if lastOut !== undefined}
		<p class="preview">{t('builder.lastTime', { n: lastOut })}</p>
	{/if}
	{#if sb.type === 'when.email'}<HelperAddress
			address={emailAddress}
			forward={forwardAddress}
			{helperId}
			onrenew={(f) => (forwardAddress = f)}
		/>{/if}
	{#each main as s (s.key)}{@render field(s)}{/each}
	{#if more.length}
		<button
			type="button"
			class="more"
			aria-expanded={showMore}
			onclick={() => (showMore = !showMore)}
			><span
				>{showMore ? t('builder.less') : t('builder.more')}<span class="more-what"
					>{more.map((m) => m.label[lang]).join(' · ')}</span
				></span
			><span class="chev" aria-hidden="true">{showMore ? '▴' : '▾'}</span></button
		>
		{#if showMore}{#each more as s (s.key)}{@render field(s)}{/each}{/if}
	{/if}
	{#snippet footer()}
		{#if missing.length}
			<p class="needed" role="status">
				{t('builder.needed', { what: missing.map((m) => m.label[lang]).join(', ') })}
			</p>
		{/if}
		<div class="actions">
			<button type="button" class="btn" onclick={onremove}>{t('builder.remove')}</button>
			<button
				type="button"
				class="btn primary"
				disabled={missing.length > 0 &&
					!(missing.every((m) => m.type === 'list') && newList.trim())}
				onclick={done}>{t('builder.done')}</button
			>
		</div>
	{/snippet}
</BottomSheet>

<style>
	.switch {
		align-self: flex-start;
		min-height: var(--tap-min);
		padding: 0;
		border: 0;
		background: none;
		color: var(--muted);
		font: inherit;
		font-size: var(--text-sm);
		font-weight: 600;
		text-decoration: underline;
		cursor: pointer;
	}
	.does,
	.preview,
	.help {
		margin: 0 0 var(--space-3);
		color: var(--muted);
	}
	.preview {
		font-weight: 700;
		color: var(--ink);
	}
	.setting {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
		margin-bottom: var(--space-4);
	}
	label {
		font-weight: 700;
	}
	input:not([type='checkbox'], [type='range']),
	textarea {
		min-height: 56px;
		padding: var(--space-3) var(--space-4);
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
		font: inherit;
		font-size: var(--text-lg);
	}
	input[type='range'] {
		accent-color: var(--ink);
	}
	.toggle {
		width: 28px;
		height: 28px;
		accent-color: var(--ink);
	}
	.ends {
		display: flex;
		justify-content: space-between;
		margin: 0;
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.choices,
	.pills {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
	}
	.hint {
		margin: 0 0 var(--space-1);
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.error {
		margin: var(--space-1) 0 0;
		color: var(--danger);
		font-size: var(--text-sm);
	}
	.other {
		display: flex;
		gap: var(--space-2);
		margin-top: var(--space-2);
	}
	.other input {
		flex: 1;
		min-width: 0;
	}
	.choices button {
		min-height: var(--tap-min);
		padding: 0 var(--space-4);
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
		background: var(--white);
		font-weight: 700;
		cursor: pointer;
	}
	.choices button:disabled {
		border-color: var(--gray-200);
		color: var(--muted);
		cursor: default;
	}
	.choices [aria-checked='true'],
	.choices [aria-pressed='true'] {
		background: var(--ink);
		color: var(--white);
	}
	.pill {
		min-height: 36px;
		padding: 0 var(--space-3);
		border: 0;
		border-radius: var(--radius-control);
		background: var(--gray-50);
		font-size: var(--text-sm);
		font-weight: 700;
		cursor: pointer;
	}
	.pill.mine {
		background: var(--brick-purple);
		color: var(--on-purple);
	}
	.pill.unset {
		background: var(--white);
		color: var(--ink);
		border: 2px dashed var(--brick-purple);
	}
	.filled {
		margin: 0;
		color: var(--muted);
		font-weight: 600;
	}
	.ask {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
		padding: var(--space-3);
		border: 2px solid var(--brick-purple);
		border-radius: var(--radius-control);
	}
	.ask .row {
		display: flex;
		gap: var(--space-2);
	}
	.ask .btn {
		flex: 1;
	}
	.add,
	/* Settings most people don't need, but should see are there. */
	.more {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
		width: 100%;
		min-height: var(--tap-min);
		padding: var(--space-2) var(--space-3);
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
		background: var(--white);
		color: var(--ink);
		font: inherit;
		font-weight: 700;
		text-align: left;
		cursor: pointer;
	}
	.more[aria-expanded='true'] {
		background: var(--gray-50);
	}
	.more-what {
		display: block;
		color: var(--muted);
		font-size: var(--text-sm);
		font-weight: 400;
	}
	.chev {
		font-size: var(--text-lg);
	}
	.actions {
		display: flex;
		gap: var(--space-2);
	}
	.actions .btn {
		flex: 1;
	}
	.needed {
		margin: 0 0 var(--space-2);
		color: var(--danger);
		font-size: var(--text-sm);
		font-weight: 600;
	}
</style>
