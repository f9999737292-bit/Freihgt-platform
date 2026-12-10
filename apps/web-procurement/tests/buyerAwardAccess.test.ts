import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import {
  BUYER_AWARD_MANAGE_ROLES,
  hasBuyerAwardManageRole,
} from '~/utils/buyerAwardAccess'

describe('buyer award manage roles (PolicyBuyerManage parity)', () => {
  it('matches gateway buyer manage set', () => {
    expect([...BUYER_AWARD_MANAGE_ROLES].sort()).toEqual([
      'FORWARDER_MANAGER',
      'PLATFORM_ADMIN',
      'PROCUREMENT_MANAGER',
      'SHIPPER_ADMIN',
    ])
  })

  it('allows procurement and shipper admin', () => {
    expect(hasBuyerAwardManageRole(['PROCUREMENT_MANAGER'])).toBe(true)
    expect(hasBuyerAwardManageRole(['SHIPPER_ADMIN'])).toBe(true)
  })

  it('denies SHIPPER_LOGIST and carrier roles', () => {
    expect(hasBuyerAwardManageRole(['SHIPPER_LOGIST'])).toBe(false)
    expect(hasBuyerAwardManageRole(['CARRIER_DISPATCHER'])).toBe(false)
    expect(hasBuyerAwardManageRole(['CARRIER_ADMIN'])).toBe(false)
  })
})

describe('evaluation award UI guard', () => {
  it('uses canBuyerAwardManage for evaluation-award control', () => {
    const source = readFileSync(resolve(import.meta.dirname, '../pages/tenders/[id]/evaluation.vue'), 'utf8')
    expect(source).toContain('canBuyerAwardManage')
    const awardBlock = source.slice(source.indexOf('data-testid="evaluation-award"') - 200, source.indexOf('data-testid="evaluation-award"') + 40)
    expect(awardBlock).toContain('canBuyerAwardManage()')
  })

  it('rechecks buyer manage and selected company before award confirmation', () => {
    const source = readFileSync(resolve(import.meta.dirname, '../pages/tenders/[id]/evaluation.vue'), 'utf8')
    const confirmBlock = source.slice(source.indexOf('async function confirmAward'), source.indexOf('async function confirmConversion'))
    expect(confirmBlock).toContain('canBuyerAwardManage()')
    expect(confirmBlock).toContain('selectedCompanyMatchesAward()')
    expect(confirmBlock).toContain('error.status === 403')
  })

  it('gates shortlist and recalculate with PolicyBuyerManage', () => {
    const source = readFileSync(resolve(import.meta.dirname, '../pages/tenders/[id]/evaluation.vue'), 'utf8')
    expect(source).toContain('data-testid="evaluation-recalculate"')
    expect(source).toContain('data-testid="evaluation-shortlist"')
    const recalculate = source.slice(source.indexOf('data-testid="evaluation-recalculate"') - 80, source.indexOf('data-testid="evaluation-recalculate"'))
    const shortlist = source.slice(source.indexOf('data-testid="evaluation-shortlist"') - 160, source.indexOf('data-testid="evaluation-shortlist"'))
    expect(recalculate).toContain('canBuyerAwardManage()')
    expect(shortlist).toContain('canBuyerAwardManage()')
  })
})

describe('evaluation transport order conversion UI guard (PR370-C01–C07)', () => {
  const evalPath = resolve(import.meta.dirname, '../pages/tenders/[id]/evaluation.vue')

  it('PR370-C01: SHIPPER_LOGIST denied — conversion CTA uses buyer manage not canManageTenders', () => {
    const source = readFileSync(evalPath, 'utf8')
    const conversionOpen = source.slice(
      source.indexOf('data-testid="evaluation-conversion-open"') - 120,
      source.indexOf('data-testid="evaluation-conversion-open"') + 80,
    )
    expect(conversionOpen).toContain('canBuyerAwardManage()')
    expect(conversionOpen).not.toContain('canManageTenders()')
  })

  it('PR370-C02: conversion open handler requires buyer manage role', () => {
    const source = readFileSync(evalPath, 'utf8')
    const marker = 'function openConversionConfirm'
    expect(source).toContain(marker)
    const openBlock = source.slice(source.indexOf(marker), source.indexOf('async function confirmConversion'))
    expect(openBlock).toContain('canBuyerAwardManage()')
    expect(openBlock).toContain('conversionCompanyId')
  })

  it('PR370-C03: eligible buyer-manage roles — confirm button gated', () => {
    const source = readFileSync(evalPath, 'utf8')
    const confirmBtn = source.slice(
      source.indexOf('data-testid="evaluation-conversion-confirm"') - 80,
      source.indexOf('data-testid="evaluation-conversion-confirm"') + 40,
    )
    expect(confirmBtn).toContain('canBuyerAwardManage()')
  })

  it('PR370-C04/C05: confirmConversion rechecks role and pinned company', () => {
    const source = readFileSync(evalPath, 'utf8')
    const confirmBlock = source.slice(source.indexOf('async function confirmConversion'), source.indexOf('watch(eventId, loadWorkspace'))
    expect(confirmBlock).toContain('canBuyerAwardManage()')
    expect(confirmBlock).toContain('selectedCompanyMatchesConversion()')
  })

  it('PR370-C06: HTTP 403 closes modal without retry loop in handler', () => {
    const source = readFileSync(evalPath, 'utf8')
    const confirmBlock = source.slice(source.indexOf('async function confirmConversion'), source.indexOf('watch(eventId, loadWorkspace'))
    expect(confirmBlock).toContain('error.status === 403')
    expect(confirmBlock).toContain('closeConversionModal()')
  })

  it('PR370-C07: denied conversion returns before API call', () => {
    const source = readFileSync(evalPath, 'utf8')
    const confirmBlock = source.slice(source.indexOf('async function confirmConversion'), source.indexOf('watch(eventId, loadWorkspace'))
    const guardReturn = confirmBlock.indexOf('convertAwardToTransportOrders')
    const earlyReturn = confirmBlock.indexOf('awardNotPermitted')
    expect(earlyReturn).toBeGreaterThan(-1)
    expect(guardReturn).toBeGreaterThan(earlyReturn)
  })
})
