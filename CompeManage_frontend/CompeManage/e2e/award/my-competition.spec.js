import { test, expect } from 'playwright-test-coverage'
const awards = [
  { id: 1, project_name: '待审核项目', status: 'draft', source: 'supplement' },
  { id: 2, project_name: '已通过申报项目', status: 'approved', source: 'supplement' },
  { id: 3, project_name: '驳回项目', track: '创新赛道', can_resubmit: true, update_time: '2026-10-12T10:10:00+08:00', status: 'rejected', source: 'supplement', reject_reason: '证书信息不完整' },
  { id: 4, project_name: '系统导入项目', status: 'approved', source: 'import' },
].map(a => ({ ...a, comp_id: 7, competition: { comp_name: '数学建模竞赛' }, award_level: '国家级一等奖', award_name: '一等奖', award_time: '2026-10-12', create_time: '2026-10-12T10:00:00+08:00' }))
async function setup(page, records = awards) {
  const queries = []
  await page.addInitScript(() => {
    localStorage.setItem('token', 'student-ui-test'); localStorage.setItem('role', 'student')
    localStorage.setItem('userInfo', JSON.stringify({ id: 1, username: '00123', name: '学生甲' }))
  })
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const url = new URL(route.request().url())
    let data = []
    if (url.pathname === '/api/reg/my-reg') {
      expect(url.searchParams.get('registration_only')).toBe('true')
      data = { list: [{ id: 10, comp_id: 7, comp_name: '已报名赛事', status: 1 }], total: 1 }
    }
    if (url.pathname === '/api/award/student/my-awards') {
      const query = Object.fromEntries(url.searchParams); queries.push(query)
      const list = records.filter(a => (!query.source || a.source === query.source) && (!query.status || a.status === query.status))
      data = { list, total: list.length }
    }
    if (url.pathname === '/api/reg/user/list') data = { list: [{ id: 1, name: '学生甲', username: '00123', college: '学院甲' }], total: 1 }
    await route.fulfill({ json: { code: 200, message: 'success', data } })
  })
  await page.goto('/#/award/student')
  await expect(page.getByRole('button', { name: '申报奖项', exact: true })).toBeVisible()
  return queries
}
test('三个标签顺序正确；申报展示审核状态，获奖仅展示已通过记录', async ({ page }) => {
  const queries = await setup(page)
  await expect(page.getByRole('tab')).toHaveText(['我的报名', '我的申报', '我的获奖'])
  await expect(page.getByText('已报名赛事', { exact: true })).toBeVisible()
  await page.getByRole('tab', { name: '我的申报', exact: true }).click()
  await expect(page.getByText('参赛项目：待审核项目', { exact: true })).toBeVisible()
  await expect(page.getByText('参赛项目：已通过申报项目', { exact: true })).toBeVisible()
  await expect(page.getByText('驳回原因：证书信息不完整')).toBeVisible()
  await expect(page.getByRole('button', { name: '重新申报' })).toBeVisible()
  await expect(page.getByText('参赛项目：系统导入项目', { exact: true })).toHaveCount(0)
  expect(queries.at(-1)).toMatchObject({ source: 'supplement', page: '1', size: '10' })
  await page.getByRole('tab', { name: '我的获奖', exact: true }).click()
  await expect(page.getByText('参赛项目：系统导入项目', { exact: true })).toBeVisible()
  await expect(page.getByText('参赛项目：已通过申报项目', { exact: true })).toBeVisible()
  await expect(page.getByText('参赛项目：待审核项目', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '重新申报' })).toHaveCount(0)
  expect(queries.at(-1)).toMatchObject({ status: 'approved', page: '1' })
  await page.reload()
  await expect(page.getByRole('tab', { name: '我的获奖', exact: true })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByText('参赛项目：系统导入项目', { exact: true })).toBeVisible()
})
test('我的申报中的重新申报携带原项目和赛事数据', async ({ page }) => {
  await setup(page)
  await page.getByRole('tab', { name: '我的申报', exact: true }).click()
  await page.getByRole('button', { name: '重新申报', exact: true }).click()
  await expect(page).toHaveURL(/award\/student\/declare\?comp_id=7/)
  await expect(page.getByPlaceholder('请按获奖证明填写项目名称')).toHaveValue('驳回项目')
  await expect(page.getByPlaceholder('请按获奖证明填写赛道名称')).toHaveValue('创新赛道')
})

