<script lang="ts">
	import { type QueryClient, setQueryClientContext } from '@tanstack/svelte-query'
	import { untrack } from 'svelte'
	import type { App } from '../../../../domain'
	import LogRetentionCard from '../LogRetentionCard.svelte'
	import { LogRetentionViewModel } from '../LogRetention.viewModel.svelte.ts'

	// La tarjeta de verdad, con su viewModel, dentro del contexto de TanStack Query.
	const props: { client: QueryClient; app: App } = $props()

	untrack(() => setQueryClientContext(props.client))
	const vm = new LogRetentionViewModel(() => props.app)
</script>

<LogRetentionCard {vm} id="c-logs" />
