<!--
  A checklist: add items, tick them off, remove them. What's still to do
  comes first, in the order it was added; ticked items sink below a line.
  With `readonly` (a shared link) it only shows.
-->
<script lang="ts">
	import type { Schemas } from '#lib/api/client.ts';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { rowHeading } from '#lib/lists.ts';
	import { api } from '#lib/session.svelte.ts';

	type Row = Schemas['ListRow'];

	let {
		listId = '',
		rows = $bindable([]),
		readonly = false,
		onchange
	}: {
		listId?: string;
		rows: Row[];
		readonly?: boolean;
		/** After every change, with the new counts. */
		onchange?: (total: number, open: number) => void;
	} = $props();

	const todo = $derived(rows.filter((r) => !r.done));
	const done = $derived(rows.filter((r) => r.done));
	// An item's text. A helper may have saved a card here: then its name or
	// subject stands in.
	// What a helper added the item for, e.g. the recipe.
	const what = (r: Row) => (typeof r.data.for === 'string' ? r.data.for : '');
	const title = (r: Row) =>
		typeof r.data.title === 'string' && r.data.title ? r.data.title : (rowHeading(r.data) ?? '');

	let text = $state('');
	let adding = $state(false);
	let failed = $state(false);
	let confirmRow = $state<string | null>(null);
	let clearing = $state(false);
	let input = $state<HTMLInputElement>();

	function changed() {
		onchange?.(rows.length, rows.filter((r) => !r.done).length);
	}

	async function add(e: SubmitEvent) {
		e.preventDefault();
		const value = text.trim();
		if (!value || adding) return;
		adding = true;
		failed = false;
		const { data } = await api.POST('/lists/{listId}/items', {
			params: { path: { listId } },
			body: { title: value }
		});
		adding = false;
		if (!data) {
			failed = true;
			return;
		}
		rows = [...rows, data];
		text = '';
		changed();
		// Stay in the field: a shopping list is typed one item after another.
		input?.focus();
	}

	// Ticked at once on screen; put back if the server says no.
	async function tick(r: Row, on: boolean) {
		failed = false;
		rows = rows.map((x) => (x.id === r.id ? { ...x, done: on || undefined } : x));
		changed();
		const { data } = await api.PATCH('/lists/{listId}/rows/{rowId}', {
			params: { path: { listId, rowId: r.id } },
			body: { done: on }
		});
		if (!data) {
			rows = rows.map((x) => (x.id === r.id ? r : x));
			failed = true;
			changed();
		}
	}

	async function remove(r: Row) {
		confirmRow = null;
		failed = false;
		const { response } = await api.DELETE('/lists/{listId}/rows/{rowId}', {
			params: { path: { listId, rowId: r.id } }
		});
		if (response.ok || response.status === 404) {
			rows = rows.filter((x) => x.id !== r.id);
			changed();
		} else failed = true;
	}

	async function clearDone() {
		clearing = true;
		failed = false;
		const { response } = await api.DELETE('/lists/{listId}/done', { params: { path: { listId } } });
		clearing = false;
		if (response.ok) {
			rows = rows.filter((x) => !x.done);
			changed();
		} else failed = true;
	}
</script>

