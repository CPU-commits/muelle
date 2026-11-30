import {
	createMutation,
	createQuery,
	type CreateQueryResult,
	useQueryClient,
} from '@tanstack/svelte-query'
import { resolve } from '$app/paths'
import { m } from '@/shared/ui/i18n/paraglide/messages'
import { toast } from '@/shared/ui/stores'
import { ValidationError } from '@/shared/domain'
import { type App, type CatalogTree, catalogTreeQuery } from '@/modules/catalog'
import { domainRoutesQuery, replaceDomainRoutesMutation } from '../../../data'
import {
	type AppRef,
	type DomainRoute,
	draftOf,
	EMPTY_ROUTE_DRAFT,
	type Hostname,
	parseRouteFieldKey,
	type RouteDraft,
	type RouteField,
	routeDraftProblems,
	routeFieldKey,
	type RoutesByApp,
	routesByApp,
} from '../../../domain'
import { ingressErrorMessage, sentence } from '../../components/labels/domainLabels'
import { routeProblemMessage } from '../../components/labels/routeLabels'

export interface DomainRoutesProps {
	readonly project: string
	readonly stage: string
	/** La app dueña del dominio. */
	readonly app: string
	readonly hostname: Hostname
	/** El destino del dominio ("api:3000"): a donde va lo que no coincide con una regla. */
	readonly target: string
}

const DRAFT_KEY: Record<RouteField, keyof RouteDraft> = {
	prefix: 'pathPrefix',
	app: 'app',
	service: 'service',
	port: 'port',
}

// "Rutas" de un dominio: el destino por defecto y las reglas `prefijo → app servicio:puerto`
// (las que derivan a otras apps, con un link a cada una, aparte de las que van a esta), y su
// editor. Guardar reemplaza todas (un solo PUT); el prefijo se valida antes con las reglas
// del backend, y el 422 de muelle se muestra en el campo de su fila.
export class DomainRoutesViewModel {
	editing = $state(false)
	drafts = $state.raw<readonly RouteDraft[]>([])
	/** Los errores de los campos, por `routes[i].<campo>`. */
	errors = $state.raw<Readonly<Record<string, string>>>({})
	/** Un error que no es de un campo (red, el dominio ya no existe…). */
	formError = $state<string | null>(null)

	readonly #props: () => DomainRoutesProps
	readonly #client = useQueryClient()
	readonly routes: CreateQueryResult<readonly DomainRoute[], Error>
	/** El árbol del catálogo: las apps del stage y sus servicios, solo mientras se edita. */
	readonly #tree: CreateQueryResult<CatalogTree, Error>
	readonly #replace = createMutation(() => replaceDomainRoutesMutation(this.#client))

	constructor(props: () => DomainRoutesProps) {
		this.#props = props
		this.routes = createQuery(() => domainRoutesQuery(this.ref, this.hostname))
		this.#tree = createQuery(() => ({ ...catalogTreeQuery(), enabled: this.editing }))
	}

	get ref(): AppRef {
		const { project, stage, app } = this.#props()
		return { project, stage, app }
	}

	get hostname(): Hostname {
		return this.#props().hostname
	}

	get target(): string {
		return this.#props().target
	}

	get isLoading(): boolean {
		return this.routes.isPending
	}

	/**
	 * Solo si todavía no hay reglas: con las reglas cargadas, una recarga que falla deja la
	 * lista (y el editor, con lo escrito) como estaba.
	 */
	get loadError(): unknown {
		return this.routes.data === undefined ? this.routes.error : null
	}

	get list(): readonly DomainRoute[] {
		return this.routes.data ?? []
	}

	/** Las reglas que derivan a otras apps, aparte de las que van a esta. */
	get groups(): RoutesByApp {
		return routesByApp(this.list, this.#props().app)
	}

	/** Dominios de otra app del mismo proyecto y stage (donde se ven sus rutas entrantes). */
	appDomainsHref = (app: string): string => {
		const { project, stage } = this.#props()
		return resolve('/(app)/projects/[p]/stages/[s]/apps/[a]/domains', {
			p: project,
			s: stage,
			a: app,
		})
	}

	get isSaving(): boolean {
		return this.#replace.isPending
	}

	/** Las apps del mismo proyecto y stage que el dominio (las únicas que acepta muelle). */
	get #stageApps(): readonly App[] {
		const { project, stage } = this.#props()
		const projectNode = this.#tree.data?.find((node) => node.project.slug === project)
		return projectNode?.stages.find((node) => node.stage.slug === stage)?.apps ?? []
	}

	get appSuggestions(): string[] {
		return this.#stageApps.map((app) => app.slug)
	}

	/** Los servicios de la app de esa fila, según su configuración guardada. */
	serviceSuggestions = (index: number): string[] => {
		const slug = this.drafts[index]?.app.trim()
		const app = this.#stageApps.find((candidate) => candidate.slug === slug)
		return app?.services.map((service) => service.name) ?? []
	}

	/** Los puertos que declara el servicio de esa fila. */
	portSuggestions = (index: number): string[] => {
		const draft = this.drafts[index]
		const app = this.#stageApps.find((candidate) => candidate.slug === draft?.app.trim())
		const service = app?.services.find((item) => item.name === draft?.service.trim())
		return service?.ports.map(String) ?? []
	}

	errorFor = (index: number, field: RouteField): string | null =>
		this.errors[routeFieldKey(index, field)] ?? null

	retryLoad = (): void => {
		void this.routes.refetch()
	}

	startEdit = (): void => {
		const drafts = this.list.map(draftOf)
		this.drafts = drafts.length > 0 ? drafts : [EMPTY_ROUTE_DRAFT]
		this.errors = {}
		this.formError = null
		this.editing = true
	}

	addRow = (): void => {
		this.drafts = [...this.drafts, EMPTY_ROUTE_DRAFT]
	}

	/** Las filas de abajo cambian de número: sus errores ya no valen. */
	removeRow = (index: number): void => {
		this.drafts = this.drafts.filter((_, position) => position !== index)
		this.errors = {}
		this.formError = null
	}

	setField = (index: number, field: RouteField, value: string): void => {
		this.drafts = this.drafts.map((draft, position) =>
			position === index ? { ...draft, [DRAFT_KEY[field]]: value } : draft,
		)
		const key = routeFieldKey(index, field)
		if (key in this.errors) {
			this.errors = Object.fromEntries(
				Object.entries(this.errors).filter(([errorKey]) => errorKey !== key),
			)
		}
		this.formError = null
	}

	cancel = (): void => {
		if (this.#replace.isPending) return
		this.editing = false
		this.errors = {}
		this.formError = null
	}

	save = async (): Promise<void> => {
		if (this.#replace.isPending) return
		this.formError = null
		const problems = routeDraftProblems(this.drafts)
		this.errors = Object.fromEntries(
			problems.map((problem) => [
				routeFieldKey(problem.index, problem.field),
				routeProblemMessage(problem),
			]),
		)
		if (problems.length > 0) return
		try {
			await this.#replace.mutateAsync({
				app: this.ref,
				hostname: this.hostname,
				routes: this.drafts,
			})
			this.editing = false
			toast.success(m.ingress_routes_saved({ hostname: this.hostname }))
		} catch (error) {
			const field = error instanceof ValidationError ? parseRouteFieldKey(error.field) : null
			if (field && error instanceof ValidationError) {
				this.errors = {
					[routeFieldKey(field.index, field.field)]: sentence(error.message),
				}
				return
			}
			this.formError = ingressErrorMessage(error)
		}
	}
}
