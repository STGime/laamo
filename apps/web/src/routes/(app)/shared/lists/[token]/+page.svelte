<!-- A list someone shared: read-only, no sign-in. -->
<script lang="ts">
	import { page } from '$app/state';
	import { api, type Schemas } from '#lib/api/client.ts';
	import Checklist from '#lib/components/Checklist.svelte';
	import HomesList from '#lib/components/HomesList.svelte';
	import { HOMES_HIDE, rowHomes } from '#lib/homes.ts';
	import { i18n, t } from '#lib/i18n/index.svelte.ts';
	import { cellHref, cellText, columnLabel, osmSource, rowHeading } from '#lib/lists.ts';

	let list = $state<Schemas['SharedList'] | null>(null);
	let missing = $state(false);

	$effect(() => {
		const token = page.params.token ?? '';
		api.GET('/shared/lists/{token}', { params: { path: { token } } }).then(({ data }) => {
			if (data) list = data;
			else missing = true;
		});
	});
	const columns = $derived(
		(list?.columns ?? [])
			.map((c) => c.key)
			// Pictures (receipt photos) are for members only: a shared link shows none.
			.filter(
				(k) => columnLabel(k, i18n.lang) && !['image', 'image_alt', 'more_images'].includes(k)
			)
	);
</script>

<svelte:head><meta name="robots" content="noindex" /></svelte:head>

<main>
	{#if missing}
		<h1>{t('lists.sharedGone')}</h1>
	{:else if list}
		<h1>{list.name}</h1>
		<p class="hint">{t('lists.sharedBy')}</p>
		{#if list.kind === 'checklist'}
			<div class="check"><Checklist rows={list.rows} readonly /></div>
		{:else}
			<ul>
				{#each list.rows as r (r.id)}
					{@const heading = rowHeading(r.data)}
					{@const homes = rowHomes(r.data)}
					<li>
						{#if heading}<strong>{heading}</strong>{/if}
						<dl>
							{#each columns as c (c)}
								{#if homes.length && HOMES_HIDE.includes(c)}
									<!-- the homes below say it -->
								{:else if r.data[c] != null && r.data[c] !== '' && r.data[c] !== heading}
									{@const href = cellHref(c, r.data[c])}
									<dt>{columnLabel(c, i18n.lang)}</dt>
									<dd>
										{#if href}<a {href} target="_blank" rel="noopener noreferrer nofollow"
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
									signedIn={false}
								/>
							</div>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
		{#if list.rows.some((r) => osmSource(r.data.url))}
			<p class="hint">
				{t('osm.creditRows')}
				<a href="https://www.geoapify.com/" target="_blank" rel="noopener noreferrer"
					>{t('osm.poweredBy')}</a
				>
			</p>
		{/if}
	{/if}
</main>

<style>
	.homes {
		margin-top: var(--space-2);
	}
	main {
		padding: var(--space-6) var(--gutter);
	}
	h1 {
		margin: 0;
	}
	/* The checklist brings its own side padding. */
	.check {
		margin: var(--space-4) calc(var(--gutter) * -1) 0;
	}
	.hint {
		color: var(--muted);
		font-size: var(--text-sm);
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		border-top: var(--border);
	}
	li {
		padding: var(--space-3) 0;
		border-bottom: var(--border);
	}
	dl {
		display: grid;
		grid-template-columns: auto 1fr;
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
	}
</style>
