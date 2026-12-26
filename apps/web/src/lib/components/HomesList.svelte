<!--
  A set of holiday homes (Find homes together): one per family, each with
  its price, its link to book and what it sleeps; then all of them on one
  map. On a Feed card and in a list's row alike. Photos and the map come
  through our server and need a sign-in, so a shared link leaves them out.
-->
<script lang="ts">
	import { i18n, t } from '#lib/i18n/index.svelte.ts';
	import { pinsOf, tagsOf, type Home } from '#lib/homes.ts';
	import HomePhoto from './HomePhoto.svelte';
	import MapThumb from './MapThumb.svelte';

	let {
		homes,
		apart = '',
		signedIn = true
	}: { homes: Home[]; apart?: string; signedIn?: boolean } = $props();
</script>

<p class="facts">{[t('homes.total'), apart].filter(Boolean).join(' · ')}</p>
<ul class="homes">
	{#each homes as h, i (i)}
		<li>
			{#if h.photo && signedIn}<HomePhoto id={h.photo} alt={h.name} />{/if}
			<p class="line">
				<!-- The number is the one on this home's pin. -->
				<strong><span class="no">{i + 1}</span>{h.for}</strong><strong>{h.price}</strong>
			</p>
			{#if h.url}<a href={h.url} target="_blank" rel="noopener noreferrer nofollow"
					>{h.name || t('homes.open')} ↗</a
				>{:else}{h.name}{/if}
			<p class="facts">
				{[
					h.location,
					h.guests && t('homes.guests', { n: h.guests }),
					h.bedrooms && t(h.bedrooms === 1 ? 'homes.bedroom' : 'homes.bedrooms', { n: h.bedrooms }),
					h.rating && `★ ${h.rating.toLocaleString(i18n.lang)}`
				]
					.filter(Boolean)
					.join(' · ')}
			</p>
		</li>
	{/each}
</ul>
{#if signedIn && pinsOf(homes)}<MapThumb pins={pinsOf(homes)} tags={tagsOf(homes)} />{/if}
<p class="note">{t('homes.note')}</p>

<style>
	p {
		margin: 0;
	}
	.facts {
		margin: var(--space-1) 0 0;
		font-size: var(--text-sm);
	}
	.homes {
		display: flex;
		flex-direction: column;
		gap: var(--space-3);
		margin: var(--space-2) 0;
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
	.no {
		display: inline-grid;
		place-items: center;
		min-width: 1.5em;
		height: 1.5em;
		margin-right: var(--space-2);
		padding: 0 0.3em;
		border: 2px solid var(--ink);
		border-radius: 1em;
		background: var(--accent);
		color: var(--on-red);
		font-size: var(--text-sm);
		font-variant-numeric: tabular-nums;
		/* The line's own height would push the number below the middle. */
		line-height: 1;
		vertical-align: 0.1em;
	}
	.note {
		margin-top: var(--space-2);
		color: var(--muted);
		font-size: var(--text-sm);
	}
</style>
