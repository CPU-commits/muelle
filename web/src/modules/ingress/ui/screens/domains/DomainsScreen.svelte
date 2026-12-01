<script lang="ts">
	import { resolve } from '$app/paths'
	import { m } from '@/shared/ui/i18n/paraglide/messages'
	import {
		Banner,
		Button,
		ConfirmDialog,
		EmptyState,
		ErrorState,
		Field,
		Input,
		LinkButton,
		LoadingState,
		Modal,
		PageHeader,
		srOnly,
		Switch,
	} from '@/shared/ui'
	import { formatTarget } from '../../../domain'
	import { DomainCard } from '../../components/domainCard'
	import { DomainRoutes } from '../../features/domainRoutes'
	import { IncomingRoutes } from '../../features/incomingRoutes'
	import { ingressErrorMessage } from '../../components/labels/domainLabels'
	import { type DomainsProps, DomainsViewModel } from './Domains.viewModel.svelte.ts'
	import {
		editForm,
		fieldError,
		footnote,
		form,
		formRow,
		hostnameField,
		list,
		page,
		proxiedField,
		targetField,
	} from './styles.css'

	let props: DomainsProps = $props()

	const vm = new DomainsViewModel(() => props)
	const id = $props.id()
</script>

<div class={page}>
	<!-- Una sola región para los dominios con error (no una por tarjeta). Está desde el
	     principio, así se anuncia cuando llega la lista o cambia cuáles fallan. -->
	<p class={srOnly} role="alert">{vm.failingAnnouncement}</p>
	<PageHeader title={m.nav_app_domains()} subtitle={m.ingress_subtitle()} />

	{#if vm.isLoading}
		<LoadingState label={m.ingress_loading()} />
	{:else if vm.loadError}
		<ErrorState
			title={m.ingress_error_title()}
			body={ingressErrorMessage(vm.loadError)}
			retryLabel={m.common_retry()}
			onRetry={vm.retryLoad}
		/>
	{:else}
		{#if vm.proxyNotice === 'out_of_sync'}
			<!-- Lo que lo arregla está en Ajustes: los puertos, el registry de la imagen de
			     Caddy, el email o el token (contrato §3.3 y §3.4). -->
			<Banner
				tone="warn"
				title={m.ingress_proxy_out_of_sync_title()}
				body={vm.proxyError
					? m.ingress_proxy_out_of_sync_body({ error: vm.proxyError })
					: m.ingress_proxy_out_of_sync_generic()}
			>
				{#snippet action()}
					<LinkButton
						variant="secondary"
						size="sm"
						href={resolve('/(app)/settings/proxy')}
					>
						{m.ingress_proxy_open_settings()}
					</LinkButton>
				{/snippet}
			</Banner>
		{:else if vm.proxyNotice === 'stopped'}
			<Banner
				tone="warn"
				title={m.ingress_proxy_stopped_title()}
				body={vm.proxyError ?? m.ingress_proxy_stopped_body()}
			/>
		{:else if vm.proxyNotice === 'recreating'}
			<Banner
				tone="info"
				title={m.ingress_proxy_recreating_title()}
				body={m.ingress_proxy_recreating_body()}
			/>
		{:else if vm.proxyNotice === 'disabled'}
			<Banner
				tone="info"
				title={m.ingress_proxy_disabled_title()}
				body={m.ingress_proxy_disabled_body()}
			/>
		{/if}
		<form
			class={form}
			aria-label={m.ingress_add_label()}
			novalidate
			onsubmit={(event) => {
				event.preventDefault()
				void vm.add()
			}}
		>
			{#if vm.formError}
				<Banner tone="error" title={vm.formError} />
			{/if}
			<div class={formRow}>
				<div class={hostnameField}>
					<Input
						mono
						name="hostname"
						aria-label={m.ingress_hostname()}
						aria-invalid={vm.hostnameError !== null}
						aria-describedby={vm.hostnameError ? `${id}-hostname-error` : undefined}
						placeholder={m.ingress_hostname_placeholder()}
						autocomplete="off"
						autocapitalize="none"
						spellcheck={false}
						value={vm.hostname}
						disabled={vm.isAdding}
						oninput={(event) => vm.setHostname(event.currentTarget.value)}
					/>
					{#if vm.hostnameError}
						<p id={`${id}-hostname-error`} class={fieldError}>{vm.hostnameError}</p>
					{/if}
				</div>
				<div class={targetField}>
					<Input
						mono
						name="target"
						list={`${id}-targets`}
						aria-label={m.ingress_target()}
						aria-invalid={vm.targetError !== null}
						aria-describedby={vm.targetError ? `${id}-target-error` : undefined}
						placeholder={vm.targetPlaceholder}
						autocomplete="off"
						autocapitalize="none"
						spellcheck={false}
						value={vm.targetValue}
						disabled={vm.isAdding}
						oninput={(event) => vm.setTarget(event.currentTarget.value)}
					/>
					<datalist id={`${id}-targets`}>
						{#each vm.suggestions as suggestion (suggestion)}
							<option value={suggestion}></option>
						{/each}
					</datalist>
					{#if vm.targetError}
						<p id={`${id}-target-error`} class={fieldError}>{vm.targetError}</p>
					{/if}
				</div>
				<label class={proxiedField}>
					<Switch
						checked={vm.proxied}
						disabled={vm.isAdding}
						onchange={(event) => vm.setProxied(event.currentTarget.checked)}
					/>
					<span>{m.ingress_proxied()}</span>
				</label>
				<Button type="submit" loading={vm.isAdding}>{m.ingress_add()}</Button>
			</div>
		</form>

		{#if vm.isEmpty}
			<EmptyState
				icon="globe"
				title={m.ingress_empty_title()}
				body={m.ingress_empty_body()}
			/>
		{:else}
			<ul class={list} aria-label={m.ingress_list_label()}>
				{#each vm.list as domain (domain.hostname)}
					<li>
						<DomainCard
							{domain}
							busy={vm.isBusy(domain)}
							onToggleProxied={(proxied) => void vm.toggleProxied(domain, proxied)}
							onEdit={() => vm.openEdit(domain)}
							onAdopt={() => void vm.adopt(domain)}
							onRetry={() => void vm.retry(domain)}
							onRemove={() => vm.askRemove(domain)}
						>
							{#snippet routes()}
								<DomainRoutes
									{...vm.ref}
									hostname={domain.hostname}
									target={formatTarget(domain.target)}
								/>
							{/snippet}
						</DomainCard>
					</li>
				{/each}
			</ul>
		{/if}

		<!-- Las reglas de dominios de otras apps que vienen a esta: también sin dominios propios. -->
		<IncomingRoutes {...vm.ref} />

		<p class={footnote}>{m.ingress_footnote()}</p>
	{/if}
</div>

<Modal
	open={vm.editing !== null}
	title={m.ingress_edit_title({ hostname: vm.editing?.hostname ?? '' })}
	description={m.ingress_edit_body()}
	onClose={vm.closeEdit}
>
	<form
		id={`${id}-edit`}
		class={editForm}
		novalidate
		onsubmit={(event) => {
			event.preventDefault()
			void vm.saveEdit()
		}}
	>
		<Field label={m.ingress_edit_target()} hint={m.ingress_edit_hint()} error={vm.editError}>
			{#snippet children(a11y)}
				<Input
					{...a11y}
					mono
					list={`${id}-targets`}
					autocomplete="off"
					autocapitalize="none"
					spellcheck={false}
					value={vm.editTarget}
					disabled={vm.isSavingEdit}
					oninput={(event) => vm.setEditTarget(event.currentTarget.value)}
				/>
			{/snippet}
		</Field>
	</form>
	{#snippet footer()}
		<Button variant="secondary" size="sm" disabled={vm.isSavingEdit} onclick={vm.closeEdit}>
			{m.common_cancel()}
		</Button>
		<Button type="submit" form={`${id}-edit`} size="sm" loading={vm.isSavingEdit}>
			{m.common_save()}
		</Button>
	{/snippet}
</Modal>

<ConfirmDialog
	open={vm.removing !== null}
	title={m.ingress_remove_title({ hostname: vm.removing?.hostname ?? '' })}
	body={m.ingress_remove_body()}
	confirmLabel={m.common_delete()}
	cancelLabel={m.common_cancel()}
	loading={vm.isRemoving}
	error={vm.removeError}
	onConfirm={() => void vm.confirmRemove()}
	onCancel={vm.cancelRemove}
/>