test('提交人可以撤回待审核申报并打开预填的重提表单', async ({ page }) => {
  const owned = { ...awards[0], update_time: '2026-10-12T10:10:00+08:00', can_manage_submission: true, proof_url: '/api/file/download/award_cert/example.pdf' }
  const teammate = { ...awards[0], id: 5, project_name: '队友申报的项目' }
  await setup(page, [owned, teammate])
  await page.route('**/api/award/student/1/withdraw', async route => {
    expect(route.request().method()).toBe('PUT')
    expect(route.request().postDataJSON()).toEqual({ update_time: '2026-10-12T10:10:00+08:00' })
    Object.assign(owned, { status: 'withdrawn', can_resubmit: true, withdrawn_at: '2026-10-12T10:12:00+08:00', update_time: '2026-10-12T10:12:00+08:00' })
    await route.fulfill({ json: { code: 200, message: '申报已撤回' } })
  })

  await page.getByRole('tab', { name: '我的申报', exact: true }).click()
  await expect(page.getByText('参赛项目：队友申报的项目')).toBeVisible()
  await expect(page.getByRole('button', { name: '撤回申报', exact: true })).toHaveCount(1)
  await page.getByRole('button', { name: '撤回申报', exact: true }).click()
  await page.getByRole('button', { name: '确认撤回', exact: true }).click()
  await expect(page.getByRole('dialog', { name: '撤回申报' })).toBeHidden()
  await expect(page.getByText('已撤回', { exact: true })).toBeVisible()
  await expect(page.getByText('撤回时间', { exact: false })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '撤回申报', exact: true })).toHaveCount(0)

  const card = page.locator('.award-card').filter({ hasText: '参赛项目：待审核项目' })
  const resubmit = card.getByRole('button', { name: '修改后重新提交', exact: true })
  await expect(resubmit).toBeVisible()
  const desktopMetadata = await card.locator('.award-meta').boundingBox()
  const desktopButton = await resubmit.boundingBox()
  expect(desktopButton.x).toBeGreaterThan(desktopMetadata.x + desktopMetadata.width)

  await page.setViewportSize({ width: 390, height: 844 })
  const mobileFooter = await card.locator('.award-footer').boundingBox()
  const mobileMetadata = await card.locator('.award-meta').boundingBox()
  const mobileButton = await resubmit.boundingBox()
  expect(mobileButton.y).toBeGreaterThan(mobileMetadata.y + mobileMetadata.height)
  expect(Math.abs(mobileButton.x + mobileButton.width - mobileFooter.x - mobileFooter.width)).toBeLessThanOrEqual(1)

  await resubmit.click()
  await expect(page).toHaveURL(/award\/student\/declare\?comp_id=7/)
  await expect(page.getByPlaceholder('请按获奖证明填写项目名称')).toHaveValue('待审核项目')
  await expect(page.getByRole('button', { name: '选择赛事', exact: true })).toBeDisabled()
})

test('导入获奖补传证明，审核通过后保留查看入口并锁定', async ({ page }) => {
  const record = { ...awards[3], proof_status: 'missing', can_edit_proof: true, update_time: '2026-12-01T10:00:00+08:00' }
  await setup(page, [record])
  const url = '/api/file/download/award_cert/01234567890123456789012345678901_proof.pdf'
  await page.route('**/api/upload**', route => route.fulfill({ json: { code: 200, data: { url } } }))
  await page.route('**/api/award/student/4/proofs', route => {
    expect(route.request().postDataJSON()).toEqual({ update_time: record.update_time, proof_urls: [url] })
    Object.assign(record, { proof_status: 'pending', proof_url: url })
    return route.fulfill({ json: { code: 200 } })
  })
  await page.getByRole('tab', { name: '我的获奖' }).click()
  await page.getByRole('button', { name: '补传证明' }).click()
  await page.locator('input[type=file]').setInputFiles({ name: 'proof.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4 test') })
  await page.getByRole('button', { name: '提交证明' }).click()
  await expect(page.getByText('证明待审核', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '修改证明' })).toBeVisible()
  Object.assign(record, { proof_status: 'approved', can_edit_proof: false })
  await page.reload()
  await expect(page.getByText('证明已通过', { exact: true })).toBeVisible()
  await expect(page.getByText('查看证明材料')).toBeVisible()
  await expect(page.getByRole('button', { name: '修改证明' })).toHaveCount(0)
})
