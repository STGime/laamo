<!--
  The map to look around on: drag it to move, + and − (or the wheel, or two
  fingers) to zoom. It is made of tiles, squares of the map the app puts
  side by side and moves itself, so moving is instant and only new ground
  is fetched. Tiles come through our server: the map service's key stays
  there, and the service doesn't see who is looking.
-->
<script lang="ts">
	import { untrack } from 'svelte';
	import BottomSheet from './BottomSheet.svelte';
	import { t } from '#lib/i18n/index.svelte.ts';
	import { api } from '#lib/session.svelte.ts';
	import {
		fit,
		MAX_ZOOM,
		MIN_ZOOM,
		pan,
		parsePins,
		place as spot,
		TILE,
		tiles,
		zoomBy,
		type MapView,
		type Pin
	} from '#lib/mapview.ts';
	import type { MapTag } from '#lib/homes.ts';

	// place: what the pins are, as the small map asks for it.
	let {
		open = $bindable(false),
		place,
		tags = [],
		href
	}: {
		open?: boolean;
		place: { pins: string } | { lat: number; lon: number } | { address: string };
		/** What each pin stands for, in the pins' order. */
		tags?: MapTag[];
		href?: string | null;
	} = $props();

	let frame = $state<HTMLElement>();
	let width = $state(0);
	let height = $state(0);
	let pins = $state<Pin[]>([]);
	let view = $state<MapView | null>(null);
	// The view before the last zoom: its tiles stay, stretched, until the
	// new ones are there, so the map never goes blank.
	let before = $state<MapView | null>(null);
	let failed = $state(false);

	// Tiles fetched this visit, by "z/x/y": the picture, or nothing yet.
	// They come with the sign-in, so an <img> can't fetch them itself; the
	// browser still keeps them (a week), so a second look costs nothing.
	let pictures = $state<Record<string, string>>({});
	const asked = new Set<string>();

	// Where the pins are: known, or (an address) looked up once.
	$effect(() => {
		if (!open) return;
		failed = false;
		if ('pins' in place) pins = parsePins(place.pins);
		else if ('lat' in place) pins = [{ lat: place.lat, lon: place.lon }];
		else {
			let gone = false;
			api
				.GET('/map/pin', { params: { query: { address: place.address } } })
				.then(({ data }) => {
					if (gone) return;
					if (data) pins = [data];
					else failed = true;
				})
				.catch(() => (failed = true));
			return () => {
				gone = true;
			};
		}
	});
	// The first view shows every pin.
	$effect(() => {
		if (open && !view && pins.length && width && height) view = fit(pins, width, height);
	});
	// Closed: the pictures are let go, and the next time starts from the pins.
	$effect(() => {
		if (open) return;
		// Not a reason to run again: this is the one place they are let go.
		const old = untrack(() => pictures);
		for (const url of Object.values(old)) URL.revokeObjectURL(url);
		if (Object.keys(old).length) pictures = {};
		asked.clear();
		view = before = null;
		pins = [];
	});

	const shown = $derived(view && width ? tiles(view, width, height) : []);
	const under = $derived(before && width ? tiles(before, width, height) : []);
	// How much the tiles of the view before are stretched.
	const stretch = $derived(view && before ? 2 ** (view.zoom - before.zoom) : 1);
	const src = (tile: { z: number; x: number; y: number }) =>
		pictures[`${tile.z}/${tile.x}/${tile.y}`];

	$effect(() => {
		for (const tile of shown) {
			const key = `${tile.z}/${tile.x}/${tile.y}`;
			if (asked.has(key)) continue;
			asked.add(key);
			api
				.GET('/map/tile/{z}/{x}/{y}', {
					params: { path: { z: tile.z, x: tile.x, y: tile.y } },
					parseAs: 'blob'
				})
				.then(({ data }) => {
					if (!data) return void asked.delete(key);
					if (open) pictures[key] = URL.createObjectURL(data as Blob);
				})
				.catch(() => asked.delete(key));
		}
	});
	// The new view is all there: the stretched one underneath can go.
	$effect(() => {
		if (before && shown.length && shown.every((tile) => src(tile))) before = null;
	});

	function zoom(steps: number) {
		if (!view) return;
		const next = zoomBy(view, steps);
		if (next.zoom === view.zoom) return;
		before = view;
		view = next;
	}
	// From the list under the map: that pin in the middle, close enough to
	// tell it from its neighbours.
	function show(pin: Pin) {
		if (!view) return;
		before = null;
		view = { ...pin, zoom: Math.max(view.zoom, 16) };
	}
	function home() {
		if (!pins.length) return;
		// From somewhere else: the tiles on screen wouldn't line up underneath.
		before = null;
		view = fit(pins, width, height);
	}

	// One finger (or the mouse) moves the map; two fingers zoom it.
	const fingers = new Map<number, { x: number; y: number }>();
	let spread = 0;
	const apart = () => {
		const [a, b] = [...fingers.values()];
		return Math.hypot(a.x - b.x, a.y - b.y);
	};
	function down(e: PointerEvent) {
		if (e.button > 0) return;
		fingers.set(e.pointerId, { x: e.clientX, y: e.clientY });
		(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
		if (fingers.size === 2) spread = apart();
	}
	function moved(e: PointerEvent) {
		const was = fingers.get(e.pointerId);
		if (!was || !view) return;
		fingers.set(e.pointerId, { x: e.clientX, y: e.clientY });
		if (fingers.size === 1) {
			view = pan(view, e.clientX - was.x, e.clientY - was.y);
			// The stretched tiles underneath would no longer line up.
			before = null;
		} else if (fingers.size === 2 && spread > 0) {
			const now = apart();
			if (now > spread * 1.5) {
				zoom(1);
				spread = now;
			} else if (now < spread / 1.5) {
				zoom(-1);
				spread = now;
			}
		}
	}
	function up(e: PointerEvent) {
		fingers.delete(e.pointerId);
		spread = 0;
	}
	// The wheel zooms a step at a time, however fast it spins.
	let turned = 0;
	let lastStep = 0;
	function wheel(e: WheelEvent) {
		e.preventDefault();
		turned += e.deltaY;
		if (Math.abs(turned) < 60 || Date.now() - lastStep < 250) return;
		zoom(turned < 0 ? 1 : -1);
		turned = 0;
		lastStep = Date.now();
	}
	// Arrow keys move a third of the map, + and − zoom.
	function key(e: KeyboardEvent) {
		if (!view) return;
		const step = { ArrowLeft: [1, 0], ArrowRight: [-1, 0], ArrowUp: [0, 1], ArrowDown: [0, -1] }[
			e.key
		];
		if (step) {
			view = pan(view, (step[0] * width) / 3, (step[1] * height) / 3);
			before = null;
		} else if (e.key === '+' || e.key === '=') zoom(1);
		else if (e.key === '-') zoom(-1);
		else return;
		e.preventDefault();
	}
	// The wheel must be able to stop the page from scrolling.
	$effect(() => {
		const el = frame;
		if (!el) return;
		el.addEventListener('wheel', wheel, { passive: false });
		return () => el.removeEventListener('wheel', wheel);
	});
</script>

<BottomSheet bind:open title={t('map.title')}>
	<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
	<div
		class="frame"
		bind:this={frame}
		bind:clientWidth={width}
		bind:clientHeight={height}
		role="application"
		aria-label={t('map.move')}
		tabindex="0"
		onpointerdown={down}
		onpointermove={moved}
		onpointerup={up}
		onpointercancel={up}
		ondblclick={() => zoom(1)}
		onkeydown={key}
	>
		{#if view}
			{#if before}
				<div class="layer" style:transform="scale({stretch})">
					{#each under as tile (tile.key)}
						{#if src(tile)}
							<img
								src={src(tile)}
								alt=""
								draggable="false"
								style:left="{tile.left}px"
								style:top="{tile.top}px"
								style:width="{TILE}px"
								style:height="{TILE}px"
							/>
						{/if}
					{/each}
				</div>
			{/if}
			<div class="layer">
				{#each shown as tile (tile.key)}
					{#if src(tile)}
						<img
							src={src(tile)}
							alt=""
							draggable="false"
							style:left="{tile.left}px"
							style:top="{tile.top}px"
							style:width="{TILE}px"
							style:height="{TILE}px"
						/>
					{/if}
				{/each}
			</div>
			{#each pins as pin, i (i)}
				{@const at = spot(pin, view, width, height)}
				<svg
					class="pin"
					viewBox="0 0 24 34"
					width="28"
					height="40"
					aria-hidden="true"
					style:left="{at.left}px"
					style:top="{at.top}px"
				>
					<path d="M12 33C12 33 2 19 2 11.5a10 10 0 0120 0C22 19 12 33 12 33z" />
					{#if tags[i]}
						<circle cx="12" cy="11.5" r="7" />
						<text x="12" y="15.2" text-anchor="middle">{tags[i].label}</text>
					{:else}
						<circle cx="12" cy="11.5" r="4" />
					{/if}
				</svg>
			{/each}
		{/if}
		<p class="credit">
			<a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener noreferrer"
				>© OpenStreetMap</a
			>
			·
			<a href="https://openmaptiles.org/" target="_blank" rel="noopener noreferrer"
				>© OpenMapTiles</a
			>
			·
			<a href="https://www.geoapify.com/" target="_blank" rel="noopener noreferrer"
				>{t('osm.poweredBy')}</a
			>
		</p>
	</div>
	<div class="bar">
		<span class="hint" aria-live="polite">{failed ? t('map.failed') : t('map.hint')}</span>
		<span class="zoom">
			<button
				type="button"
				aria-label={t('map.zoomOut')}
				disabled={!view || view.zoom <= MIN_ZOOM}
				onclick={() => zoom(-1)}>−</button
			>
			<button
				type="button"
				aria-label={t('map.zoomIn')}
				disabled={!view || view.zoom >= MAX_ZOOM}
				onclick={() => zoom(1)}>+</button
			>
		</span>
	</div>
	{#if tags.length && tags.length === pins.length}
		<ol class="legend">
			{#each tags as tag, i (i)}
				<li>
					<button type="button" onclick={() => show(pins[i])}>
						<span class="no">{tag.label}</span>
						<span class="what"><strong>{tag.title}</strong>{tag.detail}</span>
					</button>
				</li>
			{/each}
		</ol>
	{/if}
	<p class="links">
		<button type="button" class="link" disabled={!view} onclick={home}>{t('map.reset')}</button>
		{#if href}
			<a {href} target="_blank" rel="noopener noreferrer nofollow">{t('map.external')} ↗</a>
		{/if}
	</p>
</BottomSheet>

<style>
	.frame {
		position: relative;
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
	.layer {
		position: absolute;
		inset: 0;
		transform-origin: center;
	}
	img {
		position: absolute;
		max-width: none;
		pointer-events: none;
	}
	.pin {
		position: absolute;
		/* The tip of the pin is its place. */
		transform: translate(-50%, -100%);
		pointer-events: none;
	}
	.pin path {
		fill: var(--accent);
		stroke: var(--ink);
		stroke-width: 1.5;
	}
	.pin circle {
		fill: var(--white);
	}
	.pin text {
		fill: var(--ink);
		font-size: 10px;
		font-weight: 800;
	}
	.legend {
		margin: var(--space-3) 0 0;
		padding: 0;
		list-style: none;
		border-top: var(--border);
	}
	.legend button {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		width: 100%;
		min-height: var(--tap-min);
		padding: var(--space-2) 0;
		border: 0;
		border-bottom: var(--border);
		background: none;
		color: var(--ink);
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	.no {
		flex: none;
		display: grid;
		place-items: center;
		min-width: 1.75em;
		height: 1.75em;
		border: 2px solid var(--ink);
		border-radius: 1em;
		background: var(--accent);
		color: var(--on-red);
		font-size: var(--text-sm);
		font-weight: 800;
		line-height: 1;
	}
	.what {
		display: flex;
		flex-direction: column;
		min-width: 0;
		font-size: var(--text-sm);
		overflow-wrap: anywhere;
	}
	.credit {
		position: absolute;
		right: 0;
		bottom: 0;
		margin: 0;
		padding: 2px var(--space-2);
		background: var(--white);
		color: var(--ink);
		font-size: 11px;
	}
	.credit a {
		color: inherit;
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
