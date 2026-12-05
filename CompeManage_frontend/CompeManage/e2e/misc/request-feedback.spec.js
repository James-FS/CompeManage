import { test, expect } from '@playwright/test'
import { mockAwardSession } from '../helpers/award-mock.js'

test('通知加载失败可重试，保留上次结果并区分真正的空列表', async ({ page }) => {
  await mockAwardSession(page)
  let response = null
  await page.route('**/api/notice/list?*', route => response
    ? route.fulfill({ json: { code: 200, data: response } })
    : route.fulfill({ status: 503, json: { code: 503, message: '服务暂不可用' } }))

  await page.goto('/#/notice/list')
  const issue = page.locator('.request-issue')
  const retry = issue.getByRole('button', { name: '重新加载' })
  await expect(issue).toContainText('暂时无法加载通知列表')
  await expect(page.getByText('暂无数据', { exact: true })).toHaveCount(0)
  await expect(page.locator('.el-message--error')).toHaveCount(0)

  response = { list: [{ id: 1, title: '测试通知' }], total: 1 }
  await retry.click()
  await expect(page.getByText('测试通知')).toBeVisible()

  response = null
  await page.getByRole('button', { name: '搜索', exact: true }).click()
  await expect(issue).toContainText('当前显示上一次查询结果')
  await expect(page.getByText('测试通知')).toBeVisible()

  response = { list: [], total: 0 }
  await retry.click()
  await expect(page.getByText('暂无数据', { exact: true })).toBeVisible()
  await expect(issue).toHaveCount(0)
})

test('总结加载失败时提供单一提示，重试后恢复表单', async ({ page }) => {
  await mockAwardSession(page)
  let canLoad = false
  await page.route('**/api/summary/7', route => canLoad
    ? route.fulfill({ json: { code: 200, data: { comp_name: '测试赛事', capabilities: { can_edit_summary: true } } } })
    : route.fulfill({ status: 503, json: { code: 503 } }))

  await page.goto('/#/summary/summary/edit/7')
  const issue = page.locator('.request-issue')
  await expect(issue).toContainText('暂时无法加载总结信息')
  await expect(page.getByRole('button', { name: '保存草稿' })).toHaveCount(0)
  await expect(page.locator('.el-message--error')).toHaveCount(0)
  canLoad = true
  await issue.getByRole('button', { name: '重新加载' }).click()
  await expect(page.getByRole('button', { name: '保存草稿' })).toBeEnabled()
  await expect(issue).toHaveCount(0)
})

test('评审加载失败显示问题编号，重试后恢复结果', async ({ page }) => {
  await mockAwardSession(page)
  let canLoad = false
  await page.route('**/api/review/result/list?*', route => canLoad
    ? route.fulfill({ json: { code: 200, data: { list: [{ rank: 1, team_name: '测试团队' }] } } })
    : route.fulfill({ status: 503, headers: { 'x-request-id': 'request-review-1' }, json: { code: 503 } }))

  await page.goto('/#/review/result/7')
  const issue = page.locator('.request-issue')
  await expect(issue).toContainText('暂时无法加载评审结果')
  await expect(issue).toContainText('request-review-1')
  await expect(page.getByText('暂无评审结果', { exact: true })).toHaveCount(0)
  await expect(page.getByText('暂无数据', { exact: true })).toHaveCount(0)
  await expect(page.locator('.el-message--error')).toHaveCount(0)
  canLoad = true
  await issue.getByRole('button', { name: '重新加载' }).click()
  await expect(page.getByText('测试团队')).toBeVisible()
  await expect(issue).toHaveCount(0)
})
