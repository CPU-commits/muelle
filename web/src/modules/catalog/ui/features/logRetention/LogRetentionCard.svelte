<script lang="ts">
	import { m } from '@/shared/ui/i18n/paraglide/messages'
	import { Banner, Button, Card, Field, firstError, Input } from '@/shared/ui'
	import type { LogRetentionViewModel } from './LogRetention.viewModel.svelte.ts'
	import { form as formClass, grid } from './styles.css'

	// La tarjeta "Retención de logs" de Configuración, en los dos tipos de app. El viewModel
	// lo crea el de la pantalla: sus cambios sin guardar cuentan para el aviso al salir.
	let { vm, id }: { vm: LogRetentionViewModel; id: string } = $props()
</script>

<form
	class={formClass}
	novalidate
	onsubmit={(event) => {
		event.preventDefault()
		event.stopPropagation()
		void vm.form.handleSubmit()
	}}
>
	<Card {id} title={m.catalog_retention_title()} description={m.catalog_retention_description()}>
		{#if vm.formError}
			<Banner tone="error" title={vm.formError} />
		{/if}
		<div class={grid}>
			<vm.form.Field name="deploys">
				{#snippet children(field)}
					<Field
						label={m.catalog_retention_deploys()}
						hint={m.catalog_retention_unlimited()}
						error={firstError(field.state.meta.errors) ??
							vm.serverError('deploys', field.state.value)}
					>
						{#snippet children(a11y)}
							<Input
								{...a11y}
								mono
								type="number"
								inputmode="numeric"
								min="0"
								max="100"
								name={field.name}
								value={field.state.value}
								onblur={field.handleBlur}
								oninput={(event) => field.handleChange(event.currentTarget.value)}
							/>
						{/snippet}
					</Field>
				{/snippet}
			</vm.form.Field>

			<vm.form.Field name="days">
				{#snippet children(field)}
					<Field
						label={m.catalog_retention_days()}
						hint={m.catalog_retention_unlimited()}
						error={firstError(field.state.meta.errors) ??
							vm.serverError('days', field.state.value)}
					>
						{#snippet children(a11y)}
							<Input
								{...a11y}
								mono
								type="number"
								inputmode="numeric"
								min="0"
								max="365"
								name={field.name}
								value={field.state.value}
								onblur={field.handleBlur}
								oninput={(event) => field.handleChange(event.currentTarget.value)}
							/>
						{/snippet}
					</Field>
				{/snippet}
			</vm.form.Field>
		</div>

		{#snippet footer()}
			<Button type="submit" size="sm" loading={vm.isPending}>
				{m.common_save()}
			</Button>
		{/snippet}
	</Card>
</form>
