<!-- One list: search, sort, delete rows, export CSV, share a read-only link. -->
<script lang="ts">
	import HomesList from '#lib/components/HomesList.svelte';
	import { HOMES_HIDE, rowHomes } from '#lib/homes.ts';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import type { Schemas } from '#lib/api/client.ts';
	import BottomSheet from '#lib/components/BottomSheet.svelte';
	import Checklist from '#lib/components/Checklist.svelte';
	import PageHeader from '#lib/components/PageHeader.svelte';
	import { i18n, t } from '#lib/i18n/index.svelte.ts';
	import {
		cellHref,
		cellText,
		columnLabel,
		csvName,
		osmSource,
		morePictures,
		rowHeading,
		longCell,
		resultMark,
		rowPicture
	} from '#lib/lists.ts';
	import Picture from '#lib/components/Picture.svelte';
	import { api, session } from '#lib/session.svelte.ts';
	import { ago } from '#lib/time.ts';

	const id = $derived(page.params.id ?? '');
	const owner = $derived(session.workspace?.role === 'owner');

	let detail = $state<Schemas['ListDetail'] | null>(null);
	let missing = $state(false);
	let q = $state('');
	let sort = $state('created_at:desc');
	let confirmRow = $state<string | null>(null);
	let renaming = $state(false);
	let name = $state('');
	let confirmDelete = $state(false);
	let confirmEmpty = $state(false);
	let copied = $state(false);
	let busy = $state(false);

	async function load() {
		const [col, order] = sort.split(':') as [string, 'asc' | 'desc'];
		const { data, response } = await api.GET('/lists/{listId}', {
			params: { path: { listId: id }, query: { q: q.trim() || undefined, sort: col, order } }
		});
		if (response.status === 404) missing = true;
		if (data) detail = data;
	}
	// Search as you type, a moment after the last key.
	$effect(() => {
		void sort;
		void q;
		if (!id) return;
		const timer = setTimeout(load, 250);
		return () => clearTimeout(timer);
	});

	const list = $derived(detail?.list);
	const checklist = $derived(list?.kind === 'checklist');
	// The checklist changes its rows itself; keep the counts in step.
	let items = $state<Schemas['ListRow'][]>([]);
	$effect(() => {
		if (detail) items = detail.rows;
	});
	function counted(total: number, open: number) {
		if (!detail) return;
		detail = {
			...detail,
			rows: items,
			matching: total,
			list: { ...detail.list, rows: total, open }
		};
	}
	const columns = $derived(
		(detail?.columns ?? []).map((c) => c.key).filter((k) => columnLabel(k, i18n.lang))
	);
	const shareUrl = $derived(
		list?.share_token ? `${page.url.origin}/shared/lists/${list.share_token}` : ''
	);

	async function removeRow(rowId: string) {
		const { response } = await api.DELETE('/lists/{listId}/rows/{rowId}', {
			params: { path: { listId: id, rowId } }
		});
		confirmRow = null;
		if (response.ok && detail) {
			detail = {
				...detail,
				rows: detail.rows.filter((r) => r.id !== rowId),
				matching: detail.matching - 1,
				list: { ...detail.list, rows: detail.list.rows - 1 }
			};
		}
	}

	async function rename(e: SubmitEvent) {
		e.preventDefault();
		if (!name.trim()) return;
		busy = true;
		const { data } = await api.PATCH('/lists/{listId}', {
			params: { path: { listId: id } },
			body: { name: name.trim() }
		});
		busy = false;
		if (data && detail) {
			detail = { ...detail, list: data };
			renaming = false;
		}
	}

	// Rows whose picture is open.
	let opened = $state<Record<string, boolean>>({});

	// The CSV alone, or (zip) with the rows' pictures, e.g. receipt photos.
	async function exportCsv(ext: 'csv' | 'zip' = 'csv') {
		busy = true;
		const { data } = await api.GET(ext === 'zip' ? '/lists/{listId}/zip' : '/lists/{listId}/csv', {
			params: { path: { listId: id } },
			parseAs: 'blob'
		});
		busy = false;
		if (!data || !list) return;
		const a = document.createElement('a');
		a.href = URL.createObjectURL(data as Blob);
		a.download = csvName(list.name, ext);
		a.click();
		URL.revokeObjectURL(a.href);
	}

	async function share(on: boolean) {
		busy = true;
		if (on) {
			const { data } = await api.PUT('/lists/{listId}/share', { params: { path: { listId: id } } });
			if (data && detail) detail = { ...detail, list: data };
		} else {
			const { response } = await api.DELETE('/lists/{listId}/share', {
				params: { path: { listId: id } }
			});
			if (response.ok && detail)
				detail = { ...detail, list: { ...detail.list, share_token: undefined } };
		}
		busy = false;
	}

	async function copy() {
		await navigator.clipboard?.writeText(shareUrl);
		copied = true;
		setTimeout(() => (copied = false), 2000);
	}

	// Use in a helper: a new helper that starts by reading this list.
	async function useInHelper() {
		const ws = session.workspace;
		if (!ws) return;
		busy = true;
		const { data } = await api.POST('/workspaces/{workspaceId}/helpers', {
			params: { path: { workspaceId: ws.id } },
			body: { template: 'blank', answers: { list: id } }
		});
		busy = false;
		if (data) goto(`/helpers/${data.helper.id}/edit`);
	}

	// Empty list: all rows go; the list and its helpers stay.
	async function empty() {
		busy = true;
		const { response } = await api.DELETE('/lists/{listId}/rows', {
			params: { path: { listId: id } }
		});
		busy = false;
		confirmEmpty = false;
		if (response.ok) load();
	}

	async function remove() {
		busy = true;
		const { response } = await api.DELETE('/lists/{listId}', { params: { path: { listId: id } } });
		busy = false;
		if (response.ok) goto('/lists', { replaceState: true });
	}