{#snippet item(r: Row)}
	<li class:done={r.done}>
		{#if readonly}
			<span class="box" class:on={r.done} aria-hidden="true">{r.done ? '✓' : ''}</span>
			<span class="text"
				>{title(r)}{#if r.done}<span class="sr"> ({t('check.doneWord')})</span>{/if}</span
			>
		{:else}
			<label>
				<input
					type="checkbox"
					checked={!!r.done}
					onchange={(e) => tick(r, e.currentTarget.checked)}
				/>
				<span class="box" class:on={r.done} aria-hidden="true">{r.done ? '✓' : ''}</span>
				<span class="text"
					>{title(r)}{#if what(r)}<span class="for">{what(r)}</span>{/if}</span
				>
			</label>
			{#if confirmRow === r.id}
				<span class="sure">
					<button class="btn" type="button" onclick={() => (confirmRow = null)}
						>{t('helper.cancel')}</button
					>
					<button class="btn danger-solid" type="button" onclick={() => remove(r)}
						>{t('check.remove')}</button
					>
				</span>
			{:else}
				<button
					class="remove"
					type="button"
					aria-label={t('check.removeItem', { item: title(r) })}
					onclick={() => (confirmRow = r.id)}>✕</button
				>
			{/if}
		{/if}
	</li>
{/snippet}

{#if !readonly}
	<form class="add" onsubmit={add}>
		<input
			bind:this={input}
			bind:value={text}
			maxlength="300"
			enterkeyhint="done"
			placeholder={t('check.add.placeholder')}
			aria-label={t('check.add.placeholder')}
		/>
		<button class="btn primary" disabled={adding || !text.trim()}>{t('check.add')}</button>
	</form>
{/if}
{#if failed}<p class="error" role="alert">{t('lists.failed')}</p>{/if}

{#if todo.length}
	<ul class="items">
		{#each todo as r (r.id)}{@render item(r)}{/each}
	</ul>
{:else if !done.length}
	<p class="note">{readonly ? t('check.emptyShared') : t('check.empty')}</p>
{:else}
	<p class="note">{t('check.allDone')}</p>
{/if}

{#if done.length}
	<div class="done-head">
		<h2>{t('check.done', { n: done.length })}</h2>
		{#if !readonly}
			<button class="link" type="button" disabled={clearing} onclick={clearDone}
				>{t('check.clearDone')}</button
			>
		{/if}
	</div>
	<ul class="items">
		{#each done as r (r.id)}{@render item(r)}{/each}
	</ul>
{/if}

<style>
	.add {
		display: flex;
		gap: var(--space-2);
		padding: 0 var(--gutter) var(--space-3);
	}
	.add input {
		flex: 1;
		min-width: 0;
	}
	.items {
		list-style: none;
		margin: 0;
		padding: 0;
		border-top: var(--border);
	}
	.items li {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		padding: 0 var(--gutter);
		border-bottom: var(--border);
		min-height: 56px;
	}
	label {
		flex: 1;
		min-width: 0;
		display: flex;
		align-items: center;
		gap: var(--space-3);
		min-height: 56px;
		cursor: pointer;
	}
	/* The real checkbox is there for keyboards and screen readers; the box
	   beside it is what you see. */
	label input {
		position: absolute;
		opacity: 0;
		width: 1px;
		height: 1px;
	}
	.box {
		flex: none;
		display: grid;
		place-items: center;
		width: 28px;
		height: 28px;
		border: 2px solid var(--ink);
		border-radius: var(--radius-small);
		background: var(--white);
		font-weight: 700;
		line-height: 1;
		transition:
			background var(--motion-fast) var(--ease),
			transform var(--motion-fast) var(--ease);
	}
	.box.on {
		background: var(--brick-green);
		color: var(--on-green);
	}
	label:active .box {
		transform: scale(var(--press-scale));
	}
	label input:focus-visible + .box {
		outline: 3px solid var(--focus);
		outline-offset: 2px;
	}
	.text {
		flex: 1;
		min-width: 0;
		padding: var(--space-3) 0;
		overflow-wrap: anywhere;
	}
	.for {
		display: block;
		color: var(--muted);
		font-size: var(--text-sm);
		text-decoration: none;
	}
	.done .text {
		color: var(--muted);
		text-decoration: line-through;
	}
	.remove {
		flex: none;
		min-width: var(--tap-min);
		min-height: var(--tap-min);
		background: none;
		border: 0;
		color: var(--muted);
		font-size: 18px;
		cursor: pointer;
	}
	.sure {
		flex: none;
		display: flex;
		gap: var(--space-2);
		padding: var(--space-2) 0;
	}
	.done-head {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		gap: var(--space-3);
		padding: var(--space-5) var(--gutter) var(--space-2);
	}
	.done-head h2 {
		margin: 0;
		font-size: var(--text-body);
		color: var(--muted);
	}
	.link {
		min-height: var(--tap-min);
		padding: 0;
		border: 0;
		background: none;
		font: inherit;
		color: var(--ink);
		text-decoration: underline;
		cursor: pointer;
	}
	.note {
		margin: 0;
		padding: var(--space-3) var(--gutter);
		color: var(--muted);
	}
	.error {
		margin: 0;
		padding: 0 var(--gutter) var(--space-3);
		color: var(--danger);
	}
	.sr {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
	}
</style>
