import { describe, expect, it } from 'vitest'
import {
	InvalidLogRetention,
	isValidLogRetentionDays,
	isValidLogRetentionDeploys,
	LOG_RETENTION,
	parseLogRetentionDays,
	parseLogRetentionDeploys,
} from '../..'

describe('logRetention', () => {
	it('deploys: enteros de 0 a 100, como entity.ValidateLogKeepDeploys (0 es sin límite)', () => {
		expect(parseLogRetentionDeploys(0)).toBe(0)
		expect(parseLogRetentionDeploys(100)).toBe(100)
		for (const value of [101, -1, 2.5, Number.NaN]) {
			expect(isValidLogRetentionDeploys(value), String(value)).toBe(false)
		}
		expect(() => parseLogRetentionDeploys(101)).toThrow(InvalidLogRetention)
		expect(() => parseLogRetentionDeploys(-1)).toThrow(
			expect.objectContaining({ field: 'logRetentionDeploys', max: 100 }),
		)
	})

	it('días: enteros de 0 a 365, como entity.ValidateLogKeepDays (0 es sin límite)', () => {
		expect(parseLogRetentionDays(0)).toBe(0)
		expect(parseLogRetentionDays(365)).toBe(365)
		for (const value of [366, -1, 0.5, Number.NaN]) {
			expect(isValidLogRetentionDays(value), String(value)).toBe(false)
		}
		expect(() => parseLogRetentionDays(366)).toThrow(
			expect.objectContaining({ field: 'logRetentionDays', max: 365 }),
		)
	})

	it('los límites son los del backend', () => {
		expect(LOG_RETENTION).toEqual({ maxDeploys: 100, maxDays: 365 })
	})
})