</script>

{#if missing}
	<p class="note">{t('lists.missing')} <a href="/lists">{t('lists.title')} →</a></p>
{:else if list}
	<PageHeader title={list.name}>
		{#snippet right()}{checklist
				? t('check.todo', { n: list.open ?? 0 })
				: t('lists.rows', { n: list.rows })}{/snippet}
	</PageHeader>

	{#if renaming}
		<form class="row-form" onsubmit={rename}>
			<input bind:value={name} maxlength="80" aria-label={t('helper.rename')} />
			<button class="btn primary" disabled={busy || !name.trim()}>{t('helper.save')}</button>
		</form>
	{/if}

	{#if checklist}
		<Checklist listId={id} bind:rows={items} onchange={counted} />
	{:else}
		<div class="tools">
			<input
				type="search"
				bind:value={q}
				placeholder={t('lists.search')}
				aria-label={t('lists.search')}
			/>
			<select bind:value={sort} aria-label={t('lists.sort')}>
				<option value="created_at:desc">{t('lists.newest')}</option>
				<option value="created_at:asc">{t('lists.oldest')}</option>
				{#each columns as c (c)}
					<option value="{c}:asc"
						>{t('lists.byColumn', { column: columnLabel(c, i18n.lang) })}</option
					>
				{/each}
			</select>
		</div>

		{#if detail?.rows.length}
			<ul class="rows">
				{#each detail.rows as r (r.id)}
					{@const heading = rowHeading(r.data)}
					{@const picture = rowPicture(r.data)}
					{@const mark = resultMark(r.data.result)}
					{@const homes = rowHomes(r.data)}
					<li>
						<div class="cells">
							<!-- The result first: it is what the row is for. -->
							{#if mark}
								<p class="result {mark}">
									<span class="dot" aria-hidden="true"></span>{cellText(r.data.result)}
								</p>
							{/if}
							{#if heading}<strong>{heading}</strong>{/if}
							<dl>
								{#each columns as c (c)}
									{#if c === 'image' || c === 'image_alt' || c === 'more_images'}
										<!-- shown as the picture below -->
									{:else if homes.length && HOMES_HIDE.includes(c)}
										<!-- the homes below say it -->
									{:else if (c === 'result' && mark) || longCell(c, r.data[c])}
										<!-- shown above, or to open below -->
									{:else if r.data[c] != null && r.data[c] !== '' && r.data[c] !== heading}
										{@const href = cellHref(c, r.data[c])}
										<dt>{columnLabel(c, i18n.lang)}</dt>
										<dd>
											{#if href}<a {href} target="_blank" rel="noopener noreferrer"
													>{cellText(r.data[c])}</a
												>{:else}{cellText(r.data[c])}{/if}
										</dd>
									{/if}
								{/each}
							</dl>
							{#if homes.length}
								<div class="homes">
									<HomesList
										{homes}
										apart={typeof r.data.homes_apart === 'string' ? r.data.homes_apart : ''}
									/>
								</div>
							{/if}
							{#each columns.filter((c) => longCell(c, r.data[c]) && r.data[c] !== heading && !(homes.length && HOMES_HIDE.includes(c))) as c (c)}
								<!-- An email's text and the like: there to look up, closed until asked for. -->
								<details class="long">
									<summary
										>{c === 'text' && r.data.from
											? t('lists.showEmail')
											: t('lists.show', { column: columnLabel(c, i18n.lang) })}</summary
									>
									<p>{cellText(r.data[c])}</p>
								</details>
							{/each}
							{#if picture}
								<!-- Loaded only when opened: a long list has many pictures. -->
								<details
									class="picture"
									ontoggle={(e) => (opened = { ...opened, [r.id]: e.currentTarget.open })}
								>
									<summary>{t('lists.showPicture')}</summary>
									{#if opened[r.id]}
										<Picture
											path={picture}
											alt={typeof r.data.image_alt === 'string' ? r.data.image_alt : ''}
										/>
										{#each morePictures(r.data) as more (more)}<Picture path={more} />{/each}
									{/if}
								</details>
							{/if}
							<span class="when">{t('lists.saved', { when: ago(r.created_at) })}</span>
						</div>
						{#if confirmRow === r.id}
							<span class="sure">
								<button class="btn" onclick={() => (confirmRow = null)}>{t('helper.cancel')}</button
								>
								<button class="btn danger-solid" onclick={() => removeRow(r.id)}
									>{t('lists.deleteRow')}</button
								>
							</span>
						{:else}
							<button
								class="remove"
								aria-label={t('lists.deleteRow')}
								onclick={() => (confirmRow = r.id)}>✕</button
							>
						{/if}
					</li>
				{/each}
			</ul>
			{#if detail.matching > detail.rows.length}
				<p class="note">{t('lists.more', { shown: detail.rows.length, n: detail.matching })}</p>
			{/if}
		{:else if detail}
			<p class="note">{q.trim() ? t('lists.noMatch') : t('lists.emptyList')}</p>
		{/if}
	{/if}

	{#if detail?.rows.some((r) => osmSource(r.data.url))}
		<p class="note">
			{t('osm.creditRows')}
			<a href="https://www.geoapify.com/" target="_blank" rel="noopener noreferrer"
				>{t('osm.poweredBy')}</a
			>
		</p>
	{/if}

	<section class="acts">
		<button class="btn primary wide" disabled={busy || !list.rows} onclick={useInHelper}
			>{t('lists.useInHelper')}</button
		>
		<button class="btn wide" disabled={busy || !list.rows} onclick={() => exportCsv()}
			>{t('lists.export')}</button
		>
		{#if columns.includes('image')}
			<button class="btn wide" disabled={busy || !list.rows} onclick={() => exportCsv('zip')}
				>{t('lists.exportZip')}</button
			>
		{/if}
		{#if owner}
			{#if list.share_token}
				<div class="share">
					<p>{t('lists.sharedHint')}</p>
					<input readonly value={shareUrl} aria-label={t('lists.link')} />
					<div class="two">
						<button class="btn" onclick={copy}
							>{copied ? t('lists.copied') : t('lists.copy')}</button
						>
						<button class="btn" disabled={busy} onclick={() => share(false)}
							>{t('lists.unshare')}</button
						>
					</div>
				</div>
			{:else}
				<button class="btn wide" disabled={busy} onclick={() => share(true)}
					>{t('lists.share')}</button
				>
			{/if}
		{/if}
		<button class="btn wide" onclick={() => ((renaming = !renaming), (name = list.name))}
			>{t('helper.rename')}</button
		>
		{#if owner && list.rows}
			<button class="btn wide danger" onclick={() => (confirmEmpty = true)}
				>{t('lists.empty.button')}</button
			>
		{/if}
		{#if owner}
			<button class="btn wide danger" onclick={() => (confirmDelete = true)}
				>{t('lists.delete')}</button
			>
		{/if}
	</section>

	<BottomSheet bind:open={confirmEmpty} title={t('lists.empty.title', { name: list.name })}>
		<p>{t('lists.empty.body', { n: list.rows })}</p>
		{#snippet footer()}
			<div class="two">
				<button class="btn" onclick={() => (confirmEmpty = false)}>{t('helper.cancel')}</button>
				<button class="btn danger-solid" disabled={busy} onclick={empty}
					>{t('lists.empty.yes')}</button
				>
			</div>
		{/snippet}
	</BottomSheet>

	<BottomSheet bind:open={confirmDelete} title={t('lists.deleteTitle', { name: list.name })}>
		<p>{t('lists.deleteBody', { n: list.rows })}</p>
		{#snippet footer()}
			<div class="two">
				<button class="btn" onclick={() => (confirmDelete = false)}>{t('helper.cancel')}</button>
				<button class="btn danger-solid" disabled={busy} onclick={remove}
					>{t('helper.deleteYes')}</button
				>
			</div>
		{/snippet}
	</BottomSheet>
{/if}

<style>
	.homes {
		margin-top: var(--space-2);
	}
	.note {
		margin: 0;
		padding: var(--space-4) var(--gutter);
		color: var(--muted);
	}
	.row-form,
	.tools {
		display: flex;
		gap: var(--space-2);
		padding: 0 var(--gutter) var(--space-3);
	}
	.row-form input,
	.tools input {
		flex: 1;
		min-width: 0;
	}
	/* A select is as wide as its longest choice ("By failed sources"): on a
	   phone that pushed the page wider than the screen. */
	.tools select {
		flex: 0 1 auto;
		min-width: 0;
		max-width: 50%;
		text-overflow: ellipsis;
	}
	.tools select {
		max-width: 45%;
	}
	.rows {
		list-style: none;
		margin: 0;
		padding: 0;
		border-top: var(--border);
	}
	.rows li {
		display: flex;
		align-items: flex-start;
		gap: var(--space-3);
		padding: var(--space-3) var(--gutter);
		border-bottom: var(--border);
	}
	.cells {
		flex: 1;
		min-width: 0;
		/* Long words (an id in a subject, a file path) break instead of
		   pushing the page wider than the screen. */
		overflow-wrap: anywhere;
	}
	.cells strong {
		display: block;
	}
	dl {
		display: grid;
		grid-template-columns: minmax(0, max-content) minmax(0, 1fr);
		gap: 2px var(--space-3);
		margin: var(--space-1) 0 0;
		font-size: var(--text-sm);
	}
	dt {
		color: var(--muted);
	}
	dd {
		margin: 0;
		overflow-wrap: anywhere;
		/* a helper's lists of dates or tasks: one per line */
		white-space: pre-line;
	}
	.result {
		display: flex;
		align-items: baseline;
		gap: var(--space-2);
		margin: 0 0 var(--space-1);
		font-weight: 700;
	}
	.result > :last-child,
	.result {
		min-width: 0;
	}
	.result .dot {
		flex: none;
		width: 12px;
		height: 12px;
		border-radius: 50%;
		background: var(--brick-green);
	}
	.result.minor .dot {
		background: var(--brick-yellow);
	}
	.result.bad .dot {
		background: var(--brick-red);
	}
	.long {
		margin-top: var(--space-1);
		font-size: var(--text-sm);
	}
	.long summary {
		min-height: var(--tap-min);
		display: flex;
		align-items: center;
		font-weight: 700;
		text-decoration: underline;
		cursor: pointer;
	}
	.long p {
		margin: 0;
		color: var(--muted);
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
	.when {
		display: block;
		margin-top: var(--space-1);
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.picture {
		margin-top: var(--space-1);
	}
	.picture summary {
		min-height: var(--tap-min);
		display: flex;
		align-items: center;
		cursor: pointer;
		font-weight: 600;
	}
	.remove {
		min-width: var(--tap-min);
		min-height: var(--tap-min);
		background: none;
		border: 0;
		color: var(--muted);
		font-size: 18px;
		cursor: pointer;
	}
	.sure {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
	}
	.acts {
		display: grid;
		gap: var(--space-2);
		padding: var(--space-6) var(--gutter);
	}
	.share p {
		margin: 0 0 var(--space-2);
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.share input {
		width: 100%;
		margin-bottom: var(--space-2);
	}
	.two {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: var(--space-2);
	}
	.danger {
		color: var(--danger);
	}
	.danger-solid {
		background: var(--danger);
		color: var(--white);
	}
</style>
