import { InvalidLogRetention } from '../errors/catalogErrors'

// `entity.ValidateLogKeepDeploys` y `entity.ValidateLogKeepDays` (contrato §2.13): cuántos
// deploys de cada servicio conservan sus logs y cuántos días después de detenerse una
// tarea. 0 es "sin límite" en las dos.
export const LOG_RETENTION = { maxDeploys: 100, maxDays: 365 } as const

const inRange = (value: number, max: number): boolean =>
	Number.isInteger(value) && value >= 0 && value <= max

export function isValidLogRetentionDeploys(deploys: number): boolean {
	return inRange(deploys, LOG_RETENTION.maxDeploys)
}

export function isValidLogRetentionDays(days: number): boolean {
	return inRange(days, LOG_RETENTION.maxDays)
}

export function parseLogRetentionDeploys(deploys: number): number {
	if (!isValidLogRetentionDeploys(deploys)) {
		throw new InvalidLogRetention('logRetentionDeploys', LOG_RETENTION.maxDeploys)
	}
	return deploys
}

export function parseLogRetentionDays(days: number): number {
	if (!isValidLogRetentionDays(days)) {
		throw new InvalidLogRetention('logRetentionDays', LOG_RETENTION.maxDays)
	}
	return days
}
