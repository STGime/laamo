<!--
  When the trip is: the first and the last day, each with the phone's own
  date picker. The value is the text the brick reads, e.g.
  "10.7.2027 – 17.7.2027", and stays empty until both days make a stay.
-->
<script lang="ts">
	import { t } from '#lib/i18n/index.svelte.ts';
	import { addDays, MAX_NIGHTS, nights, parseStay, stayText, today } from '#lib/trip.ts';

	let { id, value, onchange }: { id: string; value: string; onchange: (v: string) => void } =
		$props();

	// Half an answer (only the first day) lives here; a whole one in value.
	let from = $state('');
	let to = $state('');
	$effect(() => {
		const stay = parseStay(value);
		if (stay) ({ from, to } = stay);
	});

	const first = addDays(today(), 1);
	const n = $derived(from && to ? nights(from, to) : 0);

	function setFrom(v: string) {
		from = v;
		// A week, until the last day is picked; and never before the first.
		if (v && (!to || nights(v, to) < 1 || nights(v, to) > MAX_NIGHTS)) to = addDays(v, 7);
		onchange(stayText(from, to));
	}
	function setTo(v: string) {
		to = v;
		onchange(stayText(from, to));
	}
</script>

<div class="stay">
	<label>
		<span>{t('trip.first')}</span>
		<input
			{id}
			type="date"
			min={first}
			value={from}
			onchange={(e) => setFrom(e.currentTarget.value)}
		/>
	</label>
	<label>
		<span>{t('trip.last')}</span>
		<input
			type="date"
			min={from ? addDays(from, 1) : addDays(first, 1)}
			max={from ? addDays(from, MAX_NIGHTS) : undefined}
			value={to}
			onchange={(e) => setTo(e.currentTarget.value)}
		/>
	</label>
</div>
{#if n >= 1 && n <= MAX_NIGHTS}
	<p class="hint">{t('trip.nights', { n })}</p>
{:else if from && to}
	<p class="hint bad" role="alert">{t('trip.badStay', { max: MAX_NIGHTS })}</p>
{/if}

<style>
	.stay {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-3);
	}
	label {
		flex: 1;
		min-width: 9.5rem;
		display: flex;
		flex-direction: column;
		gap: var(--space-1);
		font-size: var(--text-sm);
		font-weight: 600;
		color: var(--muted);
	}
	input {
		min-height: 56px;
		width: 100%;
		padding: 0 var(--space-3);
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
		background: var(--white);
		color: var(--ink);
		font: inherit;
		font-size: var(--text-lg);
		font-variant-numeric: tabular-nums;
	}
	.hint {
		margin: 0;
		color: var(--muted);
		font-size: var(--text-sm);
	}
	.bad {
		color: var(--danger);
		font-weight: 600;
	}
</style>
