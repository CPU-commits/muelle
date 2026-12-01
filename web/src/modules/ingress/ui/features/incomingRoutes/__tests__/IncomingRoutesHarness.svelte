<script lang="ts">
	import { setQueryClientContext } from '@tanstack/svelte-query'
	import { untrack } from 'svelte'
	import { createQueryClient } from '@/shared/data/query'
	import { IncomingRoutes, type IncomingRoutesProps } from '..'

	// "Rutas entrantes" de verdad, con su viewModel: el test mira el markup que arma.
	const props: IncomingRoutesProps = $props()

	untrack(() => setQueryClientContext(createQueryClient({ retry: false })))
</script>

<IncomingRoutes {...props} />
