<!--
  A holiday home's main photo. Our server fetches it from Holidu, so Holidu
  doesn't see who is looking. Without one, nothing is shown.
-->
<script lang="ts">
	import { api } from '#lib/session.svelte.ts';

	let { id, alt = '' }: { id: string; alt?: string } = $props();

	let src = $state<string | null>(null);
	let failed = $state(false);
	$effect(() => {
		let url: string | null = null;
		let gone = false;
		src = null;
		failed = false;
		api
			.GET('/home-photo', { params: { query: { id } }, parseAs: 'blob' })
			.then(({ data }) => {
				if (gone) return;
				if (!data) return void (failed = true);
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

{#if !failed}<div class="photo">
		{#if src}<img {src} {alt} />{/if}
	</div>{/if}

<style>
	/* The space is kept while it loads, so the card doesn't jump. */
	.photo {
		aspect-ratio: 16 / 9;
		margin-bottom: var(--space-1);
		border: var(--border);
		border-radius: var(--radius-control);
		overflow: hidden;
	}
	img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
</style>
