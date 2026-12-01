<script lang="ts">
	import { m } from '@/shared/ui/i18n/paraglide/messages'
	import { Banner, Button, Icon, Input, Mono, srOnly, TextLink } from '@/shared/ui'
	import type { DomainRoute, RouteField } from '../../../domain'
	import { routeFieldLabel } from '../../components/labels/routeLabels'
	import {
		type DomainRoutesProps,
		DomainRoutesViewModel,
	} from './DomainRoutes.viewModel.svelte.ts'
	import {
		actions,
		appField,
		arrow,
		fieldError,
		defaultLabel,
		form,
		group,
		groupHeading,
		header,
		heading,
		loadError,
		muted,
		portField,
		prefixField,
		routeItem,
		routeList,
		row,
		rows,
		section,
		serviceField,
		spacer,
	} from './styles.css'

	let props: DomainRoutesProps = $props()

	const vm = new DomainRoutesViewModel(() => props)
	const id = $props.id()

	const errorId = (index: number, field: RouteField) => `${id}-${index}-${field}-error`
	const fieldLabel = (index: number, field: RouteField) =>
		m.ingress_routes_field_label({ field: routeFieldLabel(field), number: index + 1 })
</script>

<section class={section} aria-labelledby={`${id}-title`}>
	<div class={header}>
		<h3 id={`${id}-title`} class={heading}>{m.ingress_routes_title()}</h3>
		{#if !vm.editing && !vm.isLoading && !vm.loadError}
			<Button variant="secondary" size="xs" onclick={vm.startEdit}>
				{vm.list.length > 0 ? m.ingress_routes_edit() : m.ingress_routes_add()}
			</Button>
		{/if}
	</div>

	{#if vm.isLoading}
		<p class={muted} role="status">{m.ingress_routes_loading()}</p>
	{:else if vm.loadError}
		<p class={loadError}>
			{m.ingress_routes_load_error()}
			<Button variant="ghost" size="xs" onclick={vm.retryLoad}>{m.common_retry()}</Button>
		</p>
	{:else if vm.editing}
		<form
			class={form}
			aria-labelledby={`${id}-title`}
			novalidate
			onsubmit={(event) => {
				event.preventDefault()
				void vm.save()
			}}
		>
			<p class={muted}>{m.ingress_routes_description({ target: vm.target })}</p>
			{#if vm.formError}
				<Banner tone="error" title={vm.formError} />
			{/if}
			{#if vm.drafts.length === 0}
				<p class={muted}>{m.ingress_routes_none_editing()}</p>
			{:else}
				<ol class={rows}>
					{#each vm.drafts as draft, index (index)}
						<li class={row}>
							{#snippet field(
								name: RouteField,
								value: string,
								className: string,
								extra: Record<string, string>,
							)}
								{@const error = vm.errorFor(index, name)}
								<div class={className}>
									<Input
										{...extra}
										mono
										inputSize="sm"
										aria-label={fieldLabel(index, name)}
										aria-invalid={error !== null}
										aria-describedby={error ? errorId(index, name) : undefined}
										autocomplete="off"
										autocapitalize="none"
										spellcheck={false}
										{value}
										disabled={vm.isSaving}
										oninput={(event) =>
											vm.setField(index, name, event.currentTarget.value)}
									/>
									{#if error}
										<p id={errorId(index, name)} class={fieldError}>{error}</p>
									{/if}
								</div>
							{/snippet}
							{@render field('prefix', draft.pathPrefix, prefixField, {
								name: 'path_prefix',
								placeholder: m.ingress_routes_prefix_placeholder(),
							})}
							<span class={arrow} aria-hidden="true">→</span>
							{@render field('app', draft.app, appField, {
								name: 'app',
								list: `${id}-apps`,
								placeholder: m.ingress_routes_app(),
							})}
							{@render field('service', draft.service, serviceField, {
								name: 'target_service',
								list: `${id}-${index}-services`,
								placeholder: m.ingress_routes_service(),
							})}
							{@render field('port', draft.port, portField, {
								name: 'target_port',
								list: `${id}-${index}-ports`,
								inputmode: 'numeric',
								placeholder: m.ingress_routes_port(),
							})}
							<datalist id={`${id}-${index}-services`}>
								{#each vm.serviceSuggestions(index) as service (service)}
									<option value={service}></option>
								{/each}
							</datalist>
							<datalist id={`${id}-${index}-ports`}>
								{#each vm.portSuggestions(index) as port (port)}
									<option value={port}></option>
								{/each}
							</datalist>
							<Button
								variant="ghost"
								size="sm"
								iconOnly
								aria-label={m.ingress_routes_remove_row({ number: index + 1 })}
								disabled={vm.isSaving}
								onclick={() => vm.removeRow(index)}
							>
								<Icon name="trash" size={14} />
							</Button>
						</li>
					{/each}
				</ol>
			{/if}
			<datalist id={`${id}-apps`}>
				{#each vm.appSuggestions as app (app)}
					<option value={app}></option>
				{/each}
			</datalist>
			<div class={actions}>
				<Button variant="ghost" size="sm" disabled={vm.isSaving} onclick={vm.addRow}>
					<Icon name="plus" size={14} />
					{m.ingress_routes_add_row()}
				</Button>
				<span class={spacer}></span>
				<Button variant="secondary" size="sm" disabled={vm.isSaving} onclick={vm.cancel}>
					{m.common_cancel()}
				</Button>
				<Button type="submit" size="sm" loading={vm.isSaving}>{m.common_save()}</Button>
			</div>
		</form>
	{:else if vm.list.length === 0}
		<p class={muted}>{m.ingress_routes_empty({ target: vm.target })}</p>
	{:else}
		<!-- Lo que no coincide con ninguna regla va al destino del dominio; las reglas, según
		     su app: las que derivan a otra (con un link a sus Dominios) y las que van a otro
		     servicio de esta. Un grupo vacío no lleva título. -->
		<ul class={routeList} aria-label={m.ingress_routes_list_label({ hostname: vm.hostname })}>
			<li class={routeItem}>
				<span class={defaultLabel}>{m.ingress_routes_default()}</span>
				<Mono tone="primary">/</Mono>
				{@render pointsTo()}
				<Mono tone="secondary">{vm.target}</Mono>
			</li>
			{@render routeGroup(m.ingress_routes_other_apps(), 'other', vm.groups.otherApps, true)}
			{@render routeGroup(m.ingress_routes_same_app(), 'same', vm.groups.sameApp, false)}
		</ul>
	{/if}
</section>

{#snippet pointsTo()}
	<span aria-hidden="true">→</span><span class={srOnly}>{m.ingress_points_to()}</span>
{/snippet}

{#snippet routeGroup(title: string, key: string, routes: readonly DomainRoute[], linked: boolean)}
	{#if routes.length > 0}
		<li class={group}>
			<h4 id={`${id}-${key}`} class={groupHeading}>{title}</h4>
			<ul class={routeList} aria-labelledby={`${id}-${key}`}>
				{#each routes as route (route.pathPrefix)}
					<li class={routeItem}>
						<Mono tone="primary">{route.pathPrefix}</Mono>
						{@render pointsTo()}
						{#if linked}
							<TextLink href={vm.appDomainsHref(route.app)}>{route.app}</TextLink>
						{/if}
						<Mono tone="secondary">{route.service}:{route.port}</Mono>
					</li>
				{/each}
			</ul>
		</li>
	{/if}
{/snippet}
