<!--
  Who comes along, for Find homes together: one block per family with its
  adults, its children and each child's age. The value is the text the
  brick reads, e.g. "2, 4 (6, 9)".
-->
<script lang="ts">
	import { t } from '#lib/i18n/index.svelte.ts';
	import {
		CHILD_AGE,
		familiesText,
		MAX_ADULTS,
		MAX_CHILDREN,
		MAX_FAMILIES,
		MIN_FAMILIES,
		parseFamilies,
		type Family
	} from '#lib/trip.ts';

	let { id, value, onchange }: { id: string; value: string; onchange: (v: string) => void } =
		$props();

	const start = (): Family[] => [
		{ adults: 2, ages: [] },
		{ adults: 2, ages: [] }
	];
	const families = $derived(parseFamilies(value) ?? start());
	// Nothing picked yet: two couples, and that's an answer already.
	$effect(() => {
		if (!value.trim()) onchange(familiesText(start()));
	});

	function change(i: number, f: Family) {
		onchange(familiesText(families.map((x, j) => (j === i ? f : x))));
	}
	const ages = Array.from({ length: 18 }, (_, i) => i);
</script>

{#snippet stepper(label: string, n: number, min: number, max: number, set: (n: number) => void)}
	<div class="row">
		<span class="what">{label}</span>
		<span class="step">
			<button
				type="button"
				disabled={n <= min}
				aria-label={t('trip.fewer', { what: label })}
				onclick={() => set(n - 1)}>−</button
			>
			<output aria-live="polite">{n}</output>
			<button
				type="button"
				disabled={n >= max}
				aria-label={t('trip.more', { what: label })}
				onclick={() => set(n + 1)}>+</button
			>
		</span>
	</div>
{/snippet}

<div class="families" {id}>
	{#each families as f, i (i)}
		<fieldset>
			<legend>{t('trip.family', { n: i + 1 })}</legend>
			{#if families.length > MIN_FAMILIES}
				<button
					type="button"
					class="remove"
					aria-label={t('trip.removeFamily', { n: i + 1 })}
					onclick={() => onchange(familiesText(families.filter((_, j) => j !== i)))}>✕</button
				>
			{/if}
			{@render stepper(t('trip.adults'), f.adults, 1, MAX_ADULTS, (n) =>
				change(i, { ...f, adults: n })
			)}
			{@render stepper(t('trip.children'), f.ages.length, 0, MAX_CHILDREN, (n) =>
				change(i, {
					...f,
					ages: n < f.ages.length ? f.ages.slice(0, n) : [...f.ages, CHILD_AGE]
				})
			)}
			{#if f.ages.length}
				<div class="ages">
					{#each f.ages as age, c (c)}
						<label>
							<span>{t('trip.age', { n: c + 1 })}</span>
							<select
								value={age}
								onchange={(e) =>
									change(i, {
										...f,
										ages: f.ages.map((a, k) => (k === c ? Number(e.currentTarget.value) : a))
									})}
							>
								{#each ages as a (a)}
									<option value={a}>{a === 0 ? t('trip.under1') : a}</option>
								{/each}
							</select>
						</label>
					{/each}
				</div>
			{/if}
		</fieldset>
	{/each}
	{#if families.length < MAX_FAMILIES}
		<button
			type="button"
			class="add"
			onclick={() => onchange(familiesText([...families, { adults: 2, ages: [] }]))}
			>+ {t('trip.addFamily')}</button
		>
	{/if}
</div>

<style>
	.families {
		display: flex;
		flex-direction: column;
		gap: var(--space-3);
	}
	fieldset {
		position: relative;
		margin: 0;
		padding: var(--space-3) var(--space-4);
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
		background: var(--white);
	}
	legend {
		padding: 0 var(--space-2);
		font-weight: 800;
	}
	.remove {
		position: absolute;
		top: 0;
		right: var(--space-1);
		min-width: var(--tap-min);
		min-height: var(--tap-min);
		border: 0;
		background: none;
		color: var(--muted);
		font-size: var(--text-lg);
		cursor: pointer;
	}
	.row {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3);
		min-height: 56px;
	}
	.what {
		font-weight: 600;
	}
	.step {
		display: flex;
		align-items: center;
		gap: var(--space-2);
	}
	.step button {
		width: var(--tap-min);
		height: var(--tap-min);
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
		background: var(--white);
		font: inherit;
		font-size: var(--text-lg);
		font-weight: 800;
		cursor: pointer;
	}
	.step button:disabled {
		opacity: 0.35;
		cursor: default;
	}
	output {
		min-width: 2ch;
		text-align: center;
		font-size: var(--text-lg);
		font-weight: 800;
		font-variant-numeric: tabular-nums;
	}
	.ages {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-3);
		padding: var(--space-2) 0 var(--space-1);
		border-top: var(--border);
	}
	.ages label {
		display: flex;
		flex-direction: column;
		gap: var(--space-1);
		font-size: var(--text-sm);
		font-weight: 600;
		color: var(--muted);
	}
	select {
		min-height: var(--tap-min);
		padding: 0 var(--space-3);
		border: 2px solid var(--ink);
		border-radius: var(--radius-control);
		background: var(--white);
		color: var(--ink);
		font: inherit;
		font-variant-numeric: tabular-nums;
	}
	.add {
		align-self: flex-start;
		min-height: var(--tap-min);
		padding: 0;
		border: 0;
		background: none;
		font: inherit;
		font-weight: 700;
		cursor: pointer;
	}
</style>
