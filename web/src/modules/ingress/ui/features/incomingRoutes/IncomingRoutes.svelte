<script lang="ts">
	import { m } from '@/shared/ui/i18n/paraglide/messages'
	import { Button, Card, Mono, srOnly, TextLink } from '@/shared/ui'
	import {
		type IncomingRoutesProps,
		IncomingRoutesViewModel,
	} from './IncomingRoutes.viewModel.svelte.ts'
	import { loadError, owner, routeItem, routeList } from './styles.css'

	let props: IncomingRoutesProps = $props()

	const vm = new IncomingRoutesViewModel(() => props)
</script>

{#if vm.visible}
	<Card title={m.ingress_incoming_title()} description={m.ingress_incoming_description()}>
		{#if vm.loadError}
			<p class={loadError}>
				{m.ingress_incoming_load_error()}
				<Button variant="ghost" size="xs" onclick={vm.retryLoad}>{m.common_retry()}</Button>
			</p>
		{:else}
			<ul class={routeList}>
				{#each vm.rows as row (row.key)}
					<li class={routeItem}>
						<Mono tone="primary">{row.address}</Mono>
						<span aria-hidden="true">→</span><span class={srOnly}
							>{m.ingress_points_to()}</span
						>
						<Mono tone="secondary">{row.target}</Mono>
						<span class={owner}>{m.ingress_incoming_owner({ app: row.owner })}</span>
						<TextLink
							href={row.editHref}
							aria-label={m.ingress_incoming_edit_label({
								route: row.address,
								app: row.owner,
							})}
						>
							{m.ingress_incoming_edit({ app: row.owner })}
						</TextLink>
					</li>
				{/each}
			</ul>
		{/if}
	</Card>
{/if}
