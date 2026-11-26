<script lang="ts">
	import { setQueryClientContext } from '@tanstack/svelte-query'
	import { untrack } from 'svelte'
	import { createQueryClient } from '@/shared/data/query'
	import { DomainRoutes, type DomainRoutesProps } from '..'

	// "Rutas" de verdad, con su viewModel: el test mira el markup que arma.
	const props: DomainRoutesProps = $props()

	untrack(() => setQueryClientContext(createQueryClient({ retry: false })))
</script>

<DomainRoutes {...props} />
