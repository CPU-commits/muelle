import { afterAll, beforeAll, beforeEach, describe, expect, it } from 'vitest'
import { api } from '@/mocks/api'
import { authDb, MOCK_USERNAME } from '@/mocks/db/auth'
import { catalogDb } from '@/mocks/db/catalog'
import { deployDb } from '@/mocks/db/deploy'
import { server } from '@/mocks/server'

// La retención de logs de una app en el mock (contrato §2.13): `log_retention_deploys` y
// `log_retention_days` en GET y PATCH de la app, con los rangos y los 422 del backend. No
// es un cambio de configuración: no mueve `config_changed_at` ni deja cambios pendientes.
beforeAll(() => server.listen({ onUnhandledRequest: 'error' }))
beforeEach(() => {
	authDb.reset({ session: { username: MOCK_USERNAME, mfaPending: false, badCodes: 0 } })
	catalogDb.reset()
	deployDb.reset()
})
afterAll(() => server.close())

// Desplegada y sin cambios pendientes: un cambio de configuración se notaría.
const NATS = api('/projects/auditfy/stages/staging/apps/nats')
const AGENTS = api('/projects/aumi-agents/stages/production/apps/agents')

interface AppJson {
	log_retention_deploys: number
	log_retention_days: number
	config_changed_at: string
	pending_changes: boolean
	deploy_timeout_s: number
}

const patch = (url: string, body: unknown) =>
	fetch(url, {
		method: 'PATCH',
		headers: { 'content-type': 'application/json' },
		body: JSON.stringify(body),
	})

const getApp = async (url: string) => (await (await fetch(url)).json()) as AppJson

describe('la retención de logs en el mock de catalog', () => {
	it('una app sin política la trae en 0 (sin límite), también en la lista del stage', async () => {
		expect(await getApp(NATS)).toMatchObject({
			log_retention_deploys: 0,
			log_retention_days: 0,
		})
		const list = (await (
			await fetch(api('/projects/auditfy/stages/staging/apps'))
		).json()) as AppJson[]
		for (const app of list) {
			expect(app).toMatchObject({ log_retention_deploys: 0, log_retention_days: 0 })
		}
	})

	it('PATCH guarda las dos sin dejar cambios pendientes, en los dos tipos de app', async () => {
		for (const url of [NATS, AGENTS]) {
			const before = await getApp(url)

			const response = await patch(url, { log_retention_deploys: 100, log_retention_days: 0 })

			expect(response.status).toBe(200)
			const saved = (await response.json()) as AppJson
			expect(saved).toMatchObject({
				log_retention_deploys: 100,
				log_retention_days: 0,
				pending_changes: false,
				config_changed_at: before.config_changed_at,
				deploy_timeout_s: before.deploy_timeout_s,
			})
			expect(await getApp(url)).toEqual(saved)
		}
	})

	it('la que falta no cambia', async () => {
		await patch(NATS, { log_retention_deploys: 5, log_retention_days: 30 })

		await patch(NATS, { log_retention_days: 365 })

		expect(await getApp(NATS)).toMatchObject({
			log_retention_deploys: 5,
			log_retention_days: 365,
		})
	})

	it('fuera de rango: 422 invalid con el campo y el motivo del backend, y no cambia ninguna', async () => {
		await patch(NATS, { log_retention_deploys: 5, log_retention_days: 30 })

		for (const [body, message] of [
			[{ log_retention_deploys: 101 }, 'log_retention_deploys: debe estar entre 0 y 100'],
			[{ log_retention_deploys: -1 }, 'log_retention_deploys: debe estar entre 0 y 100'],
			[
				{ log_retention_deploys: 7, log_retention_days: 366 },
				'log_retention_days: debe estar entre 0 y 365',
			],
			[{ log_retention_days: -1 }, 'log_retention_days: debe estar entre 0 y 365'],
		] as const) {
			const response = await patch(NATS, body)
			expect(response.status, JSON.stringify(body)).toBe(422)
			expect(await response.json()).toEqual({ error: { code: 'invalid', message } })
		}
		expect(await getApp(NATS)).toMatchObject({
			log_retention_deploys: 5,
			log_retention_days: 30,
			pending_changes: false,
		})
	})

	it('POST …/apps no las acepta (JSON estricto): una app nace sin límite', async () => {
		const response = await fetch(api('/projects/auditfy/stages/staging/apps'), {
			method: 'POST',
			headers: { 'content-type': 'application/json' },
			body: JSON.stringify({
				slug: 'web',
				kind: 'compose',
				compose_yaml: 'services:\n  web:\n    image: nginx\n',
				log_retention_days: 7,
			}),
		})

		expect(response.status).toBe(400)
		expect(await response.json()).toEqual({
			error: {
				code: 'invalid_json',
				message: 'JSON inválido: el campo "log_retention_days" no existe',
			},
		})
	})
})
