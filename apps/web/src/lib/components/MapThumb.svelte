<!--
  A small map with a pin for a business card. The picture comes from our
  server (the map service's key stays there) and loads when it's shown.
  A tap opens the bigger map to look around on.
-->
<script lang="ts">
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/session.svelte.ts';
	import MapViewer from './MapViewer.svelte';
	import type { MapTag } from '#lib/homes.ts';

	// location: "lat,lon". Without it, address is looked up by the server.
	// pins: several places on one map ("lat,lon;lat,lon").
	let {
		location = '',
		address = '',
		pins = '',
		tags = [],
		href
	}: {
		location?: string;
		address?: string;
		pins?: string;
		/** What each pin stands for, in the pins' order: the pins get its label. */
		tags?: MapTag[];
		href?: string | null;
	} = $props();

	let src = $state<string | null>(null);
	let failed = $state(false);
	let looking = $state(false);

	// What the pins are, for the small map and the big one alike.
	const place = $derived.by(() => {
		const [lat, lon] = location ? location.split(',').map(Number) : [NaN, NaN];
		if (pins)
			return tags.length === pins.split(';').length
				? { pins, labels: tags.map((x) => x.label).join(',') }
				: { pins };
		if (Number.isFinite(lat) && Number.isFinite(lon)) return { lat, lon };
		return address.trim() ? { address: address.trim().slice(0, 200) } : null;
	});

	$effect(() => {
		const query = place;
		if (!query) return;
		let url: string | null = null;
		let gone = false;
		api
			.GET('/map', {
				params: { query },
				parseAs: 'blob'
			})
			.then(({ data }) => {
				if (gone || !data) return void (failed = !data);
				url = URL.createObjectURL(data as Blob);
				src = url;
			})
			.catch(() => (failed = true));
		return () => {
			gone = true;
			if (url) URL.revokeObjectURL(url);
		};
	});
</script>

{#if src && !failed && place}
	<button type="button" class="map" aria-label={t('map.open')} onclick={() => (looking = true)}>
		<img {src} alt={t('osm.mapAlt')} width="560" height="200" loading="lazy" />
		<span class="more" aria-hidden="true">{t('map.openShort')}</span>
	</button>
	<MapViewer bind:open={looking} {place} {tags} {href} />
{/if}

<style>
	.map {
		position: relative;
		display: block;
		width: 100%;
		margin-top: var(--space-2);
		padding: 0;
		border: var(--border);
		border-radius: var(--radius-control);
		background: none;
		overflow: hidden;
		cursor: zoom-in;
	}
	.more {
		position: absolute;
		top: var(--space-2);
		left: var(--space-2);
		padding: var(--space-1) var(--space-2);
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
		background: var(--white);
		color: var(--ink);
		font: inherit;
		font-size: var(--text-sm);
		font-weight: 700;
	}
	img {
		display: block;
		width: 100%;
		height: auto;
	}
</style>
