import { test, expect } from '@playwright/test'
import { buyerCompanyId, fulfillJSON } from '../late-submission/helpers'
import {
  eventId,
  seedBuyerSession,
  seedCarrierSession,
  stubAwardedEvaluationWorkspace,
} from './helpers'

const otherCompanyId = 'dddddddd-dddd-4ddd-8ddd-dddddddddddd'

async function openAwardedEvaluation(page: import('@playwright/test').Page, roles: string[]) {
  await seedBuyerSession(page, { roles })
  await stubAwardedEvaluationWorkspace(page)
  await page.goto(`/tenders/${eventId}/evaluation`, { waitUntil: 'domcontentloaded' })
  await expect(page.getByTestId('evaluation-comparison-table')).toBeVisible({ timeout: 30_000 })
}

test.describe('tender evaluation transport order conversion role gate', () => {
  test('SHIPPER_LOGIST does not see conversion control on awarded tender', async ({ page }) => {
    await openAwardedEvaluation(page, ['SHIPPER_LOGIST'])
    await expect(page.getByTestId('evaluation-conversion-open')).toHaveCount(0)
  })

  test('PROCUREMENT_MANAGER sees conversion for awarded tender', async ({ page }) => {
    await openAwardedEvaluation(page, ['PROCUREMENT_MANAGER'])
    await expect(page.getByTestId('evaluation-conversion-open')).toBeVisible()
  })

  test('CARRIER_DISPATCHER does not see conversion control', async ({ page }) => {
    await seedCarrierSession(page)
    await stubAwardedEvaluationWorkspace(page)
    await page.goto(`/tenders/${eventId}/evaluation`, { waitUntil: 'domcontentloaded' })
    await expect(page.getByTestId('evaluation-conversion-open')).toHaveCount(0)
  })

  test('conversion submit does not send when company context changes', async ({ page }) => {
    const posts: string[] = []
    await page.route(`**/api/v1/rfx-events/${eventId}/transport-orders`, async (route) => {
      if (route.request().method() === 'POST') posts.push(route.request().method())
      await fulfillJSON(route, 200, { created: true, items: [] })
    })
    await openAwardedEvaluation(page, ['SHIPPER_ADMIN'])
    await page.getByTestId('evaluation-conversion-open').click()
    await expect(page.getByTestId('evaluation-conversion-confirm')).toBeVisible()
    await page.evaluate((companyId) => {
      const root = document.querySelector('#__nuxt')
      if (!root) return
      const vueApp = Reflect.get(root, '__vue_app__')
      const pinia = vueApp && vueApp.config && vueApp.config.globalProperties && vueApp.config.globalProperties.$pinia
      const tenant = pinia && pinia._s.get('tenant')
      if (tenant) tenant.setCompany(companyId)
    }, otherCompanyId)
    await page.getByTestId('evaluation-conversion-confirm').click()
    await expect(page.getByText('Award is not permitted for the current role or company')).toBeVisible()
    expect(posts).toEqual([])
  })

  test('conversion confirm hidden after role withdrawal', async ({ page }) => {
    await openAwardedEvaluation(page, ['FORWARDER_MANAGER'])
    await page.getByTestId('evaluation-conversion-open').click()
    await page.evaluate(() => {
      const root = document.querySelector('#__nuxt')
      if (!root) return
      const vueApp = Reflect.get(root, '__vue_app__')
      const pinia = vueApp && vueApp.config && vueApp.config.globalProperties && vueApp.config.globalProperties.$pinia
      const auth = pinia && pinia._s.get('auth')
      if (auth && auth.user) auth.user = Object.assign({}, auth.user, { roles: ['SHIPPER_LOGIST'] })
    })
    await expect(page.getByTestId('evaluation-conversion-confirm')).toHaveCount(0)
  })

  test('conversion shows denial on 403 without duplicate POST', async ({ page }) => {
    const posts: string[] = []
    await page.route(`**/api/v1/rfx-events/${eventId}/transport-orders`, async (route) => {
      if (route.request().method() === 'POST') {
        posts.push(route.request().method())
        await new Promise((resolve) => setTimeout(resolve, 300))
        await fulfillJSON(route, 403, { error: { code: 'FORBIDDEN', message: 'denied', details: {} } })
        return
      }
      await route.fallback()
    })
    await openAwardedEvaluation(page, ['PROCUREMENT_MANAGER'])
    await page.getByTestId('evaluation-conversion-open').click()
    const confirm = page.getByTestId('evaluation-conversion-confirm')
    await confirm.click()
    await expect(confirm).toBeDisabled()
    await confirm.click({ force: true })
    await expect(page.getByText('Award is not permitted for the current role or company')).toBeVisible()
    expect(posts).toEqual(['POST'])
  })
})