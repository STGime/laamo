<!--
  The map to look around on: drag it to move, + and − to zoom. Each view is
  a new picture from our server (the map service's key stays there, and the
  service doesn't see who is looking), so there is no map library to load.
-->
<script lang="ts">
	import BottomSheet from './BottomSheet.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/session.svelte.ts';
	import {
		MAP_HEIGHT,
		MAP_WIDTH,
		MAX_ZOOM,
		MIN_ZOOM,
		pan,
		parseView,
		viewQuery,
		zoomBy,
		type MapView
	} from '#lib/mapview.ts';

	// place: what the pins are, as the small map asks for it.
	let {
		open = $bindable(false),
		place,
		href
	}: {
		open?: boolean;
		place: { pins: string } | { lat: number; lon: number } | { address: string };
		href?: string | null;
	} = $props();

	// asked: the view wanted (null = fitted to the pins). shown: the view of
	// the picture on screen, as the server said.
	let asked = $state<MapView | null>(null);
	let shown = $state<MapView | null>(null);
	let src = $state<string | null>(null);
	let loading = $state(false);
	let failed = $state(false);
	// How far the picture is dragged, in screen pixels, until the new one is there.
	let drag = $state({ x: 0, y: 0 });
	let frame = $state<HTMLElement>();

	$effect(() => {
		if (!open) return;
		const view = asked;
		let gone = false;
		loading = true;
		failed = false;
		api
			.GET('/map', {
				params: { query: { ...place, big: true, ...(view ? viewQuery(view) : {}) } },
				parseAs: 'blob'
			})
			.then(({ data, response }) => {
				if (gone) return;
				loading = false;
				const got = parseView(response.headers.get('X-Map-View'));
				if (!data || !got) return void (failed = true);
				if (src) URL.revokeObjectURL(src);
				src = URL.createObjectURL(data as Blob);
				shown = got;
				drag = { x: 0, y: 0 };
			})
			.catch(() => {
				if (gone) return;
				loading = false;
				failed = true;
			});
		return () => {
			gone = true;
		};
	});
	// Closed: the next time starts from the pins again.
	$effect(() => {
		if (open) return;
		if (src) URL.revokeObjectURL(src);
		src = null;
		asked = shown = null;
		drag = { x: 0, y: 0 };
	});

	// Screen pixels to map points: the map is 560 points wide however big it is drawn.
	const scale = () => MAP_WIDTH / (frame?.clientWidth || MAP_WIDTH);
	function move(dx: number, dy: number) {
		if (shown) asked = pan(shown, dx, dy);
	}
	function zoom(steps: number) {
		if (shown && !loading) asked = zoomBy(shown, steps);
	}

	let from: { x: number; y: number; id: number } | null = null;
	function down(e: PointerEvent) {
		if (!shown || loading || e.button > 0) return;
		from = { x: e.clientX, y: e.clientY, id: e.pointerId };
		(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
	}
	function moved(e: PointerEvent) {
		if (from?.id === e.pointerId) drag = { x: e.clientX - from.x, y: e.clientY - from.y };
	}
	function up(e: PointerEvent) {
		if (from?.id !== e.pointerId) return;
		from = null;
		// A tap isn't a drag.
		if (Math.hypot(drag.x, drag.y) < 4) return void (drag = { x: 0, y: 0 });
		move(drag.x * scale(), drag.y * scale());
	}
	// Arrow keys move a third of the map, + and − zoom.
	function key(e: KeyboardEvent) {
		if (loading) return;
		const step = { ArrowLeft: [1, 0], ArrowRight: [-1, 0], ArrowUp: [0, 1], ArrowDown: [0, -1] }[
			e.key
		];
		if (step) move((step[0] * MAP_WIDTH) / 3, (step[1] * MAP_HEIGHT) / 3);
		else if (e.key === '+' || e.key === '=') zoom(1);
		else if (e.key === '-') zoom(-1);
		else return;
		e.preventDefault();
	}
</script>

<BottomSheet bind:open title={t('map.title')}>
	<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
	<div
		class="frame"
		class:loading
		bind:this={frame}
		role="application"
		aria-label={t('map.move')}
		tabindex="0"
		onpointerdown={down}
		onpointermove={moved}
		onpointerup={up}
		onpointercancel={up}
		onkeydown={key}
	>
		{#if src}
			<img
				{src}
				alt={t('osm.mapAlt')}
				draggable="false"
				style:transform="translate({drag.x}px, {drag.y}px)"
			/>
		{/if}
	</div>
	<div class="bar">
		<span class="hint" aria-live="polite"
			>{failed ? t('map.failed') : loading ? t('loading') : t('map.hint')}</span
		>
		<span class="zoom">
			<button
				type="button"
				aria-label={t('map.zoomOut')}
				disabled={!shown || loading || shown.zoom <= MIN_ZOOM}
				onclick={() => zoom(-1)}>−</button
			>
			<button
				type="button"
				aria-label={t('map.zoomIn')}
				disabled={!shown || loading || shown.zoom >= MAX_ZOOM}
				onclick={() => zoom(1)}>+</button
			>
		</span>
	</div>
	<p class="links">
		<button type="button" class="link" disabled={!asked || loading} onclick={() => (asked = null)}
			>{t('map.reset')}</button
		>
		{#if href}
			<a {href} target="_blank" rel="noopener noreferrer nofollow">{t('map.external')} ↗</a>
		{/if}
	</p>
</BottomSheet>

<style>
	.frame {
		aspect-ratio: 4 / 3;
		border: var(--border);
		border-radius: var(--radius-control);
		background: var(--gray-50);
		overflow: hidden;
		cursor: grab;
		/* The finger moves the map, not the page. */
		touch-action: none;
		user-select: none;
	}
	.frame:active {
		cursor: grabbing;
	}
	.frame:focus-visible {
		outline: 3px solid var(--focus);
		outline-offset: 2px;
	}
	img {
		display: block;
		width: 100%;
		height: 100%;
		pointer-events: none;
		transition: opacity var(--motion-fast) var(--ease);
	}
	.loading img {
		opacity: 0.6;
	}
	.bar {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3);
		padding-top: var(--space-3);
	}
	.hint {
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.zoom {
		display: flex;
		gap: var(--space-2);
	}
	.zoom button {
		width: 56px;
		height: 56px;
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
		background: var(--white);
		font: inherit;
		font-size: var(--text-lg);
		font-weight: 800;
		cursor: pointer;
	}
	.zoom button:disabled,
	.link:disabled {
		opacity: 0.35;
		cursor: default;
	}
	.links {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: var(--space-3);
		margin: 0;
		padding-top: var(--space-2);
	}
	.link,
	.links a {
		min-height: var(--tap-min);
		display: inline-flex;
		align-items: center;
		padding: 0;
		border: 0;
		background: none;
		color: var(--ink);
		font: inherit;
		font-weight: 600;
		text-decoration: underline;
		cursor: pointer;
	}
</style>
